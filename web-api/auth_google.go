package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type googleClaims struct {
	Subject       string `json:"sub"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	Issuer        string `json:"iss"`
	Audience      string `json:"aud"`
	Exp           int64  `json:"exp"`
	EmailVerified bool   `json:"email_verified"`
}
type googleVerifier struct {
	audiences map[string]bool
	uri       string
	client    *http.Client
	mu        sync.Mutex
	keys      map[string]*rsa.PublicKey
	expires   time.Time
	fetched   time.Time
}

func loadGoogleVerifier() *googleVerifier {
	audiences := map[string]bool{}
	for _, id := range strings.Split(os.Getenv("GOOGLE_OIDC_CLIENT_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			audiences[id] = true
		}
	}
	uri := strings.TrimSpace(os.Getenv("GOOGLE_OIDC_JWKS_URI"))
	if uri == "" {
		uri = "https://www.googleapis.com/oauth2/v3/certs"
	}
	return &googleVerifier{audiences: audiences, uri: uri, client: &http.Client{Timeout: 5 * time.Second}}
}

var googleNotConfigured = errors.New("Google login is not configured.")

func (v *googleVerifier) key(ctx context.Context, kid string, now time.Time) (*rsa.PublicKey, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if now.Before(v.expires) {
		if key := v.keys[kid]; key != nil {
			return key, nil
		}
		// Bound requests triggered by arbitrary unknown key IDs.
		if now.Sub(v.fetched) < 30*time.Second {
			return nil, errors.New("Google credential key is unknown.")
		}
	}
	if !v.fetched.IsZero() && now.Sub(v.fetched) < 5*time.Second {
		return nil, errors.New("Google public keys could not be loaded.")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", v.uri, nil)
	if err != nil {
		return nil, errors.New("Google public keys could not be loaded.")
	}
	v.fetched = now
	res, err := v.client.Do(req)
	if err != nil {
		return nil, errors.New("Google public keys could not be loaded.")
	}
	defer res.Body.Close()
	var jwks struct {
		Keys []struct{ Kid, Kty, N, E, Alg, Use string }
	}
	if res.StatusCode != 200 || json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&jwks) != nil {
		return nil, errors.New("Google public keys could not be loaded.")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, jwk := range jwks.Keys {
		if jwk.Kty != "RSA" || jwk.Kid == "" || (jwk.Alg != "" && jwk.Alg != "RS256") || (jwk.Use != "" && jwk.Use != "sig") {
			continue
		}
		n, nerr := base64.RawURLEncoding.DecodeString(jwk.N)
		e, eerr := base64.RawURLEncoding.DecodeString(jwk.E)
		if nerr != nil || eerr != nil {
			continue
		}
		exponent := new(big.Int).SetBytes(e)
		modulus := new(big.Int).SetBytes(n)
		if !exponent.IsInt64() || exponent.Int64() < 3 || exponent.Int64() > 2147483647 || exponent.Int64()%2 == 0 || modulus.BitLen() < 2048 {
			continue
		}
		keys[jwk.Kid] = &rsa.PublicKey{N: modulus, E: int(exponent.Int64())}
	}
	ttl := time.Minute
	for _, part := range strings.Split(res.Header.Get("Cache-Control"), ",") {
		name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if ok && name == "max-age" {
			if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 && seconds <= 86400 {
				ttl = time.Duration(seconds) * time.Second
			}
		}
		if name == "no-store" || name == "no-cache" {
			ttl = 0
			break
		}
	}
	if age, err := strconv.Atoi(res.Header.Get("Age")); err == nil && age > 0 {
		ttl = max(0, ttl-time.Duration(age)*time.Second)
	}
	v.keys = keys
	v.expires = now.Add(ttl)
	key := keys[kid]
	if key == nil {
		return nil, errors.New("Google credential key is unknown.")
	}
	return key, nil
}
func (v *googleVerifier) verify(ctx context.Context, token string, now time.Time) (googleClaims, error) {
	var c googleClaims
	if token == "" {
		return c, errors.New("Google credential is required.")
	}
	if len(v.audiences) == 0 {
		return c, googleNotConfigured
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return c, errors.New("Google credential is invalid.")
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return c, errors.New("Google credential is invalid.")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return c, errors.New("Google credential is invalid.")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return c, errors.New("Google credential is invalid.")
	}
	var h struct{ Alg, Kid string }
	if json.Unmarshal(header, &h) != nil || json.Unmarshal(payload, &c) != nil {
		return c, errors.New("Google credential is invalid.")
	}
	if h.Alg != "RS256" || h.Kid == "" {
		return c, errors.New("Google credential signature is invalid.")
	}
	key, err := v.key(ctx, h.Kid, now)
	if err != nil {
		return c, err
	}
	hash := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, hash[:], sig) != nil {
		return c, errors.New("Google credential signature is invalid.")
	}
	switch {
	case c.Issuer != "accounts.google.com" && c.Issuer != "https://accounts.google.com":
		return c, errors.New("Google credential issuer is invalid.")
	case !v.audiences[c.Audience]:
		return c, errors.New("Google credential audience is invalid.")
	case c.Exp <= now.Unix():
		return c, errors.New("Google credential has expired.")
	case strings.TrimSpace(c.Subject) == "" || len(c.Subject) > 255:
		return c, errors.New("Google credential subject is invalid.")
	case !validRegistrationEmail(c.Email):
		return c, errors.New("Google credential email is invalid.")
	case !c.EmailVerified:
		return c, errors.New("Google email verification is required.")
	}
	c.Email = strings.ToLower(c.Email)
	c.Subject = strings.TrimSpace(c.Subject)
	return c, nil
}

func googleName(name, email string) string {
	if name == "" {
		name, _, _ = strings.Cut(email, "@")
	}
	name = strings.Map(func(r rune) rune {
		if r <= 31 || r == 127 {
			return -1
		}
		return r
	}, name)
	name = strings.Join(strings.Fields(name), " ")
	chars := []rune(name)
	if len(chars) < 2 {
		return "Player"
	}
	if len(chars) > 20 {
		return string(chars[:20])
	}
	return name
}
func googleAvailableName(ctx context.Context, tx pgx.Tx, base string) (string, error) {
	for i := 1; i <= 999; i++ {
		name := base
		if i > 1 {
			suffix := fmt.Sprintf(" %d", i)
			chars := []rune(base)
			name = string(chars[:min(len(chars), 20-len(suffix))]) + suffix
		}
		// Keep the same locking order as password registration.
		for _, key := range []string{"auth.name:" + strings.ToLower(name), "auth.handle:" + username(name)} {
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
				return "", err
			}
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE lower(display_name)=$1 OR public_handle=$2)`, strings.ToLower(name), username(name)).Scan(&exists); err != nil {
			return "", err
		}
		if !exists {
			return name, nil
		}
	}
	var suffix [3]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	return "Player " + hex.EncodeToString(suffix[:]), nil
}
func (s service) googleExchange(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func(err error) {
		log.Printf("google login operation failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		writeJSON(w, 401, map[string]string{"error": "Google credential is invalid.", "code": "invalid_google_credential"})
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	c, err := s.google.verify(ctx, strings.TrimSpace(deckString(payload["credential"])), time.Now())
	if err != nil {
		status, code := 401, "invalid_google_credential"
		if errors.Is(err, googleNotConfigured) {
			status, code = 503, "google_not_configured"
		}
		writeJSON(w, status, map[string]string{"error": err.Error(), "code": code})
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	for _, key := range []string{"auth.google:" + c.Subject, "auth.email:" + c.Email} {
		if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
			fail(err)
			return
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	var id, email string
	err = tx.QueryRow(ctx, `SELECT u.id,u.email FROM app_user u JOIN auth_identity i ON i.user_id=u.id WHERE i.provider='google' AND i.provider_user_id=$1 FOR UPDATE OF u,i`, c.Subject).Scan(&id, &email)
	provisioned := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !provisioned {
		fail(err)
		return
	}
	linkRequired := func() {
		s.registrationAudit("auth.google_login.link_required", c.Email, "")
		writeJSON(w, 409, map[string]string{"error": "This email is already registered. Log in with your password before linking Google.", "code": "link_required"})
	}
	if provisioned {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE lower(email)=$1)`, c.Email).Scan(&exists); err != nil {
			fail(err)
			return
		}
		if exists {
			linkRequired()
			return
		}
		name, err := googleAvailableName(ctx, tx, googleName(c.Name, c.Email))
		if err != nil {
			fail(err)
			return
		}
		var random [32]byte
		if _, err = rand.Read(random[:]); err != nil {
			fail(err)
			return
		}
		hash, err := registrationPassword(hex.EncodeToString(random[:]))
		if err != nil {
			fail(err)
			return
		}
		id, err = deckUUID()
		if err != nil {
			fail(err)
			return
		}
		email = c.Email
		_, err = tx.Exec(ctx, `INSERT INTO app_user(id,email,display_name,public_handle,password,created_at,updated_at,email_verified_at) VALUES($1,$2,$3,$4,$5,$6,$6,$6)`, id, email, name, username(name), hash, now)
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "uniq_user_email" {
				linkRequired()
				return
			}
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_USER')`, id)
		if err != nil {
			fail(err)
			return
		}
		iid, err := deckUUID()
		if err != nil {
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO auth_identity(id,user_id,provider,provider_user_id,provider_email,provider_email_verified,created_at,updated_at,last_used_at) VALUES($1,$2,'google',$3,$4,true,$5,$5,$5)`, iid, id, c.Subject, email, now)
		if err != nil {
			fail(err)
			return
		}
		mid, err := deckUUID()
		if err != nil {
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_message(id,recipient_id,subject,body,created_at) VALUES($1,$2,'Welcome',$3,$4)`, mid, id, registrationWelcome, now)
		if err != nil {
			fail(err)
			return
		}
	} else {
		_, err = tx.Exec(ctx, `UPDATE auth_identity SET last_used_at=$2,updated_at=$2 WHERE provider='google' AND provider_user_id=$1`, c.Subject, now)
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
	if provisioned {
		if s.events.endpoint != "" {
			if s.events.publish(ctx, "messages/users/"+id, map[string]any{"type": "message.list.changed"}, true) != nil {
				log.Print("google registration message event failed")
			}
		}
		s.registrationAudit("auth.google_login.provisioned", email, id)
		event := "auth.mail.registration_welcome.sent"
		if s.registrationMail == nil || s.registrationMail.send(email, "Welcome", registrationWelcome) != nil {
			event = "auth.mail.registration_welcome.failed"
		}
		s.registrationAudit(event, email, id)
	} else {
		s.registrationAudit("auth.google_login.succeeded", email, id)
	}
	s.activity.invalidate(id)
	s.loginConfig.setSessionCookie(w, r, refresh, now)
	writeJSON(w, 200, map[string]string{"token": loginJWT(s.secret, id, roles, now, s.loginConfig.accessTTL)})
}
