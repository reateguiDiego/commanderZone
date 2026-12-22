package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const evidenceBatchSize = 250

type evidenceResult struct{ processed, retried, deferred int }

func profileEvidenceSnapshot(ctx context.Context, q queryer, id string, now time.Time) (map[string]any, error) {
	var name, kind string
	var avatar *string
	err := q.QueryRow(ctx, `SELECT display_name,avatar_type,avatar_image_data FROM app_user WHERE id=$1`, id).Scan(&name, &kind, &avatar)
	if err != nil {
		return nil, err
	}
	profile := map[string]any{"displayName": name, "publicHandle": username(name)}
	if kind == "upload" && avatar != nil && *avatar != "" {
		profile["avatar"] = map[string]string{"type": "upload", "imageData": *avatar}
	}
	snapshot := map[string]any{"capturedAt": atom(now), "user": profile}
	for _, item := range []struct{ key, table string }{{"folders", "deck_folder"}, {"decks", "deck"}, {"ownedRooms", "room"}} {
		rows, err := readObjects(ctx, q, "SELECT jsonb_build_object('name',name) FROM "+item.table+" WHERE owner_id=$1 ORDER BY created_at,id", id)
		if err != nil {
			return nil, err
		}
		snapshot[item.key] = rows
	}
	return snapshot, nil
}
func (s service) captureProfileEvidence(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	var source, status string
	var target *string
	err := tx.QueryRow(ctx, `SELECT source,status,reported_user_id FROM user_report WHERE id=$1 FOR UPDATE`, id).Scan(&source, &status, &target)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (source != "profile" || status != "collecting_evidence" || target == nil) {
		_, err = tx.Exec(ctx, `DELETE FROM report_profile_evidence_queue WHERE report_id=$1`, id)
		return false, err
	}
	if err != nil {
		return false, err
	}
	now := time.Now().UTC()
	snapshot, err := profileEvidenceSnapshot(ctx, tx, *target, now)
	if err != nil {
		return false, err
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `UPDATE user_report SET reported_user_snapshot=$2::json,status='pending_review',updated_at=$3 WHERE id=$1`, id, string(encoded), now)
	if err != nil {
		return false, err
	}
	_, err = tx.Exec(ctx, `DELETE FROM report_profile_evidence_queue WHERE report_id=$1`, id)
	return true, err
}

