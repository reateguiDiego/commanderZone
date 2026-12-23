package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var scryfallTagQueries = strings.Fields("ramp mana-rock mana-dork ritual cost-reducer draw card-advantage loot rummage tutor removal creature-removal artifact-removal enchantment-removal board-wipe counterspell protection graveyard-hate recursion reanimate sacrifice-outlet tax extra-turn extra-combat win-condition")

func waitSync(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func searchScryfallOracleIDs(ctx context.Context, client *http.Client, endpoint, query, userAgent string) ([]string, int, int, error) {
	values := url.Values{"q": {query}, "unique": {"cards"}, "order": {"name"}}
	page := endpoint + "?" + values.Encode()
	ids := []string{}
	seenIDs := map[string]bool{}
	seen, failed := 0, 0
	visited := map[string]bool{}
	origin, err := url.Parse(endpoint)
	if err != nil {
		return nil, 0, 0, err
	}
	for page != "" {
		u, err := url.Parse(page)
		if err != nil || u.Host != origin.Host || u.Scheme != origin.Scheme || visited[page] {
			return nil, seen, failed, errors.New("invalid Scryfall pagination URL")
		}
		visited[page] = true
		var payload struct {
			Data []struct {
				OracleID string `json:"oracle_id"`
			} `json:"data"`
			More bool   `json:"has_more"`
			Next string `json:"next_page"`
		}
		for attempt := 0; ; attempt++ {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
			if err != nil {
				return nil, seen, failed, err
			}
			req.Header.Set("Accept", "application/json")
			req.Header.Set("User-Agent", userAgent)
			resp, err := client.Do(req)
			if err != nil {
				return nil, seen, failed, err
			}
			if resp.StatusCode == 429 && attempt < 3 {
				delay, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
				resp.Body.Close()
				if err = waitSync(ctx, time.Duration(max(1, min(60, delay)))*time.Second); err != nil {
					return nil, seen, failed, err
				}
				continue
			}
			if resp.StatusCode == 404 && strings.HasPrefix(query, "otag:") && seen == 0 {
				resp.Body.Close()
				return ids, seen, failed, nil
			}
			if resp.StatusCode != 200 {
				resp.Body.Close()
				return nil, seen, failed, fmt.Errorf("Scryfall query %q: HTTP %d", query, resp.StatusCode)
			}
			err = json.NewDecoder(resp.Body).Decode(&payload)
			resp.Body.Close()
			if err != nil {
				return nil, seen, failed, err
			}
			break
		}
		for _, card := range payload.Data {
			seen++
			if len(card.OracleID) != 36 {
				failed++
			} else if !seenIDs[card.OracleID] {
				seenIDs[card.OracleID] = true
				ids = append(ids, card.OracleID)
			}
		}
		if err := waitSync(ctx, 250*time.Millisecond); err != nil {
			return nil, seen, failed, err
		}
		page = ""
		if payload.More {
			if payload.Next == "" {
				return nil, seen, failed, errors.New("missing Scryfall next page")
			}
			page = payload.Next
		}
	}
	return ids, seen, failed, nil
}

func syncScryfallAnalysis(command string, args []string) (err error) {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	if err = flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	source := "scryfall_game_changer"
	queries := []string{"is:game-changer"}
	if command == "scryfall-tags-sync" {
		source = "scryfall_tagger"
		queries = make([]string, len(scryfallTagQueries))
		for i, tag := range scryfallTagQueries {
			queries[i] = "otag:" + tag
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var locked bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,0))", source).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("sync already running")
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock(hashtextextended($1,0))", source)
	run, err := deckUUID()
	if err != nil {
		return err
	}
	metadata, _ := json.Marshal(map[string]any{"queries": queries})
	if _, err = conn.Exec(ctx, "INSERT INTO external_sync_run(id,source,started_at,status,metadata) VALUES($1,$2,now(),'running',$3::json)", run, source, string(metadata)); err != nil {
		return err
	}
	seen, inserted, updated, failed := 0, 0, 0, 0
	warnings := []string{}
	defer func() {
		status := "success"
		if err != nil {
			status = "failed"
			failed++
			warnings = append(warnings, err.Error())
		}
		_, finishErr := conn.Exec(context.Background(), "UPDATE external_sync_run SET finished_at=now(),status=$2,items_seen=$3,items_inserted=$4,items_updated=$5,items_failed=$6,error_summary=NULLIF($7,'') WHERE id=$1", run, status, seen, inserted, updated, failed, strings.Join(warnings, "\n"))
		if err == nil {
			err = finishErr
		}
		fmt.Printf("run=%s status=%s seen=%d inserted=%d updated=%d failed=%d\n", run, status, seen, inserted, updated, failed)
	}()
	client := &http.Client{Timeout: 30 * time.Second}
	agent := os.Getenv("SCRYFALL_USER_AGENT")
	if agent == "" {
		agent = "CommanderZone maintenance/1.0"
	}
	for _, query := range queries {
		ids, n, invalid, e := searchScryfallOracleIDs(ctx, client, "https://api.scryfall.com/cards/search", query, agent)
		seen += n
		failed += invalid
		if e != nil {
			return e
		}
		if len(ids) == 0 {
			warnings = append(warnings, "No usable oracle IDs: "+query)
			continue
		}
		tx, e := conn.Begin(ctx)
		if e != nil {
			return e
		}
		var add, change int
		if source == "scryfall_game_changer" {
			for _, table := range []string{"card", "card_oracle_profile"} {
				tag, e := tx.Exec(ctx, "UPDATE "+table+" SET is_game_changer=(oracle_id::text=ANY($1::text[])),updated_at=now() WHERE is_game_changer IS DISTINCT FROM (oracle_id::text=ANY($1::text[])) AND oracle_id IS NOT NULL", ids)
				if e != nil {
					tx.Rollback(ctx)
					return e
				}
				change += int(tag.RowsAffected())
			}
		} else {
			slug := strings.TrimPrefix(query, "otag:")
			if e = tx.QueryRow(ctx, "SELECT count(*) FROM external_card_tag WHERE source=$1 AND tag_slug=$2 AND oracle_id=ANY($3::text[])", source, slug, ids).Scan(&change); e != nil {
				tx.Rollback(ctx)
				return e
			}
			if _, e = tx.Exec(ctx, "UPDATE external_card_tag SET active=false,imported_at=now() WHERE source=$1 AND tag_slug=$2 AND import_query=$3 AND active", source, slug, query); e != nil {
				tx.Rollback(ctx)
				return e
			}
			if _, e = tx.Exec(ctx, "INSERT INTO external_card_tag(id,oracle_id,source,tag_type,tag_slug,import_query,confidence,active,imported_at) SELECT gen_random_uuid()::text,oracle,$1,'oracle_tag',$2,$3,1,true,now() FROM unnest($4::text[]) oracle ON CONFLICT(oracle_id,source,tag_slug) DO UPDATE SET tag_type=excluded.tag_type,import_query=excluded.import_query,confidence=excluded.confidence,active=true,imported_at=now()", source, slug, query, ids); e != nil {
				tx.Rollback(ctx)
				return e
			}
			add = len(ids) - change
		}
		if e = tx.Commit(ctx); e != nil {
			return e
		}
		inserted += add
		updated += change
	}
	return nil
}
