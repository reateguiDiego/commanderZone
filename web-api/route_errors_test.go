package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNativeAuthenticationDoesNotUseLegacyProxy(t *testing.T) {
	s := service{
		loginConfig: &loginConfig{},
		fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Fatalf("unexpected legacy request: %s %s", r.Method, r.URL.Path)
		}),
	}
	for _, route := range []struct{ method, path string }{
		{"GET", "/friends/summary"},
		{"GET", "/messages"},
		{"GET", "/rooms"},
		{"GET", "/me"},
		{"DELETE", "/me"},
		{"GET", "/admin/users"},
		{"POST", "/reports"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequest(route.method, route.path, nil))
			if w.Code != http.StatusUnauthorized || w.Header().Get("X-CZ-Backend") != "go" {
				t.Fatalf("expected native 401, got %d: %s", w.Code, w.Body.String())
			}
		})
	}
}
