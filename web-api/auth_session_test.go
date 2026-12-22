package main

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestRefreshCookiePrecedence(t *testing.T) {
	r := httptest.NewRequest("POST", "/auth/refresh", nil)
	r.Header.Set("Cookie", "other=x; commanderzone.refresh=; commanderzone.refresh=first%2Dtoken; commanderzone.refresh=second")
	if got := refreshTokenFromRequest(r); got != "first-token" {
		t.Fatalf("unexpected token %q", got)
	}
}

func TestRefreshSessionReplay(t *testing.T) {
	now := time.Unix(1800000000, 0)
	expires := now.Add(time.Hour)
	replacement := "next"
	state := refreshSessionState{expires: expires}
	if !state.active(now) || state.replay(now, 20*time.Second) {
		t.Fatal("active session misclassified")
	}
	state.rotated = &now
	state.replacement = &replacement
	if state.active(now) || state.replay(now.Add(20*time.Second), 20*time.Second) || !state.replay(now.Add(21*time.Second), 20*time.Second) {
		t.Fatal("invalid replay grace")
	}
	if !state.replay(expires.Add(time.Second), 20*time.Second) {
		t.Fatal("expired rotated session should remain replay candidate")
	}
	state = refreshSessionState{expires: expires, revoked: &now}
	if state.active(now) || state.replay(now, 0) {
		t.Fatal("revoked session misclassified")
	}
}

func TestSessionCookieClear(t *testing.T) {
	cfg := loginConfig{refreshTTL: time.Hour, domain: "example.test", secure: true}
	w := httptest.NewRecorder()
	cfg.setSessionCookie(w, httptest.NewRequest("POST", "https://example.test/auth/logout", nil), "", time.Now())
	cookies := w.Result().Cookies()
	if len(cookies) != 2 || cookies[0].Domain != "example.test" || cookies[1].Domain != "" {
		t.Fatal("cookie domains differ")
	}
	for _, c := range cookies {
		if c.MaxAge >= 0 || !c.HttpOnly || !c.Secure || c.Path != "/auth" {
			t.Fatal("incorrect cleared cookie")
		}
	}
}
