package main

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func googleTestIssuer(t *testing.T) (*googleVerifier, func(googleClaims) string, *atomic.Int32) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{"kid": "key1", "kty": "RSA", "n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes())}}})
	}))
	t.Cleanup(server.Close)
	v := &googleVerifier{audiences: map[string]bool{"local-client": true}, uri: server.URL, client: server.Client()}
	sign := func(c googleClaims) string {
		header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","kid":"key1"}`))
		raw, _ := json.Marshal(c)
		content := header + "." + base64.RawURLEncoding.EncodeToString(raw)
		digest := sha256.Sum256([]byte(content))
		signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		if err != nil {
			t.Fatal(err)
		}
		return content + "." + base64.RawURLEncoding.EncodeToString(signature)
	}
	return v, sign, &requests
}
func TestGoogleCredentialVerification(t *testing.T) {
	v, sign, requests := googleTestIssuer(t)
	now := time.Now()
	valid := googleClaims{Subject: "subject", Email: "PLAYER@example.test", Name: "Player", Issuer: "https://accounts.google.com", Audience: "local-client", Exp: now.Add(time.Hour).Unix(), EmailVerified: true}
	token := sign(valid)
	c, err := v.verify(context.Background(), token, now)
	if err != nil || c.Email != "player@example.test" {
		t.Fatal(c, err)
	}
	for _, change := range []func(*googleClaims){func(c *googleClaims) { c.Audience = "wrong" }, func(c *googleClaims) { c.Issuer = "wrong" }, func(c *googleClaims) { c.Exp = now.Unix() }, func(c *googleClaims) { c.EmailVerified = false }, func(c *googleClaims) { c.Subject = "" }} {
		invalid := valid
		change(&invalid)
		if _, err = v.verify(context.Background(), sign(invalid), now); err == nil {
			t.Fatal("invalid claims accepted")
		}
	}
	parts := strings.Split(token, ".")
	parts[2] = base64.RawURLEncoding.EncodeToString(make([]byte, 256))
	if _, err = v.verify(context.Background(), strings.Join(parts, "."), now); err == nil {
		t.Fatal("invalid signature accepted")
	}
	if requests.Load() != 1 {
		t.Fatal("public key cache missed")
	}
	if _, err = v.verify(context.Background(), sign(valid), now.Add(2*time.Hour)); err == nil {
		t.Fatal("expired credential accepted")
	}
	if requests.Load() != 2 {
		t.Fatal("expired public keys were not refreshed")
	}
}
func TestGoogleExchangeIntegration(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	verifier, sign, _ := googleTestIssuer(t)
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	email := "go-google-" + id + "@example.test"
	name := "Google " + id[len(id)-10:]
	
	defer pool.Exec(ctx, `DELETE FROM app_user WHERE email=$1`, email)
	c := googleClaims{Subject: id, Email: email, Name: name, Issuer: "https://accounts.google.com", Audience: "local-client", Exp: time.Now().Add(time.Hour).Unix(), EmailVerified: true}
	s := service{db: pool, secret: []byte("test-secret"), loginConfig: &loginConfig{appSecret: []byte("test-secret"), accessTTL: 15 * time.Minute, refreshTTL: time.Hour}, google: verifier}
	exchange := func(credential string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(map[string]string{"credential": credential})
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "/auth/google/exchange", strings.NewReader(string(raw))))
		return w
	}
	token := sign(c)
	first := exchange(token)
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	second := exchange(token)
	if second.Code != 200 {
		t.Fatal(second.Code, second.Body.String())
	}
	var count, identities, messages, sessions int
	if err = pool.QueryRow(ctx, `SELECT count(*),(SELECT count(*) FROM auth_identity WHERE provider_user_id=$2),(SELECT count(*) FROM user_message WHERE recipient_id=(SELECT id FROM app_user WHERE email=$1)),(SELECT count(*) FROM refresh_session WHERE user_id=(SELECT id FROM app_user WHERE email=$1)) FROM app_user WHERE email=$1 AND email_verified_at IS NOT NULL`, email, id).Scan(&count, &identities, &messages, &sessions); err != nil || count != 1 || identities != 1 || messages != 1 || sessions != 2 {
		t.Fatal(count, identities, messages, sessions, err)
	}
	var response map[string]string
	json.Unmarshal(second.Body.Bytes(), &response)
	if _, ok := authenticate("Bearer "+response["token"], s.secret, time.Now().Unix()); !ok {
		t.Fatal("invalid local token")
	}
	c.Subject = id + "-other"
	collision := exchange(sign(c))
	if collision.Code != 409 || !strings.Contains(collision.Body.String(), "link_required") {
		t.Fatal(collision.Code, collision.Body.String())
	}
}

