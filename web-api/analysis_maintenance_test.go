package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"testing"
)

func TestAnalysisRuleSeedIdempotent(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("test database required")
	}
	ctx := context.Background()
	db, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = seedAnalysisRules(ctx, tx); e != nil {
		t.Fatal(e)
	}
	var n int
	var before, after string
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM analysis_rule WHERE format='commander' AND message_key LIKE 'deck_analysis.commander.%'`).Scan(&n); e != nil || n < 27 {
		t.Fatal(n, e)
	}
	if e = tx.QueryRow(ctx, `SELECT version FROM deck_analysis_data_version WHERE key='rules'`).Scan(&before); e != nil {
		t.Fatal(e)
	}
	if e = seedAnalysisRules(ctx, tx); e != nil {
		t.Fatal(e)
	}
	if e = tx.QueryRow(ctx, `SELECT version FROM deck_analysis_data_version WHERE key='rules'`).Scan(&after); e != nil || before != after {
		t.Fatal(before, after, e)
	}
}
