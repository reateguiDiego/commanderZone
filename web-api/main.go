package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type claims struct {
	ID           string `json:"id"`
	Exp          int64  `json:"exp"`
	Iat          int64  `json:"iat"`
	Nbf          int64  `json:"nbf"`
	Impersonated bool   `json:"impersonated"`
}

func authenticate(header string, secret []byte, now int64) (claims, bool) {
	var c claims
	if !strings.HasPrefix(header, "Bearer ") {
		return c, false
	}
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		return c, false
	}
	decode := base64.RawURLEncoding.DecodeString
	rawHeader, err := decode(parts[0])
	if err != nil {
		return c, false
	}
	var metadata struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(rawHeader, &metadata) != nil || metadata.Alg != "HS256" {
		return c, false
	}
	signature, err := decode(parts[2])
	if err != nil {
		return c, false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(signature, mac.Sum(nil)) {
		return c, false
	}
	payload, err := decode(parts[1])
	if err != nil || json.Unmarshal(payload, &c) != nil {
		return c, false
	}
	return c, c.ID != "" && c.Exp > now && c.Iat <= now && c.Nbf <= now
}

// The prototype delegates activity, daily visits and presence publication to
// the existing Symfony endpoint when these need updating. It does not call
// Symfony for the common path where both activity records are already fresh.
const eligibility = `SELECT COALESCE(last_seen_at > (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') - interval '30 seconds', false)
 AND EXISTS (SELECT 1 FROM user_daily_visit WHERE user_id = app_user.id AND visit_date = (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')::date)
 FROM app_user WHERE id=$1`
const friendsSQL = `SELECT
 (SELECT count(*) FROM friendship f JOIN app_user a ON a.id = CASE WHEN f.requester_id=$1 THEN f.recipient_id ELSE f.requester_id END
 WHERE f.status='accepted' AND (f.requester_id=$1 OR f.recipient_id=$1) AND a.last_seen_at >= (CURRENT_TIMESTAMP AT TIME ZONE 'UTC') - interval '5 minutes'),
 (SELECT count(*) FROM friendship WHERE recipient_id=$1 AND status='pending'),
 (SELECT count(*) FROM room_invite WHERE recipient_id=$1 AND status='pending')`
const messagesSQL = `SELECT count(*), count(*) FILTER (WHERE read_at IS NULL) FROM user_message WHERE recipient_id=$1`

type service struct {
	db       *pgxpool.Pool
	secret   []byte
	fallback http.Handler
}

func (s service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !isMigratedRead(r.URL.Path) {
		s.fallback.ServeHTTP(w, r)
		return
	}
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok || c.Impersonated {
		s.fallback.ServeHTTP(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	var eligible bool
	if err := s.db.QueryRow(ctx, eligibility, c.ID).Scan(&eligible); err != nil || !eligible {
		s.fallback.ServeHTTP(w, r)
		return
	}
	var a, b, d int64
	var result any
	var err error
	switch r.URL.Path {
	case "/friends/summary":
		err = s.db.QueryRow(ctx, friendsSQL, c.ID).Scan(&a, &b, &d)
		result = map[string]int64{"onlineFriendsCount": a, "incomingRequestsCount": b, "roomInvitesCount": d}
	case "/messages/summary":
		err = s.db.QueryRow(ctx, messagesSQL, c.ID).Scan(&a, &b)
		result = map[string]int64{"totalCount": a, "unreadCount": b}
	case "/messages":
		result, err = s.readMessages(ctx, c.ID)
	case "/friends/search":
		result, err = s.searchFriends(ctx, c.ID, r.URL.Query().Get("q"))
	default:
		result, err = s.readFriends(ctx, c.ID, r.URL.Path)
	}
	if err != nil {
		s.fallback.ServeHTTP(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-CZ-Backend", "go")
	json.NewEncoder(w).Encode(result)
}
func isMigratedRead(path string) bool {
	switch path {
	case "/friends/summary", "/messages/summary", "/messages", "/friends", "/friends/requests/incoming", "/friends/requests/outgoing", "/friends/search":
		return true
	}
	return false
}
func main() {
	secret := os.Getenv("JWT_SECRET_KEY")
	if secret == "" {
		log.Fatal("JWT_SECRET_KEY required")
	}
	upstream, err := url.Parse(os.Getenv("SYMFONY_URL"))
	if err != nil || upstream.Host == "" {
		log.Fatal("SYMFONY_URL required")
	}
	db, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.ModifyResponse = func(r *http.Response) error { r.Header.Set("X-CZ-Backend", "symfony"); return nil }
	server := http.Server{Addr: ":8092", Handler: service{db, []byte(secret), proxy}, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 20 * time.Second}
	log.Fatal(server.ListenAndServe())
}
