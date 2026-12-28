package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestActivityDeadline(t *testing.T) {
	seen := time.Date(2026, 12, 31, 23, 59, 52, 0, time.UTC)
	if got := activityDeadline(seen); !got.Equal(seen.Add(8 * time.Second)) {
		t.Fatal(got)
	}
	seen = seen.Add(time.Hour)
	if got := activityDeadline(seen); !got.Equal(seen.Add(30 * time.Second)) {
		t.Fatal(got)
	}
}

func TestActivityCacheRetriesAndExpires(t *testing.T) {
	cache := &activityCache{}
	ctx := context.Background()
	calls := 0
	load := func() (bool, time.Time, error) {
		calls++
		until := time.Now().Add(time.Minute)
		switch calls {
		case 1:
			return false, until, errors.New("database unavailable")
		case 2:
			return false, until, nil
		case 3:
			return true, time.Now().Add(-time.Second), nil
		}
		return true, until, nil
	}
	for i := 1; i <= 5; i++ {
		ok, err := cache.check(ctx, "user", load)
		if ok != (i >= 3) || (err != nil) != (i == 1) {
			t.Fatalf("check %d: %v %v", i, ok, err)
		}
	}
	if calls != 4 {
		t.Fatalf("calls: %d", calls)
	}
}

func TestActivityCacheInvalidationDuringLoad(t *testing.T) {
	cache := &activityCache{}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		cache.check(context.Background(), "user", func() (bool, time.Time, error) {
			close(started)
			<-release
			return true, time.Now().Add(time.Minute), nil
		})
	}()
	<-started
	cache.invalidate("user")
	close(release)
	<-finished
	ok, err := cache.check(context.Background(), "user", func() (bool, time.Time, error) {
		return false, time.Time{}, nil
	})
	if ok || err != nil {
		t.Fatal("invalidated result reused", err)
	}
}

type activityQueries struct{ count atomic.Int32 }

func (q *activityQueries) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.HasPrefix(data.SQL, "SELECT last_seen_at,EXISTS(") {
		q.count.Add(1)
	}
	return ctx
}

func (*activityQueries) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func TestActivityNavigationAndSessions(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	queries := &activityQueries{}
	cfg.ConnConfig.Tracer = queries
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := db.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at) VALUES($1,$2,$3,'test',$4,$4,$4)`, id, id+"@example.test", id[len(id)-20:], now); err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM app_user WHERE id=$1", id)
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, visitSecret: secret, activity: &activityCache{},
		loginConfig: &loginConfig{appSecret: secret, refreshTTL: time.Hour, accessTTL: time.Hour}}
	token := loginJWT(secret, id, []string{"ROLE_USER"}, now, time.Hour)
	request := func(method, path string, want int) {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%s %s: got %d want %d", method, path, w.Code, want)
		}
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			request("GET", "/friends/summary", 200)
		}()
	}
	wg.Wait()
	for i := 0; i < 10; i++ {
		request("GET", "/messages/summary", 200)
		request("GET", "/decks", 200)
	}
	if got := queries.count.Load(); got != 1 {
		t.Fatalf("40 reads: %d activity queries", got)
	}
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	refresh, err := s.loginConfig.issueRefreshSession(ctx, tx, httptest.NewRequest("POST", "/auth/login", nil), id, now, false)
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	session := func(path, value string, want int) string {
		r := httptest.NewRequest("POST", path, nil)
		r.AddCookie(&http.Cookie{Name: refreshCookieName, Value: value})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: got %d want %d", path, w.Code, want)
		}
		if want == http.StatusUnauthorized {
			return ""
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == refreshCookieName {
				return cookie.Value
			}
		}
		t.Fatal("missing refresh cookie")
		return ""
	}
	next := session("/auth/refresh", refresh, 200)
	if next == "" || next == refresh {
		t.Fatal("refresh cookie did not rotate")
	}
	request("GET", "/friends/summary", 200)
	if queries.count.Load() != 2 {
		t.Fatal("refresh did not invalidate activity")
	}
	session("/auth/logout", next, 204)
	request("GET", "/friends/summary", 200)
	if queries.count.Load() != 3 {
		t.Fatal("logout did not invalidate activity")
	}
	session("/auth/refresh", next, 401)
	r := httptest.NewRequest(http.MethodGet, "/me", nil)
	if ok, _, err := s.persistActivity(ctx, r, id, now.Add(24*time.Hour)); !ok || err != nil {
		t.Fatal(ok, err)
	}
	var visits int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM user_daily_visit WHERE user_id=$1", id).Scan(&visits); err != nil || visits != 2 {
		t.Fatal(visits, err)
	}
	request("DELETE", "/me", 204)
	request("GET", "/friends/summary", 401)
}
