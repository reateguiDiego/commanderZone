package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func explainCommunityPreviews(args []string) error {
	flags := flag.NewFlagSet("community-explain-previews", flag.ContinueOnError)
	analyze := flags.Bool("analyze", false, "Execute read queries with ANALYZE and BUFFERS")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "SET LOCAL statement_timeout='10s'; SET LOCAL lock_timeout='1s'"); err != nil {
		return err
	}
	table, err := readObject(ctx, tx, "SELECT to_jsonb(s) FROM (SELECT s.n_live_tup,s.n_dead_tup,s.last_analyze,s.last_autoanalyze,s.last_vacuum,s.last_autovacuum,c.relpages,c.reltuples,c.relallvisible FROM pg_stat_user_tables s JOIN pg_class c ON c.oid=s.relid WHERE s.relid='card'::regclass) s")
	if err != nil {
		return err
	}
	indexes, err := readObjects(ctx, tx, "SELECT to_jsonb(i) FROM (SELECT indexrelid::regclass::text AS name,indisvalid,pg_relation_size(indexrelid) AS bytes,pg_get_indexdef(indexrelid) AS definition FROM pg_index WHERE indrelid='card'::regclass) i")
	if err != nil {
		return err
	}
	options := "FORMAT JSON"
	if *analyze {
		options = "ANALYZE, BUFFERS, FORMAT JSON"
	}
	plans := map[string]json.RawMessage{}
	for _, commanders := range []bool{false, true} {
		name := "cards"
		if commanders {
			name = "commanders"
		}
		var raw []byte
		if err = tx.QueryRow(ctx, "EXPLAIN ("+options+") "+communityRandomPreviewSQL(communityCardPredicate(commanders), 1), 3).Scan(&raw); err != nil {
			return err
		}
		plans[name] = json.RawMessage(raw)
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"capturedAt": time.Now().UTC(), "analyze": *analyze, "table": table, "indexes": indexes, "plans": plans})
}
