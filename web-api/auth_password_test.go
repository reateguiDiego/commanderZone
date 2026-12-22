package main

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against the local PostgreSQL database via AUTH_TEST_DATABASE_URL.
// All fixture writes are rolled back.
func TestPasswordThrottleAndSessionRevocation(t *testing.T) {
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
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	email := id + "@example.test"
	_, err = tx.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, id, email, id[:20], now)
	if err != nil {
		t.Fatal(err)
	}
	scopes := []authThrottleScope{{"password-reset-request-email", email, 3}}
	for i := 0; i < 4; i++ {
		limited, err := consumeAuthThrottle(ctx, tx, now, scopes)
		if err != nil || limited != (i == 3) {
			t.Fatalf("attempt %d: limited=%v err=%v", i, limited, err)
		}
	}
	limited, err := consumeAuthThrottle(ctx, tx, now.Add(15*time.Minute), scopes)
	if err != nil || limited {
		t.Fatal("throttle did not expire", err)
	}
	for i := 0; i < 2; i++ {
		sid, err := deckUUID()
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, `INSERT INTO refresh_session(id,user_id,token_hash,expires_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$5)`, sid, id, loginHash([]byte("test"), sid), now.Add(time.Hour), now)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err = revokePasswordSessions(ctx, tx, id, now); err != nil {
		t.Fatal(err)
	}
	var revoked int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM refresh_session WHERE user_id=$1 AND revoked_at=$2`, id, now).Scan(&revoked); err != nil || revoked != 2 {
		t.Fatalf("revoked=%d err=%v", revoked, err)
	}
}
