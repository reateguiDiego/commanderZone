package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func roomDeletePath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodDelete && len(p) == 2 && p[0] == "rooms"
}
func (s service) deleteRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) bool {
	fail := func(status int, message string) bool {
		writeJSON(w, status, map[string]string{"error": message})
		return true
	}
	internal := func() bool { return fail(500, "Internal server error.") }
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return internal()
	}
	defer tx.Rollback(context.Background())
	var owner, status string
	var game *string
	err = tx.QueryRow(ctx, `SELECT owner_id,status,game_id FROM room WHERE id=$1 FOR UPDATE`, id).Scan(&owner, &status, &game)
	if err == pgx.ErrNoRows {
		return fail(404, "Room not found.")
	}
	if err != nil {
		return internal()
	}
	if owner != user {
		return fail(403, "Only the room owner can delete the room.")
	}
	if status != "waiting" {
		return fail(409, "Started rooms cannot be deleted.")
	}
	if game != nil {
		return false
	}
	if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, id); err != nil {
		return internal()
	}
	if err = tx.Commit(ctx); err != nil {
		return internal()
	}
	if err = s.publishRoomDeleted(ctx, id); err != nil {
		return internal()
	}
	w.Header().Set("X-CZ-Backend", "go")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(204)
	return true
}
func (s service) publishRoomDeleted(ctx context.Context, id string) error {
	return s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.deleted", "roomId": id}, false)
}

// Claim one due waiting room at a time, using the same queue and row locks
// as the existing lifecycle sweeper so concurrent workers cannot delete twice.
func (s service) sweepWaitingRooms(ctx context.Context, now time.Time, limit, grace int) (int, error) {
	if grace < 1 {
		return 0, fmt.Errorf("waiting-room grace must be positive")
	}
	processed := 0
	for processed < max(1, limit) {
		found, _, err := s.sweepWaitingRoom(ctx, now, grace)
		if err != nil {
			return processed, err
		}
		if !found {
			break
		}
		processed++

	}
	return processed, nil
}
func (s service) sweepWaitingRoom(ctx context.Context, now time.Time, grace int) (bool, string, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback(context.Background())
	var id string
	err = tx.QueryRow(ctx, `SELECT r.id FROM room r WHERE r.waiting_expires_at IS NOT NULL AND r.waiting_expires_at<=$1 AND r.status='waiting' AND r.game_id IS NULL AND NOT EXISTS(SELECT 1 FROM table_assistant_room a WHERE a.room_id=r.id) ORDER BY r.waiting_expires_at,r.id LIMIT 1 FOR UPDATE SKIP LOCKED`, now.UTC()).Scan(&id)
	if err == pgx.ErrNoRows {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	var lastSeen *time.Time
	if err = tx.QueryRow(ctx, `SELECT max(u.last_seen_at) FROM room_player p JOIN app_user u ON u.id=p.user_id WHERE p.room_id=$1 AND u.last_seen_at >= $2`, id, now.UTC().Add(-5*time.Minute)).Scan(&lastSeen); err != nil {
		return false, "", err
	}
	if lastSeen != nil {
		_, err = tx.Exec(ctx, `UPDATE room SET waiting_expires_at=$2,updated_at=now() WHERE id=$1`, id, lastSeen.Add(time.Duration(grace)*time.Second))
		if err != nil {
			return false, "", err
		}
		return true, "", tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM room WHERE id=$1`, id); err != nil {
		return false, "", err
	}
	if err = queueLifecycleNotification(ctx, tx, "rooms/"+id+"/waiting", map[string]any{"type": "room.deleted", "roomId": id}, false); err != nil {
		return false, "", err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, "", err
	}
	return true, id, nil
}
func runWaitingRoomSweeper(args []string) error {
	flags := flag.NewFlagSet("room-lifecycle-sweep", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "keep processing waiting-room deadlines")
	interval := flags.Int("interval", 5, "polling interval in seconds")
	batch := flags.Int("batch-size", 100, "maximum rooms per pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	grace := 1800
	if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid waiting-room inactivity grace")
		}
		grace = n
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	events := publisher{endpoint: os.Getenv("MERCURE_URL"), secret: []byte(os.Getenv("MERCURE_JWT_SECRET")), client: &http.Client{Timeout: 3 * time.Second}}
	if events.endpoint == "" || len(events.secret) == 0 {
		return fmt.Errorf("Mercure configuration required")
	}
	s := service{db: db, events: events}
	for {
		processed, err := s.sweepWaitingRooms(ctx, time.Now().UTC(), max(1, *batch), grace)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			if !*watch {
				return err
			}
			log.Printf("waiting-room sweep: %v", err)
		}
		rematches, rematchErr := s.sweepFinishedRematches(ctx, time.Now().UTC(), max(1, *batch))
		if rematchErr != nil {
			if ctx.Err() != nil {
				return nil
			}
			if !*watch {
				return rematchErr
			}
			log.Printf("finished-rematch sweep: %v", rematchErr)
		}
		if !*watch {
			return nil
		}
		if (processed >= max(1, *batch) && err == nil) || (rematches >= max(1, *batch) && rematchErr == nil) {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(max(1, *interval)) * time.Second):
		}
	}
}
