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

func TestLegacyEmptyProfileEvidence(t *testing.T) {
	raw, err := json.Marshal(reportProfileEvidence(map[string]any{}))
	if err != nil || string(raw) != "[]" {
		t.Fatal(string(raw), err)
	}
	if reportProfileEvidence(nil) != nil {
		t.Fatal("nil changed")
	}
}
func TestPhaseNineAdministrativeSecurity(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var ids []string
	defer func() {
		db.Exec(ctx, `DELETE FROM user_report WHERE reporter_id=ANY($1) OR reported_user_id=ANY($1)`, ids)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, ids)
	}()
	now := time.Now().UTC().Truncate(time.Second)
	create := func(role string) string {
		id, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, id, id+"@example.test", id[len(id)-20:], now); e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
		if _, e = db.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2)`, id, role); e != nil {
			t.Fatal(e)
		}
		return id
	}
	regular, support, admin, target := create("ROLE_USER"), create("ROLE_SUPPORT"), create("ROLE_ADMIN"), create("ROLE_USER")
	secret := []byte("test-secret")
	s := service{db: db, secret: secret, loginConfig: &loginConfig{appSecret: secret}, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) })}
	request := func(token, method, path, body string, want int) map[string]any {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d %s", method, path, w.Code, want, w.Body.String())
		}
		var result map[string]any
		json.Unmarshal(w.Body.Bytes(), &result)
		return result
	}
	token := func(id string) string { return loginJWT(secret, id, []string{"ROLE_OWNER"}, now, time.Hour) }
	impersonated := signedLoginJWT(secret, map[string]any{"id": admin, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(), "impersonated": true})
	paths := []struct{ method, path, body string }{
		{"GET", "/admin/users", ""},
		{"PATCH", "/admin/users/" + target, `{"premiumTier":"tier1"}`},
		{"DELETE", "/admin/users/" + target, ""},
		{"POST", "/admin/users/" + target + "/sessions/revoke", "{}"},
		{"POST", "/admin/users/" + target + "/impersonate", "{}"},
		{"GET", "/admin/users/" + target + "/moderation", ""},
		{"GET", "/admin/users/" + target + "/moderation/messages", ""},
		{"POST", "/admin/users/" + target + "/strikes", `{"description":"test"}`},
		{"DELETE", "/admin/users/" + target + "/strikes/absent", ""},
		{"GET", "/admin/reports", ""},
		{"GET", "/admin/reports/summary", ""},
		{"GET", "/admin/reports/absent", ""},
		{"PATCH", "/admin/reports/absent/resolution", `{"outcome":"nothing"}`},
		{"DELETE", "/admin/reports/absent", ""},
		{"POST", "/admin/messages", `{"recipientId":"` + target + `","subject":"test","body":"test"}`},
	}
	for _, p := range paths {
		request("", p.method, p.path, p.body, 401)
		request(token(regular), p.method, p.path, p.body, 403)
		request(impersonated, p.method, p.path, p.body, 403)
	}
	list := request(token(support), "GET", "/admin/users?q="+target+"&page=1&limit=10", "", 200)
	// Query uses display name/email, and the fixture email contains its ID.
	users := list["users"].([]any)
	if len(users) != 1 || analysisMap(users[0])["moderationCounters"] != nil {
		t.Fatal(list)
	}
	for _, p := range paths[5:] {
		request(token(support), p.method, p.path, p.body, 403)
	}
	request(token(regular), "POST", "/reports", `{"source":"profile","category":"harassment","reportedUserId":"`+target+`"} {}`, 400)
	request(token(admin), "POST", "/admin/users/"+target+"/strikes", `{"description":"valid"} {}`, 400)
	request(token(admin), "POST", "/admin/messages", `{"recipientId":"`+target+`","subject":"test","body":"test","delivery":"internal"}`, 201)
	messages := request(token(admin), "GET", "/admin/users/"+target+"/moderation/messages", "", 200)
	if len(messages["messages"].([]any)) != 1 {
		t.Fatal(messages)
	}
	if _, err = db.Exec(ctx, `DELETE FROM app_user_role WHERE user_id=$1 AND role_code='ROLE_ADMIN'`, admin); err != nil {
		t.Fatal(err)
	}
	request(token(admin), "GET", "/admin/reports/summary", "", 403)
	request(token(admin), "POST", "/admin/messages", `{"recipientId":"`+target+`","subject":"test","body":"test"}`, 403)
}
