package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Drain bounded batches of both durable notification queues independently of HTTP traffic.
func (s service) drainNotifications(ctx context.Context, batch int) (int, error) {
	processed := 0
	var failures []error
	for _, dispatch := range []func(context.Context) (bool, error){s.dispatchLifecycleNotification, func(ctx context.Context) (bool, error) { return s.dispatchAssistantEvent(ctx, "") }} {
		for i := 0; i < batch; i++ {
			found, err := dispatch(ctx)
			if err != nil {
				failures = append(failures, err)
				break
			}
			if !found {
				break
			}
			processed++
		}
	}
	return processed, errors.Join(failures...)
}

func runNotificationWorker(args []string) error {
	flags := flag.NewFlagSet("notification-worker", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "keep delivering notifications")
	interval := flags.Int("interval", 1, "idle interval in seconds")
	batch := flags.Int("batch-size", 100, "maximum notifications per queue and pass")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *interval < 1 || *batch < 1 || *batch > 1000 {
		return fmt.Errorf("invalid worker interval or batch size")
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
		count, err := s.drainNotifications(ctx, *batch)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			if !*watch {
				return err
			}
			log.Printf("notification worker: %v", err)
		}
		if !*watch {
			return nil
		}
		if count >= 2*(*batch) && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(*interval) * time.Second):
		}
	}
}

// A read-only queue report intentionally exposes counts and ages, not request payloads.
func maintenanceStatus(ctx context.Context, db *pgxpool.Pool) (map[string]any, error) {
	queues := map[string]any{}
	for _, table := range []string{"game_runtime_stop_queue", "game_runtime_lifecycle_outbox", "game_moderation_evidence_queue", "report_profile_evidence_queue", "lifecycle_notification_outbox", "table_assistant_realtime_outbox"} {
		var total, due, retrying int64
		var overdue float64
		if err := db.QueryRow(ctx, "SELECT count(*),count(*) FILTER(WHERE available_at<=clock_timestamp()),count(*) FILTER(WHERE attempts>0),coalesce(max(greatest(0,extract(epoch from clock_timestamp()-available_at))),0)::float8 FROM "+table).Scan(&total, &due, &retrying, &overdue); err != nil {
			return nil, fmt.Errorf("%s: %w", table, err)
		}
		queues[table] = map[string]any{"pending": total, "due": due, "retrying": retrying, "oldestDueSeconds": overdue}
	}
	return map[string]any{"generatedAt": atom(time.Now()), "queues": queues}, nil
}
func runMaintenanceStatus(args []string) error {
	flags := flag.NewFlagSet("maintenance-status", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	status, err := maintenanceStatus(ctx, db)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(status)
}
