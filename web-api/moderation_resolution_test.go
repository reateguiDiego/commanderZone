package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestModerationResolutionAndStrikes(t *testing.T) {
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
	var ids []string
	var reports []string
	snapshot, _ := deckUUID()
	defer func() {
		pool.Exec(ctx, `DELETE FROM user_report WHERE id=ANY($1)`, reports)
		pool.Exec(ctx, `DELETE FROM game_moderation_evidence_snapshot WHERE id=$1`, snapshot)
		pool.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, ids)
	}()
	exec := func(sql string, args ...any) {
		if _, e := pool.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	create := func(role string) string {
		id, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, id, id+"@example.test", id[len(id)-20:], now)
		ids = append(ids, id)
		exec(`INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2)`, id, role)
		return id
	}
	reporter, target, admin, owner, support := create("ROLE_USER"), create("ROLE_USER"), create("ROLE_ADMIN"), create("ROLE_OWNER"), create("ROLE_SUPPORT")
	secret := []byte("test-secret")
	s := service{db: pool, secret: secret, loginConfig: &loginConfig{appSecret: secret}, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(actor, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, actor, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	check := func(actor, method, path, body string, want int) map[string]any {
		w := request(actor, method, path, body)
		if w.Code != want {
			t.Fatalf("%s %s: %d != %d %s", method, path, w.Code, want, w.Body.String())
		}
		var result map[string]any
		json.Unmarshal(w.Body.Bytes(), &result)
		return result
	}
	report := func(reporter, target, status string) string {
		id, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		reports = append(reports, id)
		exec(`INSERT INTO user_report(id,reporter_id,reported_user_id,reporter_display_name,reported_user_display_name,source,category,status,created_at,updated_at) VALUES($1,$2,$3,'Reporter','Target','profile','harassment',$4,$5,$5)`, id, reporter, target, status, now)
		return id
	}
	first := report(reporter, target, "collecting_evidence")
	path := "/admin/reports/" + first
	strikePath := "/admin/users/" + target + "/strikes"
	profilePath := "/admin/users/" + target + "/moderation"
	check(admin, "PATCH", path+"/resolution", `{"outcome":"nothing"}`, 400)
	exec(`UPDATE user_report SET status='pending_review' WHERE id=$1`, first)
	check(support, "PATCH", path+"/resolution", `{"outcome":"nothing"}`, 403)
	check(admin, "PATCH", path+"/resolution", `{"outcome":"strike"}`, 400)
	check(admin, "DELETE", path, "", 400)
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- request(admin, "PATCH", path+"/resolution", `{"outcome":"strike","resolutionNote":" reviewed ","strikeDescription":" Abuse "}`)
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	var strikeID string
	for w := range results {
		if w.Code == 200 {
			success++
			var response map[string]any
			json.Unmarshal(w.Body.Bytes(), &response)
			strikeID = deckString(analysisMap(response["strike"])["id"])
		} else if w.Code != 400 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if success != 1 || strikeID == "" {
		t.Fatal(success, strikeID)
	}
	profile := check(admin, "GET", profilePath, "", 200)
	if analysisMap(profile["user"])["strikesCount"] != float64(1) {
		t.Fatal(profile)
	}
	check(admin, "GET", profilePath+"/messages", "", 200)
	check(admin, "POST", strikePath, `{"description":" second "}`, 201)
	check(admin, "DELETE", strikePath+"/"+strikeID, "", 200)
	check(admin, "DELETE", strikePath+"/"+strikeID, "", 404)
	check(admin, "POST", "/admin/users/"+owner+"/strikes", `{"description":"blocked"}`, 400)
	check(admin, "GET", "/admin/users/"+owner+"/moderation", "", 403)
	other := report(support, target, "pending_review")
	check(admin, "PATCH", "/admin/reports/"+other+"/resolution", `{"outcome":"nothing"}`, 200)
	game, _ := deckUUID()
	exec(`INSERT INTO game_moderation_evidence_snapshot(id,game_id,status,created_at,captured_at) VALUES($1,$2,'complete',$3,$3)`, snapshot, game, now)
	exec(`UPDATE user_report SET game_evidence_snapshot_id=$1 WHERE id=ANY($2)`, snapshot, []string{first, other})
	check(admin, "DELETE", path, "", 204)
	var n int
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM game_moderation_evidence_snapshot WHERE id=$1`, snapshot).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	check(admin, "DELETE", "/admin/reports/"+other, "", 204)
	if err = pool.QueryRow(ctx, `SELECT count(*) FROM game_moderation_evidence_snapshot WHERE id=$1`, snapshot).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	profile = check(admin, "GET", profilePath, "", 200)
	if analysisMap(profile["user"])["strikesCount"] != float64(1) {
		t.Fatal(profile)
	}
}
