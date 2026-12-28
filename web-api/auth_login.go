package main

import (
	"context"
	"crypto/hmac"

	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type loginConfig struct {
	loginSlots                         chan struct{}
	loginWaiting                       chan struct{}
	appSecret                          []byte
	accessTTL, refreshTTL, replayGrace time.Duration
	domain                             string
	sameSite                           http.SameSite
	secure                             bool
}

func loadLoginConfig() *loginConfig {
	secret := os.Getenv("APP_SECRET")
	if secret == "" {
		return nil
	}
	ttl := func(name string, fallback int) time.Duration {
		n, err := strconv.Atoi(os.Getenv(name))
		if err != nil || n <= 0 {
			n = fallback
		}
		return time.Duration(n) * time.Second
	}
	prod := os.Getenv("APP_ENV") == "prod"
	sameSite := http.SameSiteLaxMode
	switch strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_REFRESH_COOKIE_SAMESITE"))) {
	case "strict":
		sameSite = http.SameSiteStrictMode
	case "none":
		sameSite = http.SameSiteNoneMode
	case "lax":
	default:
		if prod {
			sameSite = http.SameSiteNoneMode
		}
	}
	grace, err := strconv.Atoi(os.Getenv("AUTH_REFRESH_REPLAY_GRACE_SECONDS"))
	if err != nil {
		grace = 20
	}
	return &loginConfig{
		appSecret: []byte(secret), accessTTL: ttl("AUTH_ACCESS_TOKEN_TTL", 900),
		refreshTTL: ttl("AUTH_REFRESH_TOKEN_TTL", 604800), replayGrace: time.Duration(grace) * time.Second,
		domain: strings.TrimSpace(os.Getenv("AUTH_REFRESH_COOKIE_DOMAIN")), sameSite: sameSite, secure: prod,
		// Bound password work and preflight queries together, leaving capacity for
		// session rotation and authenticated requests during a login burst.
		loginSlots:   make(chan struct{}, 2),
		loginWaiting: make(chan struct{}, 4),
	}
}

func loginHash(secret []byte, value string) string {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(value))
	return hex.EncodeToString(h.Sum(nil))
}

func loginJWT(secret []byte, id string, roles []string, now time.Time, ttl time.Duration) string {
	return signedLoginJWT(secret, map[string]any{"id": id, "roles": roles, "iat": now.Unix(), "exp": now.Add(ttl).Unix()})
}
func signedLoginJWT(secret []byte, claims map[string]any) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, _ := json.Marshal(claims)
	token := header + "." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(token))
	return token + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// A fixed cost-13 hash is used only to equalize unknown-account verification work.
const loginDummyHash = "$2y$13$7EqJtq98hPqEX7fNZaFWoO5D1MPD6u0RJuC1rWmaA2yJ2Hk2gH1fK"

