package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.json
var migrationFiles embed.FS

type databaseMigration struct {
	Version       string   `json:"version"`
	Description   string   `json:"description"`
	Transactional bool     `json:"transactional"`
	Seed          string   `json:"seed"`
	Statements    []string `json:"statements"`
}

const migrationPrefix = "DoctrineMigrations\\Version"
const migrationLock int64 = 921240400

var migrationVersionPattern = regexp.MustCompile(`^[0-9]{14}$`)
var concurrentIndexPattern = regexp.MustCompile(`(?i)^\s*(CREATE|DROP)\s+INDEX\s+CONCURRENTLY\s+([a-z_][a-z0-9_]*)\b`)

func loadDatabaseMigrations() ([]databaseMigration, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, err
	}
	migrations := make([]databaseMigration, 0, len(entries))
	for _, entry := range entries {
		raw, err := migrationFiles.ReadFile("migrations/" + entry.Name())
		if err != nil {
			return nil, err
		}
		var migration databaseMigration
		if err = json.Unmarshal(raw, &migration); err != nil {
			return nil, err
		}
		if !migrationVersionPattern.MatchString(migration.Version) || entry.Name() != migration.Version+".json" {
			return nil, fmt.Errorf("invalid migration filename %s", entry.Name())
		}
		if migration.Seed != "" && (!migration.Transactional || migration.Seed != "card_rules_glossary") {
			return nil, fmt.Errorf("invalid migration seed in %s", migration.Version)
		}
		for _, statement := range migration.Statements {
			if strings.TrimSpace(statement) == "" {
				return nil, fmt.Errorf("empty SQL in %s", migration.Version)
			}
			if !migration.Transactional && !concurrentIndexPattern.MatchString(statement) {
				return nil, fmt.Errorf("unsupported nontransactional SQL in %s", migration.Version)
			}
		}
		migrations = append(migrations, migration)
	}
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].Version < migrations[j].Version })
	return migrations, nil
}

func migrationHistory(ctx context.Context, conn *pgxpool.Conn) (map[string]bool, error) {
	var exists bool
	if err := conn.QueryRow(ctx, "SELECT to_regclass('public.doctrine_migration_versions') IS NOT NULL").Scan(&exists); err != nil {
		return nil, err
	}
	history := map[string]bool{}
	if !exists {
		return history, nil
	}
	rows, err := conn.Query(ctx, "SELECT version FROM doctrine_migration_versions")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v string
		if err = rows.Scan(&v); err != nil {
			return nil, err
		}
		history[v] = true
	}
	return history, rows.Err()
}

func runDatabaseMigrations(args []string) error {
	flags := flag.NewFlagSet("database-migrate", flag.ContinueOnError)
	status := flags.Bool("status", false, "Show migration status without writes")
	check := flags.Bool("check", false, "Fail if migrations are pending")
	target := flags.String("target", "", "Apply up to this version (inclusive)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || (*target != "" && !migrationVersionPattern.MatchString(*target)) || *target != "" && (*status || *check) {
		return errors.New("invalid migration arguments")
	}
	migrations, err := loadDatabaseMigrations()
	if err != nil {
		return err
	}
	known := map[string]bool{}
	for _, m := range migrations {
		known[migrationPrefix+m.Version] = true
	}
	if *target != "" && !known[migrationPrefix+*target] {
		return errors.New("unknown target migration")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	dsn := databaseURL()
	if dsn == "" {
		return errors.New("DATABASE_URL required")
	}
	db, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	if _, err = conn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationLock); err != nil {
		return err
	}
	defer conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrationLock)
	history, err := migrationHistory(ctx, conn)
	if err != nil {
		return err
	}
	for version := range history {
		if !known[version] {
			return fmt.Errorf("unknown applied migration %s; use a compatible backend version", version)
		}
	}
	pending := 0
	for _, m := range migrations {
		if !history[migrationPrefix+m.Version] {
			pending++
		}
	}
	fmt.Printf("Applied migrations: %d; pending: %d\n", len(history), pending)
	if *status || *check {
		for _, m := range migrations {
			if !history[migrationPrefix+m.Version] {
				fmt.Printf("Pending: %s %s\n", m.Version, m.Description)
			}
		}
		if *check && pending > 0 {
			return errors.New("database migrations pending")
		}
		return nil
	}
	if len(history) == 0 {
		var existing bool
		if err = conn.QueryRow(ctx, "SELECT to_regclass('public.app_user') IS NOT NULL").Scan(&existing); err != nil {
			return err
		}
		if existing {
			return errors.New("existing schema has no migration history")
		}
	}
	if _, err = conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS doctrine_migration_versions(version varchar(191) PRIMARY KEY NOT NULL, executed_at timestamp(0), execution_time integer)"); err != nil {
		return err
	}
	if _, err = conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS cz_migration_step(version varchar(191) NOT NULL, statement_number integer NOT NULL, completed boolean NOT NULL DEFAULT false, PRIMARY KEY(version,statement_number))"); err != nil {
		return err
	}
	for _, m := range migrations {
		if *target != "" && m.Version > *target {
			break
		}
		if history[migrationPrefix+m.Version] {
			continue
		}
		fmt.Printf("Applying %s %s\n", m.Version, m.Description)
		if err = applyDatabaseMigration(ctx, conn, m); err != nil {
			return fmt.Errorf("migration %s: %w", m.Version, err)
		}
	}
	return nil
}

