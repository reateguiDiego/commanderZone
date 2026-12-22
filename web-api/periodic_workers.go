package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The game row is the lifecycle deadline queue. The runtime remains the
// authority on gameplay; this worker only handles expired presence periods.
func (s service) sweepDisconnectedGames(ctx context.Context, now time.Time, limit, grace int) (int, error) {
	for i := 0; i < limit; i++ {
		found, err := s.sweepDisconnectedGame(ctx, now, grace)
		if err != nil || !found {
			return i, err
		}
	}
	return limit, nil
}

func (s service) sweepDisconnectedGame(ctx context.Context, now time.Time, grace int) (bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var game, room string
	var since, requested *time.Time
	var retain bool
	err = tx.QueryRow(ctx, `SELECT id,room_id,all_disconnected_since,all_disconnected_hibernate_requested_at,requires_moderation_review FROM game WHERE status<>'finished' AND next_lifecycle_at<=$1 ORDER BY next_lifecycle_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`, now).Scan(&game, &room, &since, &requested, &retain)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM room WHERE id=$1 FOR UPDATE`, room); err != nil {
		return false, err
	}
	if since == nil {
		_, err = tx.Exec(ctx, `UPDATE game SET all_disconnected_hibernate_requested_at=NULL,next_lifecycle_at=NULL,updated_at=$2 WHERE id=$1`, game, now)
		if err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	expires := since.Add(time.Duration(grace) * time.Second)
	if requested == nil && expires.After(now) {
		if _, err = tx.Exec(ctx, `UPDATE game SET all_disconnected_hibernate_requested_at=$2,next_lifecycle_at=$3,updated_at=$2 WHERE id=$1`, game, now, expires); err != nil {
			return false, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO game_runtime_stop_queue(game_id,action,queued_at,available_at) VALUES($1,'hibernate',now(),now()) ON CONFLICT(game_id) DO NOTHING`, game); err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	if retain {
		if _, err = tx.Exec(ctx, `UPDATE game SET status='finished',winner_player_id=NULL,finished_at=$2,finish_reason='all_disconnected_expired',rematch_state=jsonb_build_object('votes',coalesce(rematch_state::jsonb->'votes','[]'::jsonb),'deadlineAt',$3::text)::json,updated_at=$2 WHERE id=$1`, game, now, atom(now.Add(time.Minute))); err != nil {
			return false, err
		}
	}
	if err = claimGameClosure(ctx, tx, game); err != nil {
		return false, err
	}
	for _, sql := range []string{`DELETE FROM game_snapshot_compact WHERE game_id=$1`, `DELETE FROM game_runtime_lifecycle_outbox WHERE game_id=$1`} {
		if _, err = tx.Exec(ctx, sql, game); err != nil {
			return false, err
		}
	}
	if err = disposeActiveGame(ctx, tx, room, game, retain); err != nil {
		return false, err
	}
	if err = queueLifecycleDeletion(ctx, tx, game, room, now); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

type runtimeStopCall func(context.Context, string, string) error

func executeRuntimeStop(ctx context.Context, game, action string) error {
	status, _, err := runtimeRequest(ctx, "/lifecycle/stop", map[string]any{"gameId": game, "action": action})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("runtime lifecycle returned HTTP %d", status)
	}
	return nil
}

// Keep the claim locked during the idempotent runtime call. A concurrent
// terminal stop can upgrade a hibernate job only after this transaction.
func (s service) drainRuntimeStops(ctx context.Context, limit int, call runtimeStopCall) (evidenceResult, error) {
	result := evidenceResult{}
	for i := 0; i < limit; i++ {
		found, retry, err := s.runtimeStopJob(ctx, call)
		if err != nil {
			return result, err
		}
		if !found {
			break
		}
		if retry {
			result.retried++
		} else {
			result.processed++
		}
	}
	return result, nil
}
func (s service) runtimeStopJob(ctx context.Context, call runtimeStopCall) (bool, bool, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, false, err
	}
	defer tx.Rollback(context.Background())
	var game, action string
	err = tx.QueryRow(ctx, `SELECT game_id,action FROM game_runtime_stop_queue WHERE available_at<=clock_timestamp() ORDER BY available_at,queued_at,game_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&game, &action)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if err = call(ctx, game, action); err != nil {
		if _, err = tx.Exec(ctx, `UPDATE game_runtime_stop_queue SET attempts=attempts+1,available_at=clock_timestamp()+make_interval(secs=>least(60,power(2,least(attempts+1,6)))::int) WHERE game_id=$1`, game); err != nil {
			return false, false, err
		}
		return true, true, tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM game_runtime_stop_queue WHERE game_id=$1`, game); err != nil {
		return false, false, err
	}
	return true, false, tx.Commit(ctx)
}

