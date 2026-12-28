package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestImpersonatedPresenceDoesNotModifyTarget(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	target, observer := id(), id()
	defer func() {
		db.Exec(ctx, `DELETE FROM friendship WHERE requester_id=$1 OR recipient_id=$1`, target)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, []string{target, observer})
	}()
	now := time.Now().UTC().Truncate(time.Second)
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	for _, u := range []string{target, observer} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at) VALUES($1,$2,$3,'test',$4,$4,$4)`, u, u+"@example.test", u[len(u)-20:], now)
	}
	exec(`INSERT INTO friendship(id,requester_id,recipient_id,relation_key,status,created_at,updated_at) VALUES($1,$2,$3,least($2::varchar,$3::varchar)||':'||greatest($2::varchar,$3::varchar),'accepted',$4,$4)`, id(), observer, target, now)
	var events atomic.Int32
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { events.Add(1); w.WriteHeader(200) }))
	defer hub.Close()
	secret := []byte("test-secret")
	s := service{db: db, activity: &activityCache{}, secret: secret, visitSecret: secret, loginConfig: &loginConfig{}, events: publisher{endpoint: hub.URL, secret: secret, client: hub.Client()}, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	impersonated := signedLoginJWT(secret, map[string]any{"id": target, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "impersonated": true, "impersonatorId": observer, "targetUserId": target})
	real := loginJWT(secret, target, []string{"ROLE_USER"}, now, time.Hour)
	request := func(method, path, token string, want int) map[string]any {
		t.Helper()
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	check := func(expected *time.Time, visitCount int) {
		t.Helper()
		var seen *time.Time
		var visits int
		if err := db.QueryRow(ctx, `SELECT last_seen_at,(SELECT count(*) FROM user_daily_visit WHERE user_id=$1) FROM app_user WHERE id=$1`, target).Scan(&seen, &visits); err != nil {
			t.Fatal(err)
		}
		if (expected == nil) != (seen == nil) || expected != nil && !expected.Equal(*seen) || visits != visitCount {
			t.Fatal(seen, visits, expected, visitCount)
		}
	}
	if data := request("GET", "/me", impersonated, 200); analysisPath(data, "user", "id") != target {
		t.Fatal(data)
	}
	request("GET", "/themes", impersonated, 200)
	request("POST", "/me/offline", impersonated, 204)
	check(nil, 0)
	if events.Load() != 0 {
		t.Fatal("impersonation published presence")
	}
	request("GET", "/me", real, 200)
	var seen time.Time
	if err = db.QueryRow(ctx, `SELECT last_seen_at FROM app_user WHERE id=$1`, target).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	check(&seen, 1)
	before := events.Load()
	request("GET", "/me", impersonated, 200)
	request("POST", "/me/offline", impersonated, 204)
	check(&seen, 1)
	if events.Load() != before {
		t.Fatal("impersonation changed online presence")
	}
	request("POST", "/me/offline", real, 204)
	check(nil, 1)
	if events.Load() != before+1 {
		t.Fatal("real logout did not publish presence")
	}
	request("GET", "/me", real, 200)
	if events.Load() != before+2 {
		t.Fatal("reconnection did not publish presence")
	}
}
