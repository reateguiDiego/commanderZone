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

func TestReportInput(t *testing.T) {
	for _, test := range []struct {
		payload map[string]any
		valid   bool
	}{
		{map[string]any{"source": "profile", "category": "harassment", "reportedUserId": "u"}, true},
		{map[string]any{"source": "game_player", "category": "harassment", "reportedUserId": "u", "gameId": "g"}, true},
		{map[string]any{"source": "chat_message", "category": "harassment", "gameId": "g", "messageId": "m"}, true},
		{map[string]any{"source": "chat_message", "category": "harassment", "gameId": "g", "messageId": "m", "reportedUserId": "u"}, false},
		{map[string]any{"source": "legacy", "category": "harassment", "reportedUserId": "u"}, false},
		{map[string]any{"source": "profile", "category": "harassment", "reportedUserId": "u", "comment": strings.Repeat("x", 2001)}, false},
	} {
		_, msg := parseReportInput(test.payload)
		if (msg == "") != test.valid {
			t.Fatal(test, msg)
		}
	}
}

func TestModerationReportSubmissionAndRead(t *testing.T) {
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
			pool.Exec(ctx, `DELETE FROM user_report WHERE reporter_id=ANY($1) OR reported_user_id=ANY($1)`, ids)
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
		if _, err = pool.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2)`, id, role); err != nil {
			t.Fatal(err)
		}
		return id
	}
	reporter, target, admin := create("ROLE_USER"), create("ROLE_USER"), create("ROLE_ADMIN")
	secret := []byte("test-secret")
	s := service{db: pool, secret: secret, loginConfig: &loginConfig{appSecret: secret}, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(actor, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, actor, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	body := `{"source":"profile","category":"harassment","reportedUserId":"` + target + `"}`
	results := make(chan *httptest.ResponseRecorder, 4)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- request(reporter, "POST", "/reports", body) }()
	}
	wg.Wait()
	close(results)
	var reportID string
	success, duplicates := 0, 0
	for w := range results {
		switch w.Code {
		case 201:
			success++
			var response struct{ Report struct{ ID string } }
			json.Unmarshal(w.Body.Bytes(), &response)
			reportID = response.Report.ID
		case 409:
			duplicates++
		default:
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if success != 1 || duplicates != 3 {
		t.Fatal(success, duplicates)
	}
	var made, received, queued int
	if err = pool.QueryRow(ctx, `SELECT (SELECT reports_made_count FROM app_user WHERE id=$1),(SELECT reports_received_count FROM app_user WHERE id=$2),(SELECT count(*) FROM report_profile_evidence_queue WHERE report_id=$3)`, reporter, target, reportID).Scan(&made, &received, &queued); err != nil || made != 1 || received != 1 || queued != 1 {
		t.Fatal(made, received, queued, err)
	}
	if _, err = pool.Exec(ctx, `UPDATE user_report SET status='pending_review',reported_user_snapshot='{"user":{"displayName":"Frozen"}}' WHERE id=$1`, reportID); err != nil {
		t.Fatal(err)
	}
	w := request(admin, "GET", "/admin/reports/"+reportID, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Frozen") {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err = pool.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_ADMIN')`, target); err != nil {
		t.Fatal(err)
	}
	w = request(admin, "GET", "/admin/reports/"+reportID, "")
	if w.Code != 403 {
		t.Fatal(w.Code, w.Body.String())
	}
}
