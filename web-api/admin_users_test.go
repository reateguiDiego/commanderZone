package main

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminUserFiltersAndLocalization(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	code, name := "ES", "Spain"
	users := []adminUserRow{
		{id: "a", name: "Target First", rank: 1, privateDecks: 2, presence: "online", created: now, lastSeen: &now, countryCode: &code, countryName: &name, language: "es", premium: "none"},
		{id: "b", name: "Target Second", rank: 2, publicDecks: 1, presence: "offline", created: now, language: "en", premium: "tier1"},
	}
	c := parseAdminCriteria(url.Values{"q": {"target"}, "role": {"ROLE_USER"}, "status": {"active"}, "limit": {"500"}})
	if !c.matches(users[0], now) || c.matches(users[1], now) || c.limit != 100 {
		t.Fatal(c)
	}
	if compareAdminUsers(users[0], users[1], "totalDecks") <= 0 {
		t.Fatal("deck sorting")
	}
	summary := adminUserSummary(users, now)
	if summary["online"] != 1 || summary["totalDecks"] != 3 || summary["neverConnected"] != 1 {
		t.Fatal(summary)
	}
	localization, countries := adminLocalization(users)
	if len(countries) != 2 || localization["active"].(map[string]any)["totalUsers"] != 1 {
		t.Fatal(localization, countries)
	}
	continents := localization["active"].(map[string]any)["continents"].([]adminGroup)
	if len(continents) != 1 || valueOr(continents[0].Name, "") != "Europe" {
		t.Fatal(continents)
	}
	if _, ok := users[0].view(nil, 0, false)["moderationCounters"]; ok {
		t.Fatal("support moderation disclosure")
	}
}
func TestAdminUserDatabaseProjection(t *testing.T) {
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
	_, err = tx.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at,last_seen_country_code,app_language,last_seen_at) VALUES($1,$2,$3,'test',$4,$4,'ES','es',$4)`, id, id+"@example.test", id[len(id)-20:], now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_SUPPORT')`, id)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readAdminUserRows(ctx, tx, now, id)
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	u := rows[0]
	if u.role() != roleSupport || !u.active() || valueOr(u.countryName, "") != "Spain" {
		t.Fatal(u)
	}
	details, err := readAdminUserDetails(ctx, tx, []string{id}, now)
	if err != nil || details.sessions[id] != 0 {
		t.Fatal(details, err)
	}
}
