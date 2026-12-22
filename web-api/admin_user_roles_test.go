package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminRoleAndImpersonationIntegration(t *testing.T) {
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
	now := time.Now().UTC().Truncate(time.Second)
	ids := []string{}
	defer func() {
		if len(ids) > 0 {
			pool.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, ids)
		}
	}()
	create := func(role string) string {
		id, err := deckUUID()
		if err != nil {
			t.Fatal(err)
		}
		_, err = pool.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, id, id+"@example.test", id[len(id)-20:], now)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		_, err = pool.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2)`, id, role)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Owner uniqueness is global. Avoid modifying an existing owner.
	var ownerExists bool
	if err = pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user_role WHERE role_code='ROLE_OWNER')`).Scan(&ownerExists); err != nil {
		t.Fatal(err)
	}
	if ownerExists {
		t.Skip("local owner already exists")
	}
	owner := create("ROLE_OWNER")
	admin := create("ROLE_ADMIN")
	support := create("ROLE_SUPPORT")
	target := create("ROLE_USER")
	secret := []byte("test-secret")
	s := service{db: pool, secret: secret, loginConfig: &loginConfig{appSecret: secret}, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(actor, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, actor, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	path := "/admin/users/" + target
	for _, c := range []struct {
		actor, body string
		status      int
	}{{admin, `{"authorizationRole":"ROLE_ADMIN"}`, 403}, {support, `{"premiumTier":"tier1"}`, 403}, {owner, `{"authorizationRole":"ROLE_OWNER"}`, 409}, {owner, `{"authorizationRole":"ROLE_SUPPORT","premiumTier":"invalid"}`, 400}, {owner, `{"authorizationRole":"ROLE_SUPPORT","premiumTier":"tier2"}`, 200}} {
		w := request(c.actor, "PATCH", path, c.body)
		if w.Code != c.status {
			t.Fatalf("%d: %s", w.Code, w.Body.String())
		}
	}
	w := request(owner, "PATCH", "/admin/users/"+owner, `{"premiumTier":"tier1"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(admin, "POST", path+"/impersonate", "{}")
	if w.Code != 200 || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Body.String())
	}
	var b struct {
		Token string `json:"token"`
	}
	if json.Unmarshal(w.Body.Bytes(), &b) != nil {
		t.Fatal("invalid response")
	}
	c, ok := authenticate("Bearer "+b.Token, secret, time.Now().Unix())
	if !ok || !c.Impersonated || c.ID != target || c.Exp-c.Iat != 900 {
		t.Fatal(c, ok)
	}
	w = request(support, "POST", path+"/impersonate", "{}")
	if w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(owner, "POST", "/admin/users/"+owner+"/impersonate", "{}")
	if w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(owner, "PATCH", path, `{"authorizationRole":"ROLE_USER"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = request(support, "POST", path+"/impersonate", "{}")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var sessions int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM refresh_session WHERE user_id=$1`, target).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatal(sessions, err)
	}
}
