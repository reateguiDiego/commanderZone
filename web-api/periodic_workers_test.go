package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPeriodicLifecycleAndNotifications(t *testing.T) {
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
	s := service{db: db}
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	user, room, game := id(), id(), id()
	defer func() {
		db.Exec(ctx, `DELETE FROM lifecycle_notification_outbox WHERE topic=ANY($1)`, []string{"games/" + game, "rooms/" + room + "/waiting"})
		db.Exec(ctx, `DELETE FROM game_runtime_stop_queue WHERE game_id=$1`, game)
		db.Exec(ctx, `DELETE FROM game_runtime_closing WHERE game_id=$1`, game)
		db.Exec(ctx, `DELETE FROM game_moderation_evidence_queue WHERE game_id=$1`, game)
		db.Exec(ctx, `UPDATE room SET game_id=NULL WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM game WHERE id=$1`, game)
		db.Exec(ctx, `DELETE FROM room WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, user)
	}()
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, user, user+"@example.test", user[len(user)-20:], now)
	exec(`INSERT INTO room(id,owner_id,status,created_at,updated_at,visibility,mulligan_rule,first_mulligan_free) VALUES($1,$2,'started',$3,$3,'private','LONDON',true)`, room, user, now)
	exec(`INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision,requires_moderation_review) VALUES($1,$2,'active','{"version":1}',$3,$3,'{}','{}',1,1,1,1,true)`, game, room, now)
	exec(`UPDATE room SET game_id=$2 WHERE id=$1`, room, game)
	t.Setenv("GAME_ALL_DISCONNECTED_HOT_GRACE_SECONDS", "120")
	fence := int64(1)
	h := runtimeHandoff{EventID: "disconnect:" + game, GameID: game, Type: "game.all_players_disconnected", Version: 1, Generation: 1, Fencing: &fence, OccurredAt: now.Add(-3 * time.Minute)}
	t.Setenv("GAME_RUNTIME_TICKET_SECRET", "test-runtime-secret")
	req := func(h runtimeHandoff, valid bool) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(h)
		r := httptest.NewRequest("POST", "/internal/runtime/lifecycle", strings.NewReader(string(raw)))
		if valid {
			m := hmac.New(sha256.New, []byte("test-runtime-secret"))
			m.Write(raw)
			r.Header.Set("X-CommanderZone-Signature", hex.EncodeToString(m.Sum(nil)))
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := req(h, false); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := req(h, true); w.Code != 200 || !strings.Contains(w.Body.String(), "applied") {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := req(h, true); w.Code != 200 || !strings.Contains(w.Body.String(), "duplicate") {
		t.Fatal(w.Code, w.Body.String())
	}
	found, err := s.sweepDisconnectedGame(ctx, now, 1800)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	var action string
	if err = db.QueryRow(ctx, `SELECT action FROM game_runtime_stop_queue WHERE game_id=$1`, game).Scan(&action); err != nil || action != "hibernate" {
		t.Fatal(action, err)
	}
	result, err := s.drainRuntimeStops(ctx, 1, func(_ context.Context, g, a string) error {
		if g != game || a != "hibernate" {
			t.Fatal(g, a)
		}
		return errors.New("temporary")
	})
	if err != nil || result.retried != 1 {
		t.Fatal(result, err)
	}
	exec(`UPDATE game_runtime_stop_queue SET available_at=now() WHERE game_id=$1`, game)
	var mu sync.Mutex
	calls := 0
	call := func(_ context.Context, g, a string) error { mu.Lock(); calls++; mu.Unlock(); return nil }
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := s.drainRuntimeStops(ctx, 1, call); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatal(calls)
	}
	h.EventID = "cancel:" + game
	h.Type = "game.all_disconnected_cancelled"
	h.OccurredAt = now
	if w := req(h, true); w.Code != 200 || !strings.Contains(w.Body.String(), "applied") {
		t.Fatal(w.Code, w.Body.String())
	}
	h.EventID = "old:" + game
	h.Type = "game.all_players_disconnected"
	h.OccurredAt = now.Add(-time.Minute)
	if w := req(h, true); w.Code != 200 || !strings.Contains(w.Body.String(), "stale") {
		t.Fatal(w.Code, w.Body.String())
	}
	h.EventID = "disconnect2:" + game
	h.OccurredAt = now.Add(time.Second)
	if w := req(h, true); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	found, err = s.sweepDisconnectedGame(ctx, now.Add(time.Hour), 1800)
	if err != nil || !found {
		t.Fatal(found, err)
	}
	var status, roomStatus, reason string
	if err = db.QueryRow(ctx, `SELECT g.status,r.status,g.finish_reason FROM game g JOIN room r ON r.id=g.room_id WHERE g.id=$1`, game).Scan(&status, &roomStatus, &reason); err != nil || status != "finished" || roomStatus != "archived" || reason != "all_disconnected_expired" {
		t.Fatal(status, roomStatus, reason, err)
	}
	if err = db.QueryRow(ctx, `SELECT action FROM game_runtime_stop_queue WHERE game_id=$1`, game).Scan(&action); err != nil || action != "stop" {
		t.Fatal(action, err)
	}
	failed := true
	var events []string
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failed {
			w.WriteHeader(503)
			return
		}
		r.ParseForm()
		events = append(events, r.Form.Get("topic")+" "+r.Form.Get("data"))
		w.WriteHeader(200)
	}))
	defer hub.Close()
	s.events = publisher{endpoint: hub.URL, secret: []byte("test"), client: hub.Client()}
	if found, err = s.dispatchLifecycleNotification(ctx); err != nil || !found {
		t.Fatal(found, err)
	}
	var attempts int
	if err = db.QueryRow(ctx, `SELECT max(attempts) FROM lifecycle_notification_outbox WHERE topic=$1`, "games/"+game).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatal(attempts, err)
	}
	failed = false
	exec(`UPDATE lifecycle_notification_outbox SET available_at=now() WHERE topic=ANY($1)`, []string{"games/" + game, "rooms/" + room + "/waiting"})
	for i := 0; i < 10; i++ {
		found, e := s.dispatchLifecycleNotification(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if !found {
			break
		}
	}
	if len(events) != 5 || !strings.Contains(events[len(events)-1], "room.deleted") {
		t.Fatal(events)
	}
}
