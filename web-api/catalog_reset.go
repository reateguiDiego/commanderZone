package main

import (
	"context"
	"errors"
	"flag"
	"fmt"

	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

func catalogReset(args []string) error {
	flags := flag.NewFlagSet("catalog-reset", flag.ContinueOnError)
	stage := flags.String("stage", "prepare", "prepare or restore")
	confirm := flags.Bool("confirm", false, "Confirm catalog truncation")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || !member(*stage, "prepare|restore") {
		return errors.New("invalid reset stage")
	}
	if *stage == "prepare" && !*confirm {
		return errors.New("prepare requires --confirm")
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
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(34821056)"); err != nil {
		return err
	}
	if *stage == "prepare" {
		if _, err = tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS card_catalog_reset_deck_card_backup(id varchar(36) PRIMARY KEY,deck_id varchar(36) NOT NULL,scryfall_id varchar(36) NOT NULL,quantity int NOT NULL,section varchar(32) NOT NULL,updated_at timestamp(0) NOT NULL)"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "CREATE INDEX IF NOT EXISTS idx_card_catalog_reset_backup_scryfall ON card_catalog_reset_deck_card_backup(scryfall_id)"); err != nil {
			return err
		}
		var pending bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM card_catalog_reset_deck_card_backup)").Scan(&pending); err != nil {
			return err
		}
		if pending {
			return errors.New("unrestored catalog backup exists")
		}
		var active bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM game WHERE status='active')").Scan(&active); err != nil {
			return err
		}
		if active {
			return errors.New("active games exist")
		}
		if _, err = tx.Exec(ctx, "LOCK TABLE deck_card,card IN ACCESS EXCLUSIVE MODE"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "INSERT INTO card_catalog_reset_deck_card_backup SELECT dc.id,dc.deck_id,c.scryfall_id,dc.quantity,dc.section,dc.updated_at FROM deck_card dc JOIN card c ON c.id=dc.card_id")
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "TRUNCATE deck_card,card_search_entry,card_print_locale,card_print,card_search_option,card_search_set_option,card RESTART IDENTITY CASCADE"); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		fmt.Printf("Backed up %d deck cards and reset catalog\n", tag.RowsAffected())
		return nil
	}
	tag, err := tx.Exec(ctx, "INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) SELECT b.id,b.deck_id,c.id,b.quantity,b.section,b.updated_at FROM card_catalog_reset_deck_card_backup b JOIN card c ON c.scryfall_id=b.scryfall_id ON CONFLICT(id) DO NOTHING")
	if err != nil {
		return err
	}
	var missing int
	if err = tx.QueryRow(ctx, "SELECT count(*) FROM card_catalog_reset_deck_card_backup b WHERE NOT EXISTS(SELECT 1 FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.id=b.id AND dc.deck_id=b.deck_id AND c.scryfall_id=b.scryfall_id AND dc.quantity=b.quantity AND dc.section=b.section)").Scan(&missing); err != nil {
		return err
	}
	if missing == 0 {
		if _, err = tx.Exec(ctx, "TRUNCATE card_catalog_reset_deck_card_backup"); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Restored %d deck cards; %d outstanding\n", tag.RowsAffected(), missing)
	if missing > 0 {
		return errors.New("incomplete restoration; backup retained")
	}
	return nil
}

func maintainCatalog(args []string) error {
	flags := flag.NewFlagSet("catalog-maintain", flag.ContinueOnError)
	mode := flags.String("mode", "check", "check, refresh-existing, full-import or reset")
	apply := flags.Bool("apply", false, "Apply database writes")
	destructive := flags.Bool("allow-destructive", false, "Allow reset")
	confirm := flags.String("confirm", "", "Reset confirmation")
	kind := flags.String("bulk-type", "all_cards", "Scryfall bulk type")
	cards := flags.String("cards-file", "", "Local cards JSON")
	precons := flags.String("precons-file", "", "Local MTGJSON AllDeckFiles.tar.gz")
	rulings := flags.String("rulings-file", "", "Local rulings JSON")
	limit := flags.Int("limit", 0, "Maximum cards")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *limit < 0 || !member(*kind, "all_cards|default_cards") || !member(*mode, "check|refresh-existing|full-import|reset") {
		return errors.New("invalid options")
	}
	if *mode == "check" {
		return catalogMaintenance("catalog-check", nil)
	}
	if !*apply {
		return errors.New("write modes require --apply")
	}
	maintenanceArgs := []string{"--bulk-type=" + *kind, "--cards-file=" + *cards, "--limit=" + strconv.Itoa(*limit)}
	importArgs := []string{"--bulk-type=" + *kind, "--file=" + *cards, "--rulings-file=" + *rulings, "--limit=" + strconv.Itoa(*limit)}
	if *precons != "" {
		importArgs = append(importArgs, "--precons-file="+*precons)
	}
	switch *mode {
	case "refresh-existing":
		for _, command := range []string{"metadata-backfill", "card-print-backfill", "search-options-rebuild", "search-entry-rebuild"} {
			if err := catalogMaintenance(command, maintenanceArgs); err != nil {
				return err
			}
		}
		if *precons != "" || (*cards == "" && *limit == 0) {
			return catalogMaintenance("precons-sync", []string{"--precons-file=" + *precons})
		}
	case "reset":
		if !*destructive || *confirm != "RESET-CARD-CATALOG" {
			return errors.New("reset requires --allow-destructive --confirm=RESET-CARD-CATALOG")
		}
		if err := catalogReset([]string{"--stage=prepare", "--confirm"}); err != nil {
			return err
		}
		if err := syncCatalogCards(importArgs, false); err != nil {
			return err
		}
		if err := catalogReset([]string{"--stage=restore"}); err != nil {
			return err
		}
		if *precons != "" || (*cards == "" && *limit == 0) {
			return catalogMaintenance("precons-sync", []string{"--precons-file=" + *precons})
		}
	case "full-import":
		if err := syncCatalog(importArgs); err != nil {
			return err
		}
		for _, command := range []string{"scryfall-tags-sync", "scryfall-game-changers-sync"} {
			if err := syncScryfallAnalysis(command, nil); err != nil {
				return err
			}
		}
		if err := syncSpellbook(); err != nil {
			return err
		}
		return rebuildLocalAnalysis(nil)
	}
	return nil
}