var evidenceUUID = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\b`)

func evidenceString(value any) string { s, _ := value.(string); return strings.TrimSpace(s) }
func evidenceLimit(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
func evidenceLogText(text string, metadata map[string]any) (string, *string) {
	action := strings.Join(strings.Fields(text), " ")
	players := analysisMap(analysisPath(metadata, "refs", "players"))
	for id, p := range players {
		if name := evidenceString(analysisPath(analysisMap(p), "displayName")); id != "" && name != "" {
			action = strings.ReplaceAll(action, id, name)
		}
	}
	subject := evidenceString(analysisPath(metadata, "subject", "playerId"))
	if subject != "" {
		name := evidenceLimit(evidenceString(analysisPath(players, subject, "displayName")), 120)
		if name != "" && !strings.Contains(strings.ToLower(action), strings.ToLower(name)) {
			action += " · " + name
		}
	}
	action = evidenceLimit(evidenceUUID.ReplaceAllString(action, "[referencia]"), 1000)
	name := evidenceLimit(evidenceString(metadata["displayName"]), 120)
	if name == "" {
		return action, nil
	}
	return action, &name
}

const uncapturedChat = ` FROM game_chat_message c WHERE c.game_id=$1 AND NOT EXISTS(SELECT 1 FROM game_moderation_evidence_chat_message e WHERE e.snapshot_id=$2 AND e.source_message_id=c.message_id)`
const uncapturedLog = ` FROM game_log_entry l WHERE l.game_id=$1 AND NOT EXISTS(SELECT 1 FROM game_moderation_evidence_log_entry e WHERE e.snapshot_id=$2 AND e.source_log_entry_id=l.id)`

func captureEvidenceBatch(ctx context.Context, tx pgx.Tx, game, snapshot string, needsLog bool) (bool, error) {
	result, err := tx.Exec(ctx, `INSERT INTO game_moderation_evidence_chat_message(id,snapshot_id,source_message_id,actor_display_name,body,created_at)
 SELECT gen_random_uuid()::text,$2::varchar,c.message_id,c.actor_display_name,c.body,c.created_at`+uncapturedChat+` ORDER BY c.created_at,c.message_id LIMIT 250 ON CONFLICT(snapshot_id,source_message_id) DO NOTHING`, game, snapshot)
	if err != nil {
		return false, err
	}
	var remaining bool
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1"+uncapturedChat+")", game, snapshot).Scan(&remaining); err != nil || remaining {
		return false, err
	}
	if !needsLog {
		return true, nil
	}
	limit := evidenceBatchSize - int(result.RowsAffected())
	if limit > 0 {
		rows, err := readObjects(ctx, tx, `SELECT to_jsonb(l)`+uncapturedLog+` ORDER BY l.version,l.created_at,l.id LIMIT $3`, game, snapshot, limit)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			id, err := deckUUID()
			if err != nil {
				return false, err
			}
			text, name := evidenceLogText(deckString(row["text"]), analysisMap(row["metadata"]))
			_, err = tx.Exec(ctx, `INSERT INTO game_moderation_evidence_log_entry(id,snapshot_id,source_log_entry_id,version,actor_display_name,text,created_at) VALUES($1,$2,$3,$4,$5,$6,$7::text::timestamp) ON CONFLICT(snapshot_id,source_log_entry_id) DO NOTHING`, id, snapshot, row["id"], bracketInt(row["version"]), name, text, row["created_at"])
			if err != nil {
				return false, err
			}
		}
	}
	if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1"+uncapturedLog+")", game, snapshot).Scan(&remaining); err != nil {
		return false, err
	}
	return !remaining, nil
}
func (s service) captureGameEvidence(ctx context.Context, tx pgx.Tx, game string) (bool, bool, error) {
	var room, status, roomStatus string
	err := tx.QueryRow(ctx, `SELECT room_id,status FROM game WHERE id=$1 FOR UPDATE`, game).Scan(&room, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_queue WHERE game_id=$1`, game)
		return false, false, err
	}
	if err != nil {
		return false, false, err
	}
	if err = tx.QueryRow(ctx, `SELECT status FROM room WHERE id=$1 FOR UPDATE`, room).Scan(&roomStatus); err != nil {
		return false, false, err
	}
	if status != "finished" || roomStatus != "archived" {
		_, err = tx.Exec(ctx, `UPDATE game_moderation_evidence_queue SET available_at=clock_timestamp()+interval '30 seconds' WHERE game_id=$1`, game)
		return false, true, err
	}
	var count int
	var needsLog bool
	err = tx.QueryRow(ctx, `SELECT count(*),coalesce(bool_or(source='game_player' AND category IN ('intentional_game_disruption','serious_gameplay_deception')),false) FROM user_report WHERE game_id=$1 AND status='collecting_evidence' AND source IN ('game_player','chat_message')`, game).Scan(&count, &needsLog)
	if err != nil {
		return false, false, err
	}
	changed := false
	if count > 0 {
		id, err := deckUUID()
		if err != nil {
			return false, false, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO game_moderation_evidence_snapshot(id,game_id,status,created_at) VALUES($1,$2,'capturing',now()) ON CONFLICT(game_id) DO NOTHING`, id, game)
		if err != nil {
			return false, false, err
		}
		var snapshot, stage string
		if err = tx.QueryRow(ctx, `SELECT id,status FROM game_moderation_evidence_snapshot WHERE game_id=$1 FOR UPDATE`, game).Scan(&snapshot, &stage); err != nil {
			return false, false, err
		}
		if stage != "complete" {
			complete, err := captureEvidenceBatch(ctx, tx, game, snapshot, needsLog)
			if err != nil {
				return false, false, err
			}
			if !complete {
				_, err = tx.Exec(ctx, `UPDATE game_moderation_evidence_queue SET queued_at=clock_timestamp(),available_at=date_trunc('second',clock_timestamp()) WHERE game_id=$1`, game)
				return false, false, err
			}
			if _, err = tx.Exec(ctx, `UPDATE game_moderation_evidence_snapshot SET status='complete',captured_at=now() WHERE id=$1`, snapshot); err != nil {
				return false, false, err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE user_report SET game_evidence_snapshot_id=$2,status='pending_review',updated_at=now() WHERE game_id=$1 AND status='collecting_evidence' AND source IN ('game_player','chat_message')`, game, snapshot)
		if err != nil {
			return false, false, err
		}
		changed = tag.RowsAffected() > 0
	} else {
		// Discard a partial, unreferenced snapshot after all reports are cancelled.
		if _, err = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_snapshot s WHERE game_id=$1 AND NOT EXISTS(SELECT 1 FROM user_report WHERE game_evidence_snapshot_id=s.id)`, game); err != nil {
			return false, false, err
		}
	}
	for _, sql := range []string{`DELETE FROM game_moderation_evidence_queue WHERE game_id=$1`, `DELETE FROM game_snapshot_compact WHERE game_id=$1`, `DELETE FROM game_runtime_lifecycle_outbox WHERE game_id=$1`} {
		if _, err = tx.Exec(ctx, sql, game); err != nil {
			return false, false, err
		}
	}
	if err = disposeActiveGame(ctx, tx, room, game, false); err != nil {
		return false, false, err
	}
	return changed, false, nil
}

func (s service) drainEvidence(ctx context.Context, game bool, limit int) (evidenceResult, error) {
	result := evidenceResult{}
	table, key, order := "report_profile_evidence_queue", "report_id", "queued_at"
	if game {
		table, key, order = "game_moderation_evidence_queue", "game_id", "available_at,queued_at"
	}
	for i := 0; i < min(250, max(1, limit)); i++ {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return result, err
		}
		var id string
		err = tx.QueryRow(ctx, "SELECT "+key+" FROM "+table+" WHERE available_at<=clock_timestamp() ORDER BY "+order+" LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			tx.Rollback(ctx)
			break
		}
		if err != nil {
			tx.Rollback(ctx)
			return result, err
		}
		var changed, deferred bool
		if game {
			changed, deferred, err = s.captureGameEvidence(ctx, tx, id)
		} else {
			changed, err = s.captureProfileEvidence(ctx, tx, id)
		}
		if err == nil {
			err = tx.Commit(ctx)
		} else {
			tx.Rollback(context.Background())
		}
		if err != nil {
			log.Printf("moderation evidence capture failed: %T", err)
			if _, retryErr := s.db.Exec(ctx, "UPDATE "+table+" SET attempts=attempts+1,available_at=clock_timestamp()+make_interval(secs=>least(60,power(2,least(attempts+1,6)))::int) WHERE "+key+"=$1", id); retryErr != nil {
				return result, retryErr
			}
			result.retried++
			continue
		}
		if deferred {
			result.deferred++
		} else {
			result.processed++
		}
		if changed {
			s.invalidateModerationSummary(ctx)
		}
	}
	return result, nil
}
func runModerationEvidenceWorker(args []string) error {
	flags := flag.NewFlagSet("moderation-evidence-worker", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "continue processing evidence")
	interval := flags.Int("interval", 1, "idle interval in seconds")
	batch := flags.Int("batch-size", 250, "maximum jobs per queue and pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	s := service{db: db, events: publisher{endpoint: os.Getenv("MERCURE_URL"), secret: []byte(os.Getenv("MERCURE_JWT_SECRET")), client: &http.Client{Timeout: 3 * time.Second}}}
	limit := min(250, max(1, *batch))
	for {
		profile, err := s.drainEvidence(ctx, false, limit)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if !*watch {
				return err
			}
			log.Printf("profile evidence worker: %v", err)
		}
		game, err := s.drainEvidence(ctx, true, limit)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if !*watch {
				return err
			}
			log.Printf("game evidence worker: %v", err)
		}
		if profile.processed+game.processed+profile.retried+game.retried+game.deferred > 0 {
			log.Printf("moderation evidence profile=%+v game=%+v", profile, game)
		}
		if !*watch {
			return nil
		}
		if profile.processed+game.processed >= limit*2 {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(max(1, *interval)) * time.Second):
		}
	}
}
