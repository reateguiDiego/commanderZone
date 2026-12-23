package main

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

// Queue notifications in the same transaction as the state change. Every
// assistant writer holds the room lock, so sequence order is commit order
// within a room, including invitations that do not advance the version.
func queueAssistantEvent(ctx context.Context, tx pgx.Tx, id, kind string, assistant map[string]any, payload any) error {
	event := map[string]any{"roomId": id, "type": kind, "state": assistant["snapshot"], "version": assistant["version"], "payload": payload}
	raw, err := json.Marshal(event)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO table_assistant_realtime_outbox(room_id,event) VALUES($1,$2::jsonb)", id, string(raw))
	return err
}

// Only the first outstanding event in a room is eligible. Workers cooperate
// across rooms, and a failed delivery cannot be overtaken by a newer version.
func (s service) dispatchAssistantEvent(ctx context.Context, room string) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var sequence int64
	var roomID string
	var raw []byte
	var attempts int
	err = tx.QueryRow(ctx, `SELECT o.sequence,o.room_id,o.event,o.attempts FROM table_assistant_realtime_outbox o
 WHERE ($1='' OR o.room_id=$1) AND o.available_at<=CURRENT_TIMESTAMP
 AND NOT EXISTS(SELECT 1 FROM table_assistant_realtime_outbox earlier WHERE earlier.room_id=o.room_id AND earlier.sequence<o.sequence)
 ORDER BY o.sequence LIMIT 1 FOR UPDATE OF o SKIP LOCKED`, room).Scan(&sequence, &roomID, &raw, &attempts)
	if err == pgx.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var event map[string]any
	if err = json.Unmarshal(raw, &event); err != nil {
		return false, err
	}
	err = s.events.publish(ctx, "table-assistant/rooms/"+roomID, event, false)
	if err != nil {
		delay := min(60, 1<<min(attempts, 6))
		if _, e := tx.Exec(ctx, "UPDATE table_assistant_realtime_outbox SET attempts=attempts+1,available_at=CURRENT_TIMESTAMP+make_interval(secs=>$2) WHERE sequence=$1", sequence, delay); e != nil {
			return false, e
		}
		if e := tx.Commit(ctx); e != nil {
			return false, e
		}
		return false, err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM table_assistant_realtime_outbox WHERE sequence=$1", sequence); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (s service) flushAssistantEvents(ctx context.Context, room string, limit int) {
	for i := 0; i < limit; i++ {
		found, err := s.dispatchAssistantEvent(ctx, room)
		if err != nil {
			log.Printf("table assistant realtime delivery: %v", err)
			return
		}
		if !found {
			return
		}
	}
}

func (s service) runAssistantRealtime(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		s.flushAssistantEvents(ctx, "", 100)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
