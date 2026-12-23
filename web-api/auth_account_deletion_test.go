package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAccountDeletionModeration(t *testing.T) {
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
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	id := func() string {
		v, e := deckUUID()
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	exec := func(sql string, args ...any) {
		if _, e := tx.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	a, b, c := id(), id(), id()
	now := time.Now().UTC()
	for _, u := range []string{a, b, c} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, u, u+"@example.test", u[len(u)-20:], now)
	}
	room, game := id(), id()
	exec(`INSERT INTO room(id,owner_id,status,created_at,updated_at,visibility,mulligan_rule,first_mulligan_free) VALUES($1,$2,'archived',$3,$3,'private','LONDON',true)`, room, a, now)
	for _, u := range []string{a, b, c} {
		exec(`INSERT INTO room_player(id,room_id,user_id,joined_at,updated_at,turn_rolls) VALUES($1,$2,$3,$4,$4,'[]')`, id(), room, u, now)
	}
	exec(`INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision,requires_moderation_review) VALUES($1,$2,'finished','{}',$3,$3,'{}','{}',1,1,1,1,true)`, game, room, now)
	exec(`UPDATE room SET game_id=$2 WHERE id=$1`, room, game)
	unresolved, resolved := id(), id()
	exec(`INSERT INTO user_report(id,reporter_id,reported_user_id,game_id,created_at,updated_at,reporter_display_name,reported_user_display_name,status,category) VALUES($1,$2,$3,$4,$5,$5,'Reporter','Target','pending_review','harassment')`, unresolved, a, b, game, now)
	exec(`INSERT INTO user_report(id,reporter_id,reported_user_id,created_at,updated_at,reporter_display_name,reported_user_display_name,status,category) VALUES($1,$2,$3,$4,$4,'History','Target','resolved','harassment')`, resolved, c, b, now)
	exec(`INSERT INTO game_moderation_evidence_queue(game_id,queued_at,available_at) VALUES($1,$2,$2)`, game, now)
	if err = cancelAccountReports(ctx, tx, c); err != nil {
		t.Fatal(err)
	}
	var left, history, queue int
	var retained bool
	err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_report WHERE id=$1),(SELECT count(*) FROM user_report WHERE id=$2),(SELECT count(*) FROM game_moderation_evidence_queue WHERE game_id=$3),(SELECT requires_moderation_review FROM game WHERE id=$3)`, unresolved, resolved, game).Scan(&left, &history, &queue, &retained)
	if err != nil || left != 0 || history != 1 || queue != 1 || !retained {
		t.Fatal(left, history, queue, retained, err)
	}
}
