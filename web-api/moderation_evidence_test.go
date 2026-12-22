package main

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestModerationEvidenceRedaction(t *testing.T) {
	id := "12345678-1234-4234-8234-123456789abc"
	other := "12345678-1234-4234-8234-123456789abd"
	metadata := map[string]any{"displayName": "Actor", "refs": map[string]any{"players": map[string]any{id: map[string]any{"displayName": "Target"}}}, "subject": map[string]any{"playerId": id}, "cardNames": []any{"Private card"}, "internalPayload": "secret"}
	text, name := evidenceLogText(" moved  "+id+" "+other, metadata)
	if text != "moved Target [referencia]" || name == nil || *name != "Actor" || strings.Contains(text, "Private card") {
		t.Fatal(text, name)
	}
}
func TestModerationEvidenceWorkerIntegration(t *testing.T) {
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
	a, b := id(), id()
	now := time.Now().UTC()
	for _, u := range []string{a, b} {
		exec(`INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, u, u+"@example.test", u[len(u)-20:], now)
	}
	exec(`UPDATE app_user SET avatar_type='upload',avatar_image_data='data:image/png;base64,aGVsbG8=' WHERE id=$1`, b)
	profile := id()
	exec(`INSERT INTO user_report(id,reporter_id,reported_user_id,reporter_display_name,reported_user_display_name,source,category,status,created_at,updated_at) VALUES($1,$2,$3,'Reporter','Target','profile','harassment','collecting_evidence',$4,$4)`, profile, a, b, now)
	exec(`INSERT INTO report_profile_evidence_queue(report_id,queued_at,available_at,attempts) VALUES($1,$2,$2,0)`, profile, now)
	s := service{}
	changed, err := s.captureProfileEvidence(ctx, tx, profile)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	row, err := readObject(ctx, tx, `SELECT reported_user_snapshot::jsonb FROM user_report WHERE id=$1`, profile)
	if err != nil {
		t.Fatal(err)
	}
	user := analysisMap(row["user"])
	if user["avatar"] == nil || user["email"] != nil || user["id"] != nil || len(user) != 3 {
		t.Fatal(user)
	}
	// Remove the profile report before creating another open report for the same pair.
	exec(`DELETE FROM user_report WHERE id=$1`, profile)
	room, game, report := id(), id(), id()
	exec(`INSERT INTO room(id,owner_id,status,created_at,updated_at,visibility,mulligan_rule,first_mulligan_free) VALUES($1,$2,'started',$3,$3,'private','LONDON',true)`, room, a, now)
	exec(`INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision,requires_moderation_review) VALUES($1,$2,'active','{}',$3,$3,'{}','{}',1,1,1,1,true)`, game, room, now)
	exec(`UPDATE room SET game_id=$2 WHERE id=$1`, room, game)
	exec(`INSERT INTO game_moderation_evidence_queue(game_id,queued_at,available_at) VALUES($1,$2,$2)`, game, now)
	changed, deferred, err := s.captureGameEvidence(ctx, tx, game)
	if err != nil || changed || !deferred {
		t.Fatal(changed, deferred, err)
	}
	exec(`UPDATE game SET status='finished' WHERE id=$1`, game)
	exec(`UPDATE room SET status='archived' WHERE id=$1`, room)
	exec(`INSERT INTO user_report(id,reporter_id,reported_user_id,reporter_display_name,reported_user_display_name,source,category,status,game_id,original_game_id,created_at,updated_at) VALUES($1,$2,$3,'Reporter','Target','game_player','intentional_game_disruption','collecting_evidence',$4,$4,$5,$5)`, report, a, b, game, now)
	exec(`INSERT INTO game_chat_message(message_id,game_id,actor_id,actor_display_name,body,reactions,created_at,updated_at) SELECT gen_random_uuid()::text,$1,$2,'Historical','Message '||n,'[]'::json,$3,$3 FROM generate_series(1,251) n`, game, b, now)
	exec(`INSERT INTO game_log_entry(id,game_id,version,type,text,metadata,created_at) VALUES($1,$2,2,'life.changed','Life changed','{"displayName":"Actor","cardNames":["secret"]}',$3)`, id(), game, now)
	changed, deferred, err = s.captureGameEvidence(ctx, tx, game)
	if err != nil || changed || deferred {
		t.Fatal(changed, deferred, err)
	}
	var snapshots, chat int
	if err = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM game WHERE id=$1),(SELECT count(*) FROM game_moderation_evidence_chat_message c JOIN game_moderation_evidence_snapshot s ON s.id=c.snapshot_id WHERE s.game_id=$1)`, game).Scan(&snapshots, &chat); err != nil || snapshots != 1 || chat != 250 {
		t.Fatal(snapshots, chat, err)
	}
	changed, deferred, err = s.captureGameEvidence(ctx, tx, game)
	if err != nil || !changed || deferred {
		t.Fatal(changed, deferred, err)
	}
	var stage, snapshot string
	var gameRef *string
	if err = tx.QueryRow(ctx, `SELECT status,game_evidence_snapshot_id,game_id FROM user_report WHERE id=$1`, report).Scan(&stage, &snapshot, &gameRef); err != nil || stage != "pending_review" || gameRef != nil {
		t.Fatal(stage, snapshot, gameRef, err)
	}
	evidence, err := reportGameEvidence(ctx, tx, snapshot)
	if err != nil || len(evidence["chat"].([]map[string]any)) != 251 || len(evidence["gameLog"].([]map[string]any)) != 1 {
		t.Fatal(err, evidence)
	}
}
