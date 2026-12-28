package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const refreshCookieName = "commanderzone.refresh"

func refreshTokenFromRequest(r *http.Request) string {
	for _, header := range r.Header.Values("Cookie") {
		for _, part := range strings.Split(header, ";") {
			name, value, ok := strings.Cut(strings.TrimSpace(part), "=")
			if ok && strings.TrimSpace(name) == refreshCookieName {
				decoded, err := url.QueryUnescape(strings.TrimSpace(value))
				if err == nil && decoded != "" {
					return decoded
				}
			}
		}
	}
	return ""
}

func (c *loginConfig) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, now time.Time) {
	cookie := http.Cookie{Name: refreshCookieName, Value: token, Path: "/auth", Domain: c.domain, Expires: now.Add(c.refreshTTL), MaxAge: int(c.refreshTTL.Seconds()), HttpOnly: true, Secure: c.secure || r.TLS != nil, SameSite: c.sameSite}
	if token == "" {
		cookie.Expires = now.AddDate(-1, 0, 0)
		cookie.MaxAge = -1
	}
	http.SetCookie(w, &cookie)
	if cookie.Domain != "" {
		cookie.Domain = ""
		http.SetCookie(w, &cookie)
	}
}

func loginRoles(ctx context.Context, tx pgx.Tx, id string) ([]string, error) {
	roles := []string{"ROLE_USER"}
	rows, err := tx.Query(ctx, `SELECT role_code FROM app_user_role WHERE user_id=$1 AND role_code<>'ROLE_USER' ORDER BY role_code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		if err = rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}

func (c *loginConfig) issueRefreshSession(ctx context.Context, tx pgx.Tx, r *http.Request, id string, now time.Time, used bool) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	sessionID, err := deckUUID()
	if err != nil {
		return "", err
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	agent := []rune(r.UserAgent())
	if len(agent) > 255 {
		agent = agent[:255]
	}
	var usedAt *time.Time
	if used {
		usedAt = &now
	}
	_, err = tx.Exec(ctx, `INSERT INTO refresh_session(id,user_id,token_hash,expires_at,created_at,updated_at,request_ip,request_user_agent,last_used_at) VALUES($1,$2,$3,$4,$5,$5,NULLIF($6,''),NULLIF($7,''),$8)`, sessionID, id, loginHash(c.appSecret, token), now.Add(c.refreshTTL), now, ip, string(agent), usedAt)
	return token, err
}

type refreshSessionState struct {
	expires          time.Time
	rotated, revoked *time.Time
	replacement      *string
}

func (s refreshSessionState) active(now time.Time) bool {
	return s.rotated == nil && s.revoked == nil && s.expires.After(now)
}
func (s refreshSessionState) replay(now time.Time, grace time.Duration) bool {
	candidate := s.replacement != nil || (s.rotated != nil && s.expires.After(now))
	return candidate && !(grace > 0 && s.rotated != nil && !s.rotated.Add(grace).Before(now))
}

func (s service) sessionAction(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	logout := r.URL.Path == "/auth/logout"
	unauthorized := func() { writeJSON(w, 401, map[string]string{"error": "Authentication required."}) }
	finishLogout := func() {
		if c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix()); ok && !c.Impersonated {
			s.activity.invalidate(c.ID)
		}
		s.loginConfig.setSessionCookie(w, r, "", time.Now().UTC())
		w.Header().Set("X-CZ-Backend", "go")
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
	}
	missing := func() {
		if logout {
			finishLogout()
		} else {
			unauthorized()
		}
	}
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	token := refreshTokenFromRequest(r)
	if token == "" {
		missing()
		return
	}
	hash := loginHash(s.loginConfig.appSecret, token)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	// Lock the account before the individual session so rotations and replay
	// revocation of different sessions belonging to the account serialize.
	var id string
	err = tx.QueryRow(ctx, `SELECT u.id FROM app_user u JOIN refresh_session s ON s.user_id=u.id WHERE s.token_hash=$1 FOR UPDATE OF u`, hash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		missing()
		return
	}
	if err != nil {
		fail()
		return
	}
	var state refreshSessionState
	err = tx.QueryRow(ctx, `SELECT expires_at,rotated_at,revoked_at,replaced_by_token_hash FROM refresh_session WHERE token_hash=$1 AND user_id=$2 FOR UPDATE`, hash, id).Scan(&state.expires, &state.rotated, &state.revoked, &state.replacement)
	if errors.Is(err, pgx.ErrNoRows) {
		missing()
		return
	}
	if err != nil {
		fail()
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	if logout {
		if state.active(now) {
			_, err = tx.Exec(ctx, `UPDATE refresh_session SET revoked_at=$2,updated_at=$2 WHERE token_hash=$1`, hash, now)
			if err != nil {
				fail()
				return
			}
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		s.activity.invalidate(id)
		finishLogout()
		return
	}
	if !state.active(now) {
		if state.replay(now, s.loginConfig.replayGrace) {
			_, err = tx.Exec(ctx, `UPDATE refresh_session SET revoked_at=$2,updated_at=$2 WHERE user_id=$1 AND rotated_at IS NULL AND revoked_at IS NULL AND expires_at>$2`, id, now)
			if err != nil {
				fail()
				return
			}
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		s.activity.invalidate(id)
		unauthorized()
		return
	}
	next, err := s.loginConfig.issueRefreshSession(ctx, tx, r, id, now, true)
	if err != nil {
		fail()
		return
	}
	_, err = tx.Exec(ctx, `UPDATE refresh_session SET replaced_by_token_hash=$2,rotated_at=$3,last_used_at=$3,updated_at=$3 WHERE token_hash=$1`, hash, loginHash(s.loginConfig.appSecret, next), now)
	if err != nil {
		fail()
		return
	}
	roles, err := loginRoles(ctx, tx, id)
	if err != nil {
		fail()
		return
	}
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	s.activity.invalidate(id)
	s.loginConfig.setSessionCookie(w, r, next, now)
	writeJSON(w, 200, map[string]string{"token": loginJWT(s.secret, id, roles, now, s.loginConfig.accessTTL)})
}
