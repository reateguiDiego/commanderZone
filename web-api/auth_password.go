package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const passwordRequirement = "newPassword must be at least 8 chars and include at least one lowercase letter, one uppercase letter, one number, and one special character."
const resetTokenError = "Invalid or expired password reset token."

func (s service) issuePasswordReset(ctx context.Context, tx pgx.Tx, r *http.Request, id string, now time.Time) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	uid, err := deckUUID()
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `UPDATE password_reset_token SET used_at=$2,updated_at=$2 WHERE user_id=$1 AND used_at IS NULL AND expires_at>$2`, id, now)
	if err != nil {
		return "", err
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	agent := []rune(r.UserAgent())
	if len(agent) > 255 {
		agent = agent[:255]
	}
	_, err = tx.Exec(ctx, `INSERT INTO password_reset_token(id,user_id,token_hash,expires_at,created_at,updated_at,request_ip,request_user_agent) VALUES($1,$2,$3,$4,$5,$5,NULLIF($6,''),NULLIF($7,''))`, uid, id, loginHash(s.loginConfig.appSecret, token), now.Add(time.Hour), now, ip, string(agent))
	return token, err
}

func revokePasswordSessions(ctx context.Context, tx pgx.Tx, id string, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE refresh_session SET revoked_at=$2,updated_at=$2 WHERE user_id=$1 AND revoked_at IS NULL AND rotated_at IS NULL AND expires_at>$2`, id, now)
	return err
}

func (s service) passwordAction(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func(err error) {
		log.Printf("password operation failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	bad := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		bad(400, "Invalid request.")
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	email := strings.ToLower(strings.TrimSpace(deckString(payload["email"])))
	newPassword := deckString(payload["newPassword"])
	token := strings.TrimSpace(deckString(payload["token"]))
	path := r.URL.Path
	change := path == "/me/password"
	request := path == "/auth/password-reset/request"
	var id string
	if change {
		c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
		if ok && c.Impersonated {
			bad(403, "Impersonated sessions cannot modify accounts.")
			return
		}
		if !ok {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			r.ContentLength = int64(len(raw))
			s.fallback.ServeHTTP(w, r)
			return
		}
		eligible, err := s.recordActivity(ctx, r, c.ID)
		if err != nil {
			fail(err)
			return
		}
		if !eligible {
			r.Body = io.NopCloser(bytes.NewReader(raw))
			r.ContentLength = int64(len(raw))
			s.fallback.ServeHTTP(w, r)
			return
		}
		id = c.ID
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	now := time.Now().UTC().Truncate(time.Second)
	commit := func() bool {
		if err := tx.Commit(ctx); err != nil {
			fail(err)
			return false
		}
		return true
	}
	if request {
		accepted := map[string]any{"accepted": true}
		limited, err := consumeAuthThrottle(ctx, tx, now, []authThrottleScope{{"password-reset-request-ip", ip, 5}, {"password-reset-request-email", email, 3}})
		if err != nil {
			fail(err)
			return
		}
		if limited || !validRegistrationEmail(email) {
			if commit() {
				writeJSON(w, 202, accepted)
			}
			return
		}
		err = tx.QueryRow(ctx, `SELECT id FROM app_user WHERE email=$1 AND email_verified_at IS NOT NULL FOR UPDATE`, email).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			if commit() {
				s.registrationAudit("auth.password_reset.requested", email, "")
				writeJSON(w, 202, accepted)
			}
			return
		}
		if err != nil {
			fail(err)
			return
		}
		token, err = s.issuePasswordReset(ctx, tx, r, id, now)
		if err != nil {
			fail(err)
			return
		}
		if !commit() {
			return
		}
		s.registrationAudit("auth.password_reset.requested", email, id)
		body := "We received a password reset request for your CommanderZone account.\n\nPassword reset link: " + s.registrationMail.publicURL + "/auth/password-reset?token=" + url.QueryEscape(token) + "\nIf you did not request this, you can ignore this email."
		event := "auth.mail.password_reset.sent"
		if s.registrationMail.send(email, "CommanderZone - Password reset request", body) != nil {
			event = "auth.mail.password_reset.failed"
		}
		s.registrationAudit(event, email, id)
		if os.Getenv("APP_ENV") == "test" {
			accepted["passwordResetToken"] = token
		}
		writeJSON(w, 202, accepted)
		return
	}
	if change {
		var hash string
		var verified bool
		err = tx.QueryRow(ctx, `SELECT email,password,email_verified_at IS NOT NULL FROM app_user WHERE id=$1 FOR UPDATE`, id).Scan(&email, &hash, &verified)
		if errors.Is(err, pgx.ErrNoRows) {
			bad(401, "Authentication required.")
			return
		}
		if err != nil {
			fail(err)
			return
		}
		if !verified {
			bad(403, "Email verification is required before changing password.")
			return
		}
		if !validRegistrationPassword(newPassword) {
			bad(400, passwordRequirement)
			return
		}
		if strings.HasPrefix(hash, "$argon") {
			tx.Rollback(ctx)
			r.Body = io.NopCloser(bytes.NewReader(raw))
			r.ContentLength = int64(len(raw))
			s.fallback.ServeHTTP(w, r)
			return
		}
		if !loginPassword(hash, deckString(payload["currentPassword"])) {
			bad(403, "Current password is invalid.")
			return
		}
	} else {
		limited, err := consumeAuthThrottle(ctx, tx, now, []authThrottleScope{{"password-reset-confirm-ip", ip, 10}})
		if err != nil {
			fail(err)
			return
		}
		if limited {
			if commit() {
				bad(429, "Too many password reset attempts. Please try again later.")
			}
			return
		}
		if !validRegistrationEmail(email) || token == "" || !validRegistrationPassword(newPassword) {
			if commit() {
				bad(400, "email, token and "+strings.ToLower(passwordRequirement)+" are required.")
			}
			return
		}
		// Acquire the same login scope locks as login before locking the account.
		for _, scope := range []loginScope{{"email", email}, {"ip", ip}} {
			if scope.identifier == "" {
				continue
			}
			if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "auth.login:"+scope.kind+":"+scope.identifier); err != nil {
				fail(err)
				return
			}
		}
		hash := loginHash(s.loginConfig.appSecret, token)
		var current string
		err = tx.QueryRow(ctx, `SELECT u.id,u.email FROM app_user u JOIN password_reset_token t ON t.user_id=u.id WHERE t.token_hash=$1 FOR UPDATE OF u`, hash).Scan(&id, &current)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && strings.ToLower(current) != email) {
			if commit() {
				s.registrationAudit("auth.password_reset.failed", email, id)
				bad(400, resetTokenError)
			}
			return
		}
		if err != nil {
			fail(err)
			return
		}
		result, err := tx.Exec(ctx, `UPDATE password_reset_token SET used_at=$2,updated_at=$2 WHERE token_hash=$1 AND used_at IS NULL AND expires_at>$2`, hash, now)
		if err != nil {
			fail(err)
			return
		}
		if result.RowsAffected() == 0 {
			if commit() {
				s.registrationAudit("auth.password_reset.failed", email, id)
				bad(400, resetTokenError)
			}
			return
		}
	}
	hash, err := registrationPassword(newPassword)
	if err != nil {
		fail(err)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE app_user SET password=$2,updated_at=$3 WHERE id=$1`, id, hash, now)
	if err != nil {
		fail(err)
		return
	}
	// A password change invalidates outstanding reset links as well as sessions.
	_, err = tx.Exec(ctx, `UPDATE password_reset_token SET used_at=$2,updated_at=$2 WHERE user_id=$1 AND used_at IS NULL AND expires_at>$2`, id, now)
	if err != nil {
		fail(err)
		return
	}
	if err = revokePasswordSessions(ctx, tx, id, now); err != nil {
		fail(err)
		return
	}
	user, err := s.fullUser(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	if change {
		if commit() {
			writeJSON(w, 200, map[string]any{"user": user})
		}
		return
	}
	_, err = tx.Exec(ctx, `UPDATE login_attempt SET failure_count=0,last_failed_at=NULL,lockout_until=NULL,updated_at=$3 WHERE (scope='email' AND identifier=$1) OR (scope='ip' AND identifier=$2)`, email, ip, now)
	if err != nil {
		fail(err)
		return
	}
	refresh, err := s.loginConfig.issueRefreshSession(ctx, tx, r, id, now, false)
	if err != nil {
		fail(err)
		return
	}
	roles, err := loginRoles(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	if !commit() {
		return
	}
	s.registrationAudit("auth.password_reset.completed", email, id)
	s.loginConfig.setSessionCookie(w, r, refresh, now)
	writeJSON(w, 200, map[string]any{"updated": true, "user": user, "token": loginJWT(s.secret, id, roles, now, s.loginConfig.accessTTL)})
}
