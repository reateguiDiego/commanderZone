package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthCORS(t *testing.T) {
	handler := corsHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }), `^https?://localhost(:[0-9]+)?$`)
	for _, test := range []struct {
		origin, method string
		status         int
	}{{"http://localhost:4200", "POST", 200}, {"https://evil.example", "POST", 403}, {"", "POST", 200}, {"https://evil.example", "GET", 200}, {"http://localhost:4200", "OPTIONS", 204}} {
		r := httptest.NewRequest(test.method, "/auth/refresh", nil)
		r.Header.Set("Origin", test.origin)
		if test.method == "OPTIONS" {
			r.Header.Set("Access-Control-Request-Method", "POST")
			r.Header.Set("Access-Control-Request-Headers", "Content-Type, Authorization")
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Fatal(test, w.Code)
		}
		if test.origin == "http://localhost:4200" && w.Header().Get("Access-Control-Allow-Origin") != test.origin {
			t.Fatal("missing CORS origin")
		}
		if test.origin == "https://evil.example" && w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatal("untrusted origin allowed")
		}
	}
}