func recordDatabaseMigration(ctx context.Context, tx pgx.Tx, m databaseMigration, started time.Time) error {
	if _, err := tx.Exec(ctx, "INSERT INTO doctrine_migration_versions(version,executed_at,execution_time) VALUES($1,now(),$2)", migrationPrefix+m.Version, time.Since(started).Milliseconds()); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "DELETE FROM cz_migration_step WHERE version=$1", m.Version)
	return err
}

func applyDatabaseMigration(ctx context.Context, conn *pgxpool.Conn, m databaseMigration) error {
	started := time.Now()
	if !m.Transactional {
		for i, statement := range m.Statements {
			if err := applyConcurrentIndex(ctx, conn, m.Version, i, statement); err != nil {
				return fmt.Errorf("statement %d: %w", i+1, err)
			}
		}
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if m.Transactional {
		for i, statement := range m.Statements {
			if _, err = tx.Exec(ctx, statement); err != nil {
				return fmt.Errorf("statement %d: %w", i+1, err)
			}
		}
	}
	if m.Seed == "card_rules_glossary" {
		if err = rebuildRulesGlossary(ctx, tx); err != nil {
			return err
		}
	}
	if err = recordDatabaseMigration(ctx, tx, m, started); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func applyConcurrentIndex(ctx context.Context, conn *pgxpool.Conn, version string, step int, statement string) error {
	match := concurrentIndexPattern.FindStringSubmatch(statement)
	if len(match) != 3 {
		return errors.New("unsupported concurrent index statement")
	}
	operation, name := strings.ToUpper(match[1]), strings.ToLower(match[2])
	var completed bool
	err := conn.QueryRow(ctx, "SELECT completed FROM cz_migration_step WHERE version=$1 AND statement_number=$2", version, step).Scan(&completed)
	resuming := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if completed {
		return nil
	}
	var valid bool
	err = conn.QueryRow(ctx, "SELECT i.indisvalid FROM pg_index i JOIN pg_class c ON c.oid=i.indexrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='public' AND c.relname=$1", name).Scan(&valid)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !resuming {
		if (operation == "CREATE" && exists) || (operation == "DROP" && !exists) {
			return fmt.Errorf("unexpected preexisting index state for %s", name)
		}
		if _, err = conn.Exec(ctx, "INSERT INTO cz_migration_step(version,statement_number) VALUES($1,$2)", version, step); err != nil {
			return err
		}
	}
	if operation == "CREATE" && exists && !valid {
		if _, err = conn.Exec(ctx, "DROP INDEX CONCURRENTLY "+pgx.Identifier{"public", name}.Sanitize()); err != nil {
			return err
		}
		exists = false
	}
	if (operation == "CREATE" && !exists) || (operation == "DROP" && exists) {
		if _, err = conn.Exec(ctx, statement); err != nil {
			return err
		}
	}
	_, err = conn.Exec(ctx, "UPDATE cz_migration_step SET completed=true WHERE version=$1 AND statement_number=$2", version, step)
	return err
}