func configuredPositive(name string, fallback int) (int, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive integer", name)
	}
	return n, nil
}

func runRuntimeStopWorker(args []string) error {
	flags := flag.NewFlagSet("runtime-stop-worker", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "continue processing runtime jobs")
	interval := flags.Int("interval", 1, "idle interval in seconds")
	batch := flags.Int("batch-size", 100, "maximum jobs per pass")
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
	s := service{db: db}
	for {
		result, err := s.drainRuntimeStops(ctx, max(1, *batch), executeRuntimeStop)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			if !*watch {
				return err
			}
			log.Printf("runtime stop worker: %v", err)
		}
		if result.processed+result.retried > 0 {
			log.Printf("runtime stop worker: %+v", result)
		}
		if !*watch {
			return nil
		}
		if err == nil && result.processed+result.retried >= max(1, *batch) {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(max(1, *interval)) * time.Second):
		}
	}
}

func pruneDailyVisits(ctx context.Context, db *pgxpool.Pool, now time.Time, days int, dryRun bool) (int64, string, error) {
	if days < 1 {
		return 0, "", fmt.Errorf("retention must be at least 1 day")
	}
	cutoff := now.UTC().AddDate(0, 0, -days).Format("2006-01-02")
	if dryRun {
		var count int64
		err := db.QueryRow(ctx, `SELECT count(*) FROM user_daily_visit WHERE visit_date<$1::text::date`, cutoff).Scan(&count)
		return count, cutoff, err
	}
	tag, err := db.Exec(ctx, `DELETE FROM user_daily_visit WHERE visit_date<$1::text::date`, cutoff)
	return tag.RowsAffected(), cutoff, err
}
func runDailyVisitPrune(args []string) error {
	days, err := configuredPositive("USER_DAILY_VISIT_RETENTION_DAYS", 180)
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("user-daily-visits-prune", flag.ContinueOnError)
	retention := flags.Int("retention-days", days, "UTC calendar days to retain")
	dryRun := flags.Bool("dry-run", false, "count rows without deleting")
	if err = flags.Parse(args); err != nil {
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	count, cutoff, err := pruneDailyVisits(ctx, db, time.Now(), *retention, *dryRun)
	if err == nil {
		log.Printf("user daily visits: rows=%d cutoff=%s dry-run=%t", count, cutoff, *dryRun)
	}
	return err
}

func runActiveLifecycleWorker(args []string) error {
	flags := flag.NewFlagSet("game-lifecycle-sweep", flag.ContinueOnError)
	watch := flags.Bool("watch", false, "continue processing deadlines")
	interval := flags.Int("interval", 5, "idle interval in seconds")
	batch := flags.Int("batch-size", 100, "maximum jobs per pass")
	reconcileInterval := flags.Int("reconcile-interval", 60, "seconds between runtime presence checks")
	if err := flags.Parse(args); err != nil {
		return err
	}
	hot, err := configuredPositive("GAME_ALL_DISCONNECTED_HOT_GRACE_SECONDS", 120)
	if err != nil {
		return err
	}
	grace, err := configuredPositive("GAME_ALL_DISCONNECTED_TOTAL_GRACE_SECONDS", 1800)
	if err != nil {
		return err
	}
	if *interval < 1 || *batch < 1 || *reconcileInterval < 1 {
		return fmt.Errorf("invalid worker interval or batch size")
	}
	if grace <= hot {
		return fmt.Errorf("total grace must exceed hot grace")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	s := service{db: db, events: publisher{endpoint: os.Getenv("MERCURE_URL"), secret: []byte(os.Getenv("MERCURE_JWT_SECRET")), client: &http.Client{Timeout: 3 * time.Second}}}
	afterID := ""
	var nextReconciliation time.Time
	for {
		now := time.Now().UTC()
		if !now.Before(nextReconciliation) && os.Getenv("GAME_RUNTIME_ENABLED") != "0" {
			scheduled, reconcileErr := s.reconcileOrphanedGames(ctx, now, *batch, hot, &afterID, probeRuntimePresence)
			if reconcileErr != nil {
				log.Printf("orphaned game reconciliation deferred: %v", reconcileErr)
			} else if scheduled > 0 {
				log.Printf("scheduled missing lifecycle deadlines: %d", scheduled)
			}
			nextReconciliation = now.Add(time.Duration(*reconcileInterval) * time.Second)
		}
		count, err := s.sweepDisconnectedGames(ctx, time.Now().UTC(), max(1, *batch), grace)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			if !*watch {
				return err
			}
			log.Printf("active lifecycle sweep: %v", err)
		}
		if !*watch {
			return nil
		}
		if count >= max(1, *batch) && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Duration(max(1, *interval)) * time.Second):
		}
	}
}
