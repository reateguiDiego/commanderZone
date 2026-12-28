package main

import (
	"context"
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestLoginOverloadKeepsSessionRoutesAvailable(t *testing.T) {
	t.Setenv("APP_SECRET", "test-secret")
	config := loadLoginConfig()
	s := service{loginConfig: config}
	for i := 0; i < cap(config.loginSlots); i++ {
		config.loginSlots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if config.admitLogin(ctx) || len(config.loginWaiting) != 0 {
		t.Fatal("canceled login retained capacity")
	}
	for i := 0; i < cap(config.loginWaiting); i++ {
		config.loginWaiting <- struct{}{}
	}
	w := httptest.NewRecorder()
	request := httptest.NewRequest("POST", "/auth/login", strings.NewReader(`{"email":"user@example.test","password":"Password123!"}`))
	request.Header.Set("Origin", "https://example.test")
	corsHandler(s, `^https://example\.test$`).ServeHTTP(w, request)
	if !strings.Contains(w.Header().Get("Access-Control-Expose-Headers"), "Retry-After") {
		t.Fatal("browser cannot read the login retry delay")
	}
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "2" || w.Header().Get("Set-Cookie") != "" {
		t.Fatal(w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("POST", "/auth/refresh", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
}

func TestLoginJWTCompatibility(t *testing.T) {
	now := time.Unix(1800000000, 0)
	secret := []byte("test-secret")
	token := loginJWT(secret, "user-id", []string{"ROLE_USER", "ROLE_ADMIN"}, now, 15*time.Minute)
	c, ok := authenticate("Bearer "+token, secret, now.Unix())
	if !ok || c.ID != "user-id" || c.Exp-c.Iat != 900 {
		t.Fatal("JWT rejected")
	}
	if _, ok = authenticate("Bearer "+token, secret, now.Add(15*time.Minute).Unix()); ok {
		t.Fatal("expired JWT accepted")
	}
	if _, ok = authenticate("Bearer "+token, []byte("different"), now.Unix()); ok {
		t.Fatal("invalid signature accepted")
	}
}

func TestLoginPasswordSymfonyBcrypt(t *testing.T) {
	for _, password := range []string{"Password123!", strings.Repeat("x", 100), "password\x00suffix"} {
		normalized := password
		if len(password) > 72 || strings.ContainsRune(password, 0) {
			digest := sha512.Sum512([]byte(password))
			normalized = base64.StdEncoding.EncodeToString(digest[:])[:72]
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(normalized), bcrypt.MinCost)
		if err != nil {
			t.Fatal(err)
		}
		phpHash := strings.Replace(string(hash), "$2a$", "$2y$", 1)
		if !loginPassword(phpHash, password) || loginPassword(phpHash, password+"wrong") {
			t.Fatal("unexpected password verification result")
		}
	}
}

func TestLoginFailureWindow(t *testing.T) {
	now := time.Unix(1800000000, 0)
	attempt := loginAttempt{count: 5, first: &now}
	if attempt.active(now.Add(899*time.Second)) != 5 || attempt.active(now.Add(900*time.Second)) != 0 {
		t.Fatal("incorrect failure window")
	}
}
