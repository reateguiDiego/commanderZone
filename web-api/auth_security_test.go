package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestImpersonatedAccountMutations(t *testing.T) {
	secret := []byte("test-secret")
	now := time.Now().Unix()
	raw, _ := json.Marshal(map[string]any{"id": "user", "iat": now, "exp": now + 900, "impersonated": true})
	prefix := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(prefix))
	jwt := prefix + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	s := service{secret: secret, loginConfig: &loginConfig{}}
	for _, route := range []struct{ method, path string }{{"PATCH", "/me"}, {"PATCH", "/me/avatar"}, {"PATCH", "/me/display-name-style"}, {"PATCH", "/me/password"}, {"PUT", "/themes"}, {"DELETE", "/me"}} {
		r := httptest.NewRequest(route.method, route.path, strings.NewReader("{}"))
		r.Header.Set("Authorization", "Bearer "+jwt)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("%s %s: %d", route.method, route.path, w.Code)
		}
	}
}
func TestUnknownLoginDummyHash(t *testing.T) {
	cost, err := bcrypt.Cost([]byte(loginDummyHash))
	if err != nil || cost != 13 {
		t.Fatal(cost, err)
	}
	if loginPasswordOrDummy("invalid-hash", "password") {
		t.Fatal("invalid hash accepted")
	}
}
