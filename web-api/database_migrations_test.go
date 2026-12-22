package main

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestEmbeddedMigrationHistory(t *testing.T) {
	migrations, err := loadDatabaseMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) < 125 || migrations[0].Version != "20260425083000" {
		t.Fatal("missing historical migrations")
	}
}

func TestConcurrentIndexMigrationResumes(t *testing.T) {
	dsn := os.Getenv("MIGRATION_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("MIGRATION_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	conn, err := db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	var database string
	if err = conn.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil || database != "commanderzone_test_phase124_fresh" {
		t.Fatal("requires isolated migration test database")
	}
	exec := func(sql string, args ...any) {
		if _, e := conn.Exec(ctx, sql, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("CREATE TABLE cz_migration_test_fixture(id int)")
	defer conn.Exec(ctx, "DROP TABLE cz_migration_test_fixture")
	defer conn.Exec(ctx, "DELETE FROM cz_migration_step WHERE version='test-resume'")
	exec("INSERT INTO cz_migration_step(version,statement_number) VALUES('test-resume',0)")
	exec("CREATE INDEX CONCURRENTLY cz_migration_test_idx ON cz_migration_test_fixture(id)")
	if err = applyConcurrentIndex(ctx, conn, "test-resume", 0, "CREATE INDEX CONCURRENTLY cz_migration_test_idx ON cz_migration_test_fixture(id)"); err != nil {
		t.Fatal(err)
	}
	if err = applyConcurrentIndex(ctx, conn, "test-resume", 0, "CREATE INDEX CONCURRENTLY cz_migration_test_idx ON cz_migration_test_fixture(id)"); err != nil {
		t.Fatal(err)
	}
	exec("INSERT INTO cz_migration_step(version,statement_number) VALUES('test-resume',1)")
	exec("DROP INDEX CONCURRENTLY cz_migration_test_idx")
	if err = applyConcurrentIndex(ctx, conn, "test-resume", 1, "DROP INDEX CONCURRENTLY cz_migration_test_idx"); err != nil {
		t.Fatal(err)
	}
	var completed int
	if err = conn.QueryRow(ctx, "SELECT count(*) FROM cz_migration_step WHERE version='test-resume' AND completed").Scan(&completed); err != nil || completed != 2 {
		t.Fatalf("completed=%d err=%v", completed, err)
	}
}