func loginPasswordOrDummy(hash, password string) bool {
	if strings.HasPrefix(hash, "$argon") {
		return loginPassword(hash, password)
	}
	if _, err := bcrypt.Cost([]byte(hash)); err != nil {
		loginPassword(loginDummyHash, password)
		return false
	}
	return loginPassword(hash, password)
}
func loginPassword(hash, password string) bool {
	if password == "" || len(password) > 4096 {
		return false
	}
	if strings.HasPrefix(hash, "$argon") {
		return verifyArgonPassword(hash, password)
	}
	if len(password) > 72 || strings.ContainsRune(password, 0) {
		sum := sha512.Sum512([]byte(password))
		password = base64.StdEncoding.EncodeToString(sum[:])
		// PHP bcrypt consumes at most 72 bytes of the base64 digest.
		password = password[:72]
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

type loginScope struct{ kind, identifier string }
type loginAttempt struct {
	count        int
	first, until *time.Time
}

func (a loginAttempt) active(now time.Time) int {
	if a.first == nil || !a.first.Add(15*time.Minute).After(now) {
		return 0
	}
	return a.count
}

func (c *loginConfig) admitLogin(ctx context.Context) bool {
	if c.loginSlots == nil {
		return true
	}
	select {
	case c.loginSlots <- struct{}{}:
		return true
	default:
	}
	select {
	case c.loginWaiting <- struct{}{}:
		defer func() { <-c.loginWaiting }()
	default:
		return false
	}
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	select {
	case c.loginSlots <- struct{}{}:
		return true
	case <-wait.Done():
		return false
	}
}

func (s service) login(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "Invalid request."})
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	identifier := payload["identifier"]
	if identifier == nil {
		identifier = payload["email"]
	}
	normalized := strings.ToLower(strings.TrimSpace(deckString(identifier)))
	password := deckString(payload["password"])
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	scopes := []loginScope{}
	if normalized != "" && len([]rune(normalized)) <= 191 && !strings.ContainsRune(normalized, 0) {
		scopes = append(scopes, loginScope{"email", normalized})
	}
	if ip != "" {
		scopes = append(scopes, loginScope{"ip", ip})
	}
	if !s.loginConfig.admitLogin(ctx) {
		if ctx.Err() == nil {
			w.Header().Set("Retry-After", "2")
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Login temporarily busy. Please retry shortly."})
		}
		return
	}
	if slots := s.loginConfig.loginSlots; slots != nil {
		defer func() { <-slots }()
	}
	fail := func(err error) {
		log.Printf("login database operation failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	audit := func(event, id, reason string) {
		hash := ""
		if normalized != "" {
			hash = loginHash(s.loginConfig.appSecret, normalized)
		}
		log.Printf("security.audit event=%s emailHash=%s userId=%s ip=%s reason=%s", event, hash, id, ip, reason)
	}
	lockedResponse := func(count int) {
		audit("auth.login.locked", "", "")
		writeJSON(w, 429, map[string]any{"error": "Too many failed login attempts. Please try again later.", "count": count})
	}
	now := time.Now().UTC().Truncate(time.Second)
	// A cheap preflight avoids password work for accounts already locked.
	for _, scope := range scopes {
		var a loginAttempt
		err = s.db.QueryRow(ctx, `SELECT failure_count,last_failed_at,lockout_until FROM login_attempt WHERE scope=$1 AND identifier=$2`, scope.kind, scope.identifier).Scan(&a.count, &a.first, &a.until)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			fail(err)
			return
		}
		if a.until != nil && a.until.After(now) {
			count := a.active(now)
			for _, other := range scopes {
				var b loginAttempt
				err = s.db.QueryRow(ctx, `SELECT failure_count,last_failed_at FROM login_attempt WHERE scope=$1 AND identifier=$2`, other.kind, other.identifier).Scan(&b.count, &b.first)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					fail(err)
					return
				}
				count = max(count, b.active(now))
			}
			lockedResponse(count)
			return
		}
	}
	var id, hash string
	var verified bool
	reason := "invalid_payload"
	valid := false
	const lookup = `SELECT id,password,email_verified_at IS NOT NULL FROM app_user WHERE (strpos($1,'@')>0 AND lower(email)=$1) OR lower(display_name)=$1 ORDER BY CASE WHEN lower(email)=$1 THEN 0 ELSE 1 END LIMIT 1`
	if normalized != "" && len([]rune(normalized)) <= 191 && !strings.ContainsRune(normalized, 0) && password != "" {
		reason = "invalid_credentials"
		err = s.db.QueryRow(ctx, lookup, normalized).Scan(&id, &hash, &verified)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			fail(err)
			return
		}
		// Always perform bcrypt work for a nonempty credential, including unknown users.
		valid = loginPasswordOrDummy(hash, password) && id != ""
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	for _, scope := range scopes {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "auth.login:"+scope.kind+":"+scope.identifier); err != nil {
			fail(err)
			return
		}
	}
	now = time.Now().UTC().Truncate(time.Second)
	attempts := make([]loginAttempt, len(scopes))
	count := 0
	locked := false
	for i, scope := range scopes {
		a := &attempts[i]
		err = tx.QueryRow(ctx, `SELECT failure_count,last_failed_at,lockout_until FROM login_attempt WHERE scope=$1 AND identifier=$2 FOR UPDATE`, scope.kind, scope.identifier).Scan(&a.count, &a.first, &a.until)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			fail(err)
			return
		}
		count = max(count, a.active(now))
		locked = locked || (a.until != nil && a.until.After(now))
	}
	if locked {
		lockedResponse(count)
		return
	}
	if valid {
		// Lock the account and compare the password hash again. A password change
		// or identity change during bcrypt verification must invalidate this login.
		var currentID, currentHash string
		err = tx.QueryRow(ctx, lookup+" FOR UPDATE", normalized).Scan(&currentID, &currentHash, &verified)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			fail(err)
			return
		}
		valid = err == nil && id == currentID && hash == currentHash
	}
	if !valid {
		count = 0
		for i, scope := range scopes {
			a := attempts[i]
			n := a.active(now) + 1
			first := now
			if n > 1 {
				first = *a.first
			}
			var until *time.Time
			if n >= 5 {
				t := first.Add(15 * time.Minute)
				until = &t
			}
			uid, e := deckUUID()
			if e != nil {
				fail(e)
				return
			}
			_, err = tx.Exec(ctx, `INSERT INTO login_attempt(id,scope,identifier,failure_count,last_failed_at,lockout_until,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(scope,identifier) DO UPDATE SET failure_count=EXCLUDED.failure_count,last_failed_at=EXCLUDED.last_failed_at,lockout_until=EXCLUDED.lockout_until,updated_at=EXCLUDED.updated_at`, uid, scope.kind, scope.identifier, n, first, until, now)
			if err != nil {
				fail(err)
				return
			}
			count = max(count, n)
		}
		if err = tx.Commit(ctx); err != nil {
			fail(err)
			return
		}
		audit("auth.login.failed", id, reason)
		writeJSON(w, 401, map[string]any{"error": "Invalid credentials.", "count": count})
		return
	}
	if !verified {
		audit("auth.login.failed", id, "email_not_verified")
		writeJSON(w, 403, map[string]string{"error": "Email verification is required before login."})
		return
	}
	for _, scope := range scopes {
		_, err = tx.Exec(ctx, `UPDATE login_attempt SET failure_count=0,last_failed_at=NULL,lockout_until=NULL,updated_at=$3 WHERE scope=$1 AND identifier=$2`, scope.kind, scope.identifier, now)
		if err != nil {
			fail(err)
			return
		}
	}
	roles, err := loginRoles(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	refresh, err := s.loginConfig.issueRefreshSession(ctx, tx, r, id, now, false)
	if err != nil {
		fail(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	s.activity.invalidate(id)
	s.loginConfig.setSessionCookie(w, r, refresh, now)
	audit("auth.login.succeeded", id, "")
	writeJSON(w, 200, map[string]string{"token": loginJWT(s.secret, id, roles, now, s.loginConfig.accessTTL)})
}
