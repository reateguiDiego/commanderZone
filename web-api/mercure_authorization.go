package main

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Cookies must be scoped to a domain shared by the API and the hub.
func mercureCookieDomain(requestHost, hubHost string) (string, bool) {
	requestHost = strings.ToLower(requestHost)
	hubHost = strings.ToLower(hubHost)
	if requestHost == hubHost {
		return "", true
	}
	if net.ParseIP(requestHost) != nil || net.ParseIP(hubHost) != nil {
		return "", false
	}
	// The public deployment uses sibling subdomains of one domain.
	if strings.HasSuffix(requestHost, "."+hubHost) {
		return hubHost, true
	}
	if strings.HasSuffix(hubHost, "."+requestHost) {
		return requestHost, true
	}
	a, b := strings.Split(requestHost, "."), strings.Split(hubHost, ".")
	if len(a) < 3 || len(b) < 3 {
		return "", false
	}
	common := []string{}
	for i, j := len(a)-1, len(b)-1; i >= 0 && j >= 0 && a[i] == b[j]; i, j = i-1, j-1 {
		common = append([]string{a[i]}, common...)
	}
	if len(common) < 2 {
		return "", false
	}
	return strings.Join(common, "."), true
}

func (s service) mercureAuthorize(w http.ResponseWriter, r *http.Request) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		writeJSON(w, 401, map[string]string{"error": "Authentication required."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var role string
	err := s.db.QueryRow(ctx, `SELECT CASE WHEN EXISTS(SELECT 1 FROM app_user_role WHERE user_id=u.id AND role_code IN ('ROLE_OWNER','ROLE_ADMIN')) THEN 'admin' ELSE 'user' END FROM app_user u WHERE u.id=$1`, c.ID).Scan(&role)
	if err == pgx.ErrNoRows {
		writeJSON(w, 401, map[string]string{"error": "Authentication required."})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if len(s.events.secret) == 0 {
		writeJSON(w, 503, map[string]string{"error": "Mercure unavailable."})
		return
	}
	hubURL := os.Getenv("MERCURE_PUBLIC_URL")
	if hubURL == "" {
		hubURL = os.Getenv("MERCURE_URL")
	}
	if hubURL == "" {
		hubURL = "http://127.0.0.1:3000/.well-known/mercure"
	}
	hub, err := url.Parse(hubURL)
	if err != nil || hub.Hostname() == "" {
		writeJSON(w, 503, map[string]string{"error": "Mercure unavailable."})
		return
	}
	host := r.Host
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	domain, compatible := mercureCookieDomain(host, hub.Hostname())
	if !compatible {
		w.WriteHeader(204)
		return
	}
	topics := []string{"friends/users/" + c.ID, "rooms/invites/users/" + c.ID, "messages/users/" + c.ID}
	if role == "admin" && !c.Impersonated {
		topics = append(topics, "admin/reports/summary")
	}
	expiration := time.Unix(c.Exp, 0)
	token := signedLoginJWT(s.events.secret, map[string]any{"exp": expiration.Unix(), "mercure": map[string]any{"subscribe": topics}})
	path := hub.Path
	if path == "" {
		path = "/.well-known/mercure"
	}
	http.SetCookie(w, &http.Cookie{Name: "mercureAuthorization", Value: token, Path: path, Domain: domain, Expires: expiration, HttpOnly: true, Secure: hub.Scheme == "https", SameSite: http.SameSiteLaxMode})
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
}
