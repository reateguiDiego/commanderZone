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

func TestGameplayServiceAccessAndStreams(t *testing.T) {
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
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	owner, player, other, room, game := id(), id(), id(), id(), id()
	defer func() {
		db.Exec(ctx, `UPDATE room SET game_id=NULL WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM game WHERE id=$1`, game)
		db.Exec(ctx, `DELETE FROM room WHERE id=$1`, room)
		db.Exec(ctx, `DELETE FROM app_user WHERE id=ANY($1)`, []string{owner, player, other})
	}()
	exec := func(sql string, args ...any) {
		if _, e := db.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Now().UTC().Truncate(time.Second)
	for _, u := range []string{owner, player, other} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,email_verified_at,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,$4,$4)`, u, u+"@example.test", u[len(u)-20:], now)
	}
	exec(`INSERT INTO room(id,owner_id,status,created_at,updated_at,visibility,mulligan_rule,first_mulligan_free) VALUES($1,$2,'started',$3,$3,'private','LONDON',true)`, room, owner, now)
	exec(`INSERT INTO room_player(id,room_id,user_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,'[]',$4,$4)`, id(), room, player, now)
	snapshot, _ := json.Marshal(map[string]any{"players": map[string]any{player: map[string]any{}}, "visibility": map[string]any{"viewerBits": map[string]any{player: 4}}})
	exec(`INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision) VALUES($1,$2,'active',$3::json,$4,$4,'{}','{}',1,1,1,2)`, game, room, string(snapshot), now)
	exec(`UPDATE room SET game_id=$2 WHERE id=$1`, room, game)
	public, private := id(), id()
	exec(`INSERT INTO game_chat_message(message_id,game_id,actor_id,actor_display_name,body,reactions,created_at,updated_at) VALUES($1,$2,$3,'Player','Public','[]',$4,$4)`, public, game, player, now)
	exec(`INSERT INTO game_chat_message(message_id,game_id,actor_id,actor_display_name,body,reactions,target_player_id,target_display_name,created_at,updated_at) VALUES($1,$2,$3,'Player','Private','[]',$4,'Other',$5,$5)`, private, game, player, other, now.Add(time.Second))
	secret := []byte("test-secret")
	t.Setenv("GAME_RUNTIME_TICKET_SECRET", "runtime-secret")
	t.Setenv("GAME_RUNTIME_WEBSOCKET_PUBLIC_URL", "ws://localhost:8091/ws")
	t.Setenv("GAMEPLAY_STREAMS_ENABLED", "1")
	s := service{db: db, secret: secret, visitSecret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(599) })}
	request := func(u, method, path string, want int) map[string]any {
		r := httptest.NewRequest(method, "/games/"+game+"/"+path, nil)
		r.Header.Set("Authorization", "Bearer "+loginJWT(secret, u, []string{"ROLE_USER"}, now, time.Hour))
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		var data map[string]any
		json.Unmarshal(w.Body.Bytes(), &data)
		return data
	}
	request(other, "GET", "chat", 403)
	request(owner, "GET", "control-plane?afterRevision=2", 204)
	request(owner, "GET", "control-plane?afterRevision=-1", 400)
	if d := request(owner, "GET", "control-plane?afterRevision=1", 200); analysisMap(d["controlPlane"])["ownerId"] != owner {
		t.Fatal(d)
	}
	if d := request(owner, "GET", "chat", 200); len(d["data"].([]any)) != 1 || strings.Contains(deckString(d), "Private") {
		t.Fatal(d)
	}
	if d := request(owner, "GET", "chat?cursor="+private, 200); len(d["data"].([]any)) != 0 {
		t.Fatal(d)
	}
	if d := request(player, "GET", "chat?cursor="+public, 200); len(d["data"].([]any)) != 1 {
		t.Fatal(d)
	}
	if d := request(player, "GET", "chat?before="+private, 200); len(d["data"].([]any)) != 1 {
		t.Fatal(d)
	}
	if d := request(owner, "POST", "websocket-ticket", 200); analysisMap(d["claims"])["role"] != "viewer" {
		t.Fatal(d)
	}
	if d := request(player, "POST", "websocket-ticket", 200); analysisMap(d["claims"])["role"] != "player" {
		t.Fatal(d)
	}
	request(other, "POST", "websocket-ticket", 403)
	exec(`UPDATE room SET status='archived' WHERE id=$1`, room)
	request(player, "GET", "chat", 403)
}
