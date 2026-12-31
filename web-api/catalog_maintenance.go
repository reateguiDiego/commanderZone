package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"
)

func catalogMaintenance(command string, args []string) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	file := flags.String("cards-file", "", "Local cards file")
	precons := flags.String("precons-file", "", "Local MTGJSON AllDeckFiles.tar.gz")
	rulingsFile := flags.String("rulings-file", "", "Local rulings file")
	kind := flags.String("bulk-type", "all_cards", "Bulk type")
	limit := flags.Int("limit", 0, "Max scanned cards")
	onlyMissing := flags.Bool("only-missing", false, "Only missing metadata")
	cursor := flags.String("from-scryfall-id", "", "Exclusive cursor for print backfill")
	batchSize := flags.Int("batch-size", 2000, "Batch size")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *limit < 0 || !member(*kind, "all_cards|default_cards") {
		return errors.New("invalid options")
	}
	ctx := context.Background()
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
	if command == "catalog-check" {
		for _, table := range []string{"card", "card_print", "card_print_locale", "card_search_option", "card_search_set_option", "card_search_entry", "card_rules_glossary", "commander_precon", "deck", "deck_card"} {
			var n int64
			if err = conn.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); err != nil {
				return err
			}
			fmt.Printf("%s: %d\n", table, n)
		}
		return nil
	}
	var locked bool
	if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(34821056)`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("catalog import already running")
	}
	defer conn.Exec(ctx, `SELECT pg_advisory_unlock(34821056)`)
	if command == "card-print-backfill" {
		processed := 0
		for {
			size := max(100, min(10000, *batchSize))
			if *limit > 0 {
				size = min(size, *limit-processed)
				if size <= 0 {
					break
				}
			}
			rows, err := conn.Query(ctx, `SELECT scryfall_id,lower(coalesce(image_status,'')) IN ('missing','placeholder') FROM card WHERE scryfall_id>$1 ORDER BY scryfall_id LIMIT $2`, *cursor, size)
			if err != nil {
				return err
			}
			ids := []string{}
			for rows.Next() {
				var id string
				var unavailable bool
				if err = rows.Scan(&id, &unavailable); err != nil {
					rows.Close()
					return err
				}
				*cursor = id
				processed++
				if !unavailable {
					ids = append(ids, id)
				}
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			if len(ids) == 0 && processed == 0 {
				break
			}
			if len(ids) > 0 {
				tx, err := conn.Begin(ctx)
				if err != nil {
					return err
				}
				for _, id := range ids {
					if err = upsertPrintViews(ctx, tx, id, nil, nil, true); err != nil {
						tx.Rollback(ctx)
						return err
					}
				}
				if err = tx.Commit(ctx); err != nil {
					return err
				}
			}
			fmt.Printf("Processed %d rows, cursor %s\n", processed, *cursor)
			if len(ids) < size {
				var more bool
				if err = conn.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card WHERE scryfall_id>$1)`, *cursor).Scan(&more); err != nil {
					return err
				}
				if !more {
					break
				}
			}
		}
		return rebuildCatalog(ctx, conn, "all")
	}
	if command == "language-coverage-check" {
		coverage, err := (service{db: db, catalog: &catalogCache{}}).languageCoverage(ctx)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(coverage)
	}
	switch command {
	case "precons-sync":
		return syncPrecons(ctx, conn, *precons)
	case "catalog-rebuild":
		if err := rebuildCatalog(ctx, conn, "all"); err != nil {
			return err
		}
		return syncPrecons(ctx, conn, *precons)
	case "search-options-rebuild":
		return rebuildCatalog(ctx, conn, "options")
	case "search-entry-rebuild":
		return rebuildCatalog(ctx, conn, "entries")
	}
	rulings := map[string]bool{}
	if command == "rulings-backfill" {
		if err = streamBulk(ctx, "rulings", *rulingsFile, func(row map[string]any) (bool, error) {
			if id, ok := row["oracle_id"].(string); ok {
				rulings[id] = true
			}
			return false, nil
		}); err != nil {
			return err
		}
	}
	batch := map[string]map[string]any{}
	scanned := 0
	var updated int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		items := []map[string]any{}
		for _, row := range batch {
			items = append(items, row)
		}
		raw, err := json.Marshal(items)
		if err != nil {
			return err
		}
		sql := ""
		switch command {
		case "printed-text-backfill":
			sql = `UPDATE card_print_locale l SET printed_text=x.printed_text,updated_at=now()
				FROM jsonb_to_recordset($1::jsonb) x(id varchar,lang varchar,printed_text text)
				WHERE l.print_scryfall_id=x.id AND l.lang=x.lang AND l.printed_text IS DISTINCT FROM x.printed_text`
			if *onlyMissing {
				sql += " AND l.printed_text IS NULL"
			}
		case "prices-update":
			sql = `UPDATE card c SET prices=x.prices FROM jsonb_to_recordset($1::jsonb) x(id varchar,prices json) WHERE c.scryfall_id=x.id AND c.prices::jsonb IS DISTINCT FROM x.prices::jsonb`
		case "metadata-backfill":
			sql = `UPDATE card c SET rarity=coalesce(x.rarity,c.rarity),set_name=coalesce(x.set_name,c.set_name),updated_at=now() FROM jsonb_to_recordset($1::jsonb) x(id varchar,rarity varchar,set_name varchar) WHERE c.scryfall_id=x.id`
			if *onlyMissing {
				sql += ` AND (c.rarity IS NULL OR c.rarity='' OR c.set_name IS NULL OR c.set_name='')`
			}
		case "rulings-backfill":
			sql = `UPDATE card c SET has_rulings=x.has_rulings FROM jsonb_to_recordset($1::jsonb) x(id varchar,has_rulings boolean) WHERE c.scryfall_id=x.id`
			if *onlyMissing {
				sql += ` AND NOT c.has_rulings`
			}
		default:
			return errors.New("unknown maintenance command")
		}
		tag, err := conn.Exec(ctx, sql, raw)
		if err != nil {
			return err
		}
		updated += tag.RowsAffected()
		batch = map[string]map[string]any{}
		return nil
	}
	err = streamBulk(ctx, *kind, *file, func(row map[string]any) (bool, error) {
		scanned++
		id, _ := row["id"].(string)
		if id != "" {
			switch command {
			case "printed-text-backfill":
				if printed := trimmedScalar(row["printed_text"]); printed != nil {
					batch[id] = map[string]any{"id": id, "lang": row["lang"], "printed_text": printed}
				}
			case "prices-update":
				if row["prices"] != nil {
					batch[id] = map[string]any{"id": id, "prices": row["prices"]}
				}
			case "metadata-backfill":
				batch[id] = map[string]any{"id": id, "rarity": trimmedScalar(row["rarity"]), "set_name": trimmedScalar(row["set_name"])}
			case "rulings-backfill":
				oracle, _ := row["oracle_id"].(string)
				has := rulings[oracle]
				if v, ok := row["has_rulings"].(bool); ok {
					has = v
				}
				batch[id] = map[string]any{"id": id, "has_rulings": has}
			}
		}
		if len(batch) >= max(100, min(10000, *batchSize)) {
			if err := flush(); err != nil {
				return false, err
			}
		}
		return *limit > 0 && scanned >= *limit, nil
	})
	if err != nil {
		return err
	}
	if err = flush(); err != nil {
		return err
	}
	fmt.Printf("Scanned %d, updated %d\n", scanned, updated)
	return nil
}
