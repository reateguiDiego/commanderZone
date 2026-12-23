package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Creates private, verified load-test fixtures without email or public HTTP registration.
func seedLoadTest(args []string) error {
	flags := flag.NewFlagSet("seed-load-test", flag.ContinueOnError)
	count := flags.Int("users", 100, "Number of test accounts (1-500)")
	confirm := flags.Bool("confirm-production", false, "Allow fixture creation in production")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || *count < 1 || *count > 500 {
		return errors.New("users must be between 1 and 500")
	}
	if os.Getenv("APP_ENV") == "prod" && !*confirm {
		return errors.New("production seeding requires --confirm-production")
	}
	password := os.Getenv("LOAD_TEST_USER_PASSWORD")
	if !validRegistrationPassword(password) {
		return errors.New("LOAD_TEST_USER_PASSWORD must meet the account password requirements")
	}
	hash, err := registrationPassword(password)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	db, err := pgxpool.New(ctx, databaseURL())
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('load-test-fixtures',0))"); err != nil {
		return err
	}
	var commander, island string
	if err = tx.QueryRow(ctx, "SELECT id FROM card WHERE scryfall_id='0f16252d-0692-43f6-b980-ed9a6d937637' AND commander_legal").Scan(&commander); err != nil {
		return fmt.Errorf("load-test commander missing: %w", err)
	}
	if err = tx.QueryRow(ctx, "SELECT id FROM card WHERE scryfall_id='0563dcbc-59da-468a-97ed-37cd5e36d14a' AND commander_legal").Scan(&island); err != nil {
		return fmt.Errorf("load-test basic land missing: %w", err)
	}
	created, existing := 0, 0
	for i := 1; i <= *count; i++ {
		name := fmt.Sprintf("test%02d", i)
		email := name + "@test.com"
		var user string
		err = tx.QueryRow(ctx, "SELECT id FROM app_user WHERE email=$1", email).Scan(&user)
		if err == nil {
			var fixture bool
			if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deck WHERE owner_id=$1 AND name='Load Test Deck' AND visibility='private') AND NOT EXISTS(SELECT 1 FROM app_user_role WHERE user_id=$1 AND role_code<>'ROLE_USER') AND NOT EXISTS(SELECT 1 FROM room_player p JOIN room r ON r.id=p.room_id WHERE p.user_id=$1 AND r.status<>'archived')", user).Scan(&fixture); err != nil {
				return err
			}
			if !fixture {
				return fmt.Errorf("existing account %s is not an idle load-test fixture", name)
			}
			// Existing fixtures retain their password; report a mismatch so a test cannot silently use stale credentials.
			var stored string
			if err = tx.QueryRow(ctx, "SELECT password FROM app_user WHERE id=$1", user).Scan(&stored); err != nil {
				return err
			}
			if stored != hash && !loginPassword(stored, password) {
				return fmt.Errorf("existing fixture %s has a different password", name)
			}
			existing++
		} else if errors.Is(err, pgx.ErrNoRows) {
			user, err = deckUUID()
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO app_user(id,email,display_name,public_handle,password,email_verified_at,created_at,updated_at) VALUES($1,$2,$3,$3,$4,now(),now(),now())", user, email, name, hash); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_USER')", user); err != nil {
				return err
			}
			deck, err := deckUUID()
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO deck(id,owner_id,creator_user_id,name,format,visibility,is_valid,slug,created_at,updated_at) VALUES($1,$2,$2,'Load Test Deck','commander','private',false,$1,now(),now())", deck, user); err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO deck_card(id,deck_id,card_id,quantity,section,updated_at) VALUES(gen_random_uuid()::text,$1,$2,1,'commander',now()),(gen_random_uuid()::text,$1,$3,99,'main',now())", deck, commander, island); err != nil {
				return err
			}
			created++
		} else {
			return err
		}
		var deck string
		if err = tx.QueryRow(ctx, "SELECT id FROM deck WHERE owner_id=$1 AND name='Load Test Deck' AND visibility='private' ORDER BY id LIMIT 1", user).Scan(&deck); err != nil {
			return err
		}
		validation, err := validateCommanderDeck(ctx, tx, deck, "commander")
		if err != nil {
			return err
		}
		if !validation.Valid {
			return fmt.Errorf("invalid load-test deck for %s: %v", name, validation.Errors)
		}
		if err = persistDeckValidity(ctx, tx, deck, true); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Load-test fixtures ready: %d new, %d existing, %d valid private Commander decks\n", created, existing, *count)
	return nil
}
