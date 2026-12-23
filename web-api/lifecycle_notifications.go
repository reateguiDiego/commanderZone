package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
)

func queueLifecycleNotification(ctx context.Context, tx pgx.Tx, topic string, payload map[string]any, private bool) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO lifecycle_notification_outbox(topic,payload,private) VALUES($1,$2::jsonb,$3)`, topic, string(raw), private)
	return err
}
func queueLifecycleDeletion(ctx context.Context, tx pgx.Tx, game, room string, now time.Time) error {
	id, err := deckUUID()
	if err != nil {
		return err
	}
	event := map[string]any{"id": id, "type": "room.deleted", "payload": map[string]any{"roomId": room}, "createdBy": nil, "clientActionId": nil, "createdAt": atom(now)}
	if err = queueLifecycleNotification(ctx, tx, "games/"+game, map[string]any{"gameId": game, "version": nil, "event": event}, false); err != nil {
		return err
	}
	return queueLifecycleNotification(ctx, tx, "rooms/"+room+"/waiting", map[string]any{"type": "room.deleted", "roomId": room}, false)
}

func (s service) dispatchLifecycleNotification(ctx context.Context) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var sequence int64
	var topic string
	var private bool
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT o.sequence,o.topic,o.payload,o.private FROM lifecycle_notification_outbox o WHERE o.available_at<=clock_timestamp()
 AND NOT EXISTS(SELECT 1 FROM lifecycle_notification_outbox earlier WHERE earlier.topic=o.topic AND earlier.sequence<o.sequence)
 ORDER BY o.sequence LIMIT 1 FOR UPDATE OF o SKIP LOCKED`).Scan(&sequence, &topic, &raw, &private)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var payload map[string]any
	if err = json.Unmarshal(raw, &payload); err != nil {
		return false, err
	}
	if err = s.events.publish(ctx, topic, payload, private); err != nil {
		if _, err = tx.Exec(ctx, `UPDATE lifecycle_notification_outbox SET attempts=attempts+1,available_at=clock_timestamp()+make_interval(secs=>least(60,power(2,least(attempts+1,6)))::int) WHERE sequence=$1`, sequence); err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM lifecycle_notification_outbox WHERE sequence=$1`, sequence); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (s service) runLifecycleNotifications(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		for i := 0; i < 100; i++ {
			found, err := s.dispatchLifecycleNotification(ctx)
			if err != nil {
				log.Printf("lifecycle notification: %v", err)
				break
			}
			if !found {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
