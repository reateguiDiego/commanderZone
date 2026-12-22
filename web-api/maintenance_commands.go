package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

func rebuildLocalAnalysis(args []string) error {
	flags := flag.NewFlagSet("analysis-data-rebuild-local", flag.ContinueOnError)
	steps := []struct{ option, command string }{
		{"oracle-profile", "oracle-profile-rebuild"},
		{"card-board-wipe-profile", "board-wipe-profile-rebuild"},
		{"semantic", "semantic-data-rebuild"},
		{"card-analysis-profile", "card-analysis-profile-rebuild"},
		{"card-mana-profile", "mana-profile-rebuild"},
		{"rules", "analysis-rules-seed"},
		{"combo-analysis-profile", "combo-analysis-profile-rebuild"},
	}
	skipped := make([]*bool, len(steps))
	for i, step := range steps {
		skipped[i] = flags.Bool("skip-"+step.option, false, "Skip "+step.option)
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	for i, step := range steps {
		if *skipped[i] {
			continue
		}
		if step.command == "combo-analysis-profile-rebuild" {
			ctx := context.Background()
			db, err := pgxpool.New(ctx, databaseURL())
			if err != nil {
				return err
			}
			var exists bool
			err = db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM spellbook_combo_variant)").Scan(&exists)
			db.Close()
			if err != nil {
				return err
			}
			if !exists {
				fmt.Println("Spellbook not populated; skipping combo rebuild")
				continue
			}
		}
		fmt.Println("Running " + step.command)
		if err := runAnalysisMaintenance(step.command, nil); err != nil {
			return fmt.Errorf("%s: %w", step.command, err)
		}
	}
	return nil
}

func grantE2ERole(args []string) error {
	if !member(os.Getenv("APP_ENV"), "dev|test") {
		return errors.New("command available only in dev or test")
	}
	flags := flag.NewFlagSet("e2e-grant-role", flag.ContinueOnError)
	email := flags.String("email", "", "Registered user email")
	role := flags.String("role", "", "Role code")
	if err := flags.Parse(args); err != nil {
		return err
	}
	normalized := strings.ToLower(strings.TrimSpace(*email))
	if flags.NArg() != 0 || !validRegistrationEmail(normalized) || !member(*role, "ROLE_USER|ROLE_SUPPORT|ROLE_ADMIN|ROLE_OWNER") {
		return errors.New("valid email and supported role required")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('admin-role-owner',0))"); err != nil {
		return err
	}
	var id string
	if err = tx.QueryRow(ctx, "SELECT id FROM app_user WHERE email=$1 FOR UPDATE", normalized).Scan(&id); err != nil {
		return err
	}
	if *role == "ROLE_OWNER" {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app_user_role WHERE role_code='ROLE_OWNER' AND user_id<>$1)", id).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return errors.New("an owner already exists")
		}
	}
	if _, err = tx.Exec(ctx, "INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2) ON CONFLICT DO NOTHING", id, *role); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func debugVisitIP(args []string) error {
	flags := flag.NewFlagSet("user-daily-visits-debug-client-ip", flag.ContinueOnError)
	remote := flags.String("remote-addr", "127.0.0.1", "Remote address")
	headers := map[string]*string{}
	for _, header := range []string{"x-forwarded-for", "x-real-ip", "x-forwarded-proto", "x-forwarded-host", "forwarded", "cf-connecting-ip"} {
		headers[header] = flags.String(header, "", "Header value")
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected arguments")
	}
	r := httptest.NewRequest("GET", "/debug/client-ip", nil)
	r.RemoteAddr = net.JoinHostPort(*remote, "12345")
	for header, value := range headers {
		r.Header.Set(header, *value)
	}
	ip, prefix, source := visitIP(r)
	code, name, continent, source := locateVisit(ip, source)
	fmt.Printf("REMOTE_ADDR: %s\nResolved IP: %s\nPrefix: %v\nGeo source: %s\nCountry: %v %v\nContinent: %v\n", *remote, ip, prefix, source, code, name, continent)
	return nil
}
