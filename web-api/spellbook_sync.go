package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func spellValue(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if m[k] != nil {
			return m[k]
		}
	}
	return nil
}
func spellString(v any) any {
	switch v.(type) {
	case string, float64, bool, json.Number:
		if s := strings.TrimSpace(deckString(v)); s != "" {
			return s
		}
	}
	return nil
}
func spellInt(v any) any {
	if n, e := strconv.ParseFloat(deckString(v), 64); e == nil {
		return int(n)
	}
	return nil
}
func spellBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case float64:
		return x == 1
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "1", "true", "t", "yes", "y":
			return true
		}
	}
	return false
}
func spellList(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{}
}
func spellObject(v any) map[string]any { m, _ := v.(map[string]any); return m }
func spellIdentity(v any) []string {
	out := []string{}
	if list, ok := v.([]any); ok {
		for _, x := range list {
			if s := spellString(x); s != nil {
				out = append(out, s.(string))
			}
		}
	} else {
		seen := map[string]bool{}
		for _, r := range strings.ToUpper(deckString(v)) {
			s := string(r)
			if strings.Contains("WUBRGC", s) && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
	}
	sort.Strings(out)
	return out
}
func spellFeatureType(n string) string {
	n = strings.ToLower(n)
	switch {
	case strings.Contains(n, "win the game"):
		return "win_game"
	case strings.Contains(n, "infinite") && strings.Contains(n, "mana"):
		return "infinite_mana"
	case strings.Contains(n, "infinite") && strings.Contains(n, "damage"):
		return "infinite_damage"
	case strings.Contains(n, "infinite") && strings.Contains(n, "tokens"):
		return "infinite_tokens"
	case strings.Contains(n, "draw"):
		return "draw"
	case strings.Contains(n, "mill"):
		return "mill"
	case strings.Contains(n, "storm"):
		return "storm"
	case strings.Contains(n, "lifegain") || strings.Contains(n, "life gain"):
		return "lifegain"
	case strings.Contains(n, "lifeloss") || strings.Contains(n, "life loss"):
		return "lifeloss"
	case strings.Contains(n, "can't") || strings.Contains(n, "cannot") || strings.Contains(n, "prevent") || strings.Contains(n, "lock"):
		return "lock"
	}
	return "other"
}
func spellRelationHash(m map[string]any) map[string]any {
	out := map[string]any{"quantity": m["quantity"], "zoneLocations": spellValue(m, "zoneLocations", "zone_locations"), "mustBeCommander": spellValue(m, "mustBeCommander", "must_be_commander")}
	if out["zoneLocations"] == nil {
		out["zoneLocations"] = []any{}
	}
	if out["mustBeCommander"] == nil {
		out["mustBeCommander"] = false
	}
	for _, zone := range []string{"battlefield", "graveyard", "library", "exile"} {
		out[zone+"CardState"] = spellValue(m, zone+"CardState", zone+"_card_state")
	}
	return out
}
func spellSourceHash(m map[string]any) string {
	out := map[string]any{}
	for _, k := range strings.Fields("id identity status popularity bracketTag description manaNeeded manaValueNeeded easyPrerequisites notablePrerequisites variantCount") {
		out[k] = m[k]
	}
	uses, produces, requires := []any{}, []any{}, []any{}
	for _, v := range spellList(m["uses"]) {
		if row := spellObject(v); row != nil {
			r := spellRelationHash(row)
			c := spellObject(row["card"])
			r["oracleId"] = spellValue(c, "oracleId", "oracle_id")
			r["name"] = c["name"]
			uses = append(uses, r)
		}
	}
	for _, v := range spellList(m["produces"]) {
		if row := spellObject(v); row != nil {
			produces = append(produces, map[string]any{"featureId": spellObject(row["feature"])["id"], "quantity": row["quantity"]})
		}
	}
	for _, v := range spellList(m["requires"]) {
		if row := spellObject(v); row != nil {
			r := spellRelationHash(row)
			r["templateId"] = spellObject(row["template"])["id"]
			requires = append(requires, r)
		}
	}
	out["uses"], out["produces"], out["requires"] = uses, produces, requires
	// PHP json_encode sorts object keys, escapes slashes and non-ASCII, and preserves array order.
	raw, _ := json.Marshal(out)
	s := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&", `/`, `\/`).Replace(string(raw))
	var encoded strings.Builder
	for _, r := range s {
		if r > 127 {
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&encoded, `\u%04x`, u)
			}
		} else {
			encoded.WriteRune(r)
		}
	}
	h := sha256.Sum256([]byte(encoded.String()))
	return hex.EncodeToString(h[:])
}

type spellSync struct {
	ctx                             context.Context
	conn                            *pgxpool.Conn
	run                             string
	seen, inserted, updated, failed int
	warnings                        []string
}

func (s *spellSync) warn(message string) { s.failed++; s.warnings = append(s.warnings, message) }
func (s *spellSync) upsert(kind string, m map[string]any) error {
	external, name := spellString(m["id"]), spellString(m["name"])
	if external == nil || name == nil {
		s.warn("Spellbook " + strings.TrimSuffix(kind, "s") + " skipped because id or name was missing.")
		return nil
	}
	id, err := deckUUID()
	if err != nil {
		return err
	}
	var inserted bool
	if kind == "features" {
		err = s.conn.QueryRow(s.ctx, `INSERT INTO spellbook_feature(id,external_id,name,normalized_name,feature_type,uncountable,status) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(external_id) DO UPDATE SET name=excluded.name,normalized_name=excluded.normalized_name,feature_type=excluded.feature_type,uncountable=excluded.uncountable,status=excluded.status WHERE (spellbook_feature.name,spellbook_feature.normalized_name,spellbook_feature.feature_type,spellbook_feature.uncountable,spellbook_feature.status) IS DISTINCT FROM (excluded.name,excluded.normalized_name,excluded.feature_type,excluded.uncountable,excluded.status) RETURNING xmax=0`, id, external, name, strings.ToLower(name.(string)), spellFeatureType(name.(string)), spellBool(m["uncountable"]), spellString(m["status"])).Scan(&inserted)
	} else {
		err = s.conn.QueryRow(s.ctx, `INSERT INTO spellbook_template(id,external_id,name,scryfall_query,scryfall_api) VALUES($1,$2,$3,$4,$5) ON CONFLICT(external_id) DO UPDATE SET name=excluded.name,scryfall_query=excluded.scryfall_query,scryfall_api=excluded.scryfall_api WHERE (spellbook_template.name,spellbook_template.scryfall_query,spellbook_template.scryfall_api) IS DISTINCT FROM (excluded.name,excluded.scryfall_query,excluded.scryfall_api) RETURNING xmax=0`, id, external, name, spellString(spellValue(m, "scryfallQuery", "scryfall_query")), spellString(spellValue(m, "scryfallApi", "scryfall_api"))).Scan(&inserted)
	}
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if inserted {
		s.inserted++
	} else {
		s.updated++
	}
	return nil
}
func (s *spellSync) variant(m map[string]any) error {
	external := spellString(m["id"])
	if external == nil {
		s.warn("Spellbook variant skipped because id was missing.")
		return nil
	}
	if spellBool(m["spoiler"]) {
		return nil
	}
	legal := spellObject(m["legalities"])
	if legal == nil {
		s.warnings = append(s.warnings, fmt.Sprintf("Spellbook variant %q did not include legalities metadata.", external))
	} else if legal["commander"] == false {
		return nil
	}
	hash := spellSourceHash(m)
	tx, err := s.conn.Begin(s.ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	var id, old string
	err = tx.QueryRow(s.ctx, `SELECT id,source_hash FROM spellbook_combo_variant WHERE external_id=$1 FOR UPDATE`, external).Scan(&id, &old)
	insert := err == pgx.ErrNoRows
	if err != nil && !insert {
		return err
	}
	if !insert && old == hash {
		return nil
	}
	if insert {
		id, err = deckUUID()
		if err != nil {
			return err
		}
	}
	identity, _ := json.Marshal(spellIdentity(m["identity"]))
	var mana any
	if x, e := strconv.ParseFloat(deckString(spellValue(m, "manaValueNeeded", "mana_value_needed")), 64); e == nil {
		mana = strconv.FormatFloat(x, 'f', -1, 64)
	}
	_, err = tx.Exec(s.ctx, `INSERT INTO spellbook_combo_variant(id,external_id,identity,status,popularity,bracket_tag,description,mana_needed,mana_value_needed,easy_prerequisites,notable_prerequisites,variant_count,source_hash,synced_at) VALUES($1,$2,$3::jsonb,$4,$5,$6,$7,$8,$9::numeric,$10,$11,$12,$13,now()) ON CONFLICT(external_id) DO UPDATE SET identity=excluded.identity,status=excluded.status,popularity=excluded.popularity,bracket_tag=excluded.bracket_tag,description=excluded.description,mana_needed=excluded.mana_needed,mana_value_needed=excluded.mana_value_needed,easy_prerequisites=excluded.easy_prerequisites,notable_prerequisites=excluded.notable_prerequisites,variant_count=excluded.variant_count,source_hash=excluded.source_hash,synced_at=excluded.synced_at`, id, external, string(identity), spellString(m["status"]), spellInt(m["popularity"]), spellString(spellValue(m, "bracketTag", "bracket_tag")), spellString(m["description"]), spellString(spellValue(m, "manaNeeded", "mana_needed")), mana, spellString(spellValue(m, "easyPrerequisites", "easy_prerequisites")), spellString(spellValue(m, "notablePrerequisites", "notable_prerequisites")), spellInt(spellValue(m, "variantCount", "variant_count")), hash)
	if err != nil {
		return err
	}
	for _, table := range []string{"spellbook_combo_card", "spellbook_combo_feature", "spellbook_combo_requirement"} {
		if _, err = tx.Exec(s.ctx, "DELETE FROM "+table+" WHERE combo_variant_id=$1", id); err != nil {
			return err
		}
	}
	for _, kind := range []string{"uses", "requires"} {
		for _, v := range spellList(m[kind]) {
			r := spellObject(v)
			if r == nil {
				continue
			}
			relationID, e := deckUUID()
			if e != nil {
				return e
			}
			quantity := spellInt(r["quantity"])
			if quantity == nil {
				quantity = 1
			}
			zones, _ := json.Marshal(spellList(spellValue(r, "zoneLocations", "zone_locations")))
			args := []any{relationID, id, quantity, string(zones), spellBool(spellValue(r, "mustBeCommander", "must_be_commander"))}
			for _, zone := range []string{"battlefield", "graveyard", "library", "exile"} {
				args = append(args, spellString(spellValue(r, zone+"CardState", zone+"_card_state")))
			}
			if kind == "uses" {
				c := spellObject(r["card"])
				oracle := spellString(spellValue(c, "oracleId", "oracle_id"))
				if oracle == nil {
					s.warn(fmt.Sprintf("Spellbook variant %q use skipped because oracleId was missing.", external))
					continue
				}
				name := spellString(c["name"])
				if name == nil {
					name = "Unknown card"
				}
				args = append(args, oracle, name)
				_, err = tx.Exec(s.ctx, `INSERT INTO spellbook_combo_card(id,combo_variant_id,quantity,zone_locations,must_be_commander,battlefield_card_state,graveyard_card_state,library_card_state,exile_card_state,oracle_id,name) VALUES($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10,$11)`, args...)
			} else {
				externalTemplate := spellString(spellObject(r["template"])["id"])
				var template *string
				if externalTemplate != nil {
					err = tx.QueryRow(s.ctx, `SELECT id FROM spellbook_template WHERE external_id=$1`, externalTemplate).Scan(&template)
					if err == pgx.ErrNoRows {
						s.warn(fmt.Sprintf("Spellbook variant %q requirement template %q was not imported.", external, externalTemplate))
					} else if err != nil {
						return err
					}
				}
				args = append(args, template)
				_, err = tx.Exec(s.ctx, `INSERT INTO spellbook_combo_requirement(id,combo_variant_id,quantity,zone_locations,must_be_commander,battlefield_card_state,graveyard_card_state,library_card_state,exile_card_state,template_id) VALUES($1,$2,$3,$4::jsonb,$5,$6,$7,$8,$9,$10)`, args...)
			}
			if err != nil {
				return err
			}
		}
	}
	for _, v := range spellList(m["produces"]) {
		r := spellObject(v)
		if r == nil {
			continue
		}
		feature := spellString(spellObject(r["feature"])["id"])
		var fid string
		err = tx.QueryRow(s.ctx, `SELECT id FROM spellbook_feature WHERE external_id=$1`, feature).Scan(&fid)
		if err == pgx.ErrNoRows {
			s.warn(fmt.Sprintf("Spellbook variant %q produce skipped because feature was not imported.", external))
			continue
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(s.ctx, `INSERT INTO spellbook_combo_feature(combo_variant_id,feature_id,quantity) VALUES($1,$2,$3) ON CONFLICT(combo_variant_id,feature_id) DO UPDATE SET quantity=excluded.quantity`, id, fid, spellInt(r["quantity"]))
		if err != nil {
			return err
		}
	}
	if err = tx.Commit(s.ctx); err != nil {
		return err
	}
	if insert {
		s.inserted++
	} else {
		s.updated++
	}
	return nil
}
func spellPage(ctx context.Context, client *http.Client, address string) (map[string]any, error) {
	var lastError error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json;q=0.9,*/*;q=0.8")
		req.Header.Set("User-Agent", "CommanderZone/1.0 deck-analysis")
		res, err := client.Do(req)
		lastError = err
		delay := time.Duration(attempt+1) * time.Second
		if err == nil {
			if res.StatusCode >= 200 && res.StatusCode < 300 {
				var page map[string]any
				err = json.NewDecoder(res.Body).Decode(&page)
				res.Body.Close()
				return page, err
			}
			res.Body.Close()
			lastError = fmt.Errorf("HTTP %d", res.StatusCode)
			if res.StatusCode != 429 && res.StatusCode != 500 && res.StatusCode != 502 && res.StatusCode != 503 && res.StatusCode != 504 {
				return nil, fmt.Errorf("Spellbook HTTP %d", res.StatusCode)
			}
			if res.StatusCode == 429 {
				delay = 120 * time.Second
			}
			if n, e := strconv.Atoi(res.Header.Get("Retry-After")); e == nil {
				delay = time.Duration(max(1, min(120, n))) * time.Second
			}
		}
		if attempt == 3 {
			break
		}
		fmt.Printf("Spellbook retry attempt=%d delay=%s error=%v\n", attempt+1, delay, lastError)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, fmt.Errorf("Spellbook request failed: %s: %w", address, lastError)
}
func syncSpellbook() (err error) {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	conn, err := db.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	var locked bool
	if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended('spellbook-sync',0))`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return fmt.Errorf("Spellbook sync already running")
	}
	defer conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtextextended('spellbook-sync',0))`)
	run, err := deckUUID()
	if err != nil {
		return err
	}
	s := spellSync{ctx: ctx, conn: conn, run: run, warnings: []string{}}
	endpoints := []string{"features", "templates", "variants"}
	if _, err = conn.Exec(ctx, `UPDATE external_sync_run SET finished_at=now(),status='interrupted',error_summary=coalesce(error_summary,'Previous Spellbook sync did not finish.') WHERE source='spellbook' AND status='running'`); err != nil {
		return err
	}
	if _, err = conn.Exec(ctx, `INSERT INTO external_sync_run(id,source,started_at,status,metadata) VALUES($1,'spellbook',now(),'running','{"endpoints":["features","templates","variants"]}')`, run); err != nil {
		return err
	}
	defer func() {
		status := "success"
		if err != nil {
			status = "failed"
			s.warn(err.Error())
		}
		metadata, _ := json.Marshal(map[string]any{"endpoints": endpoints, "warnings": s.warnings[:min(100, len(s.warnings))]})
		var summary any
		if len(s.warnings) > 0 {
			summary = strings.Join(s.warnings[:min(10, len(s.warnings))], "\n")
		}
		_, e := conn.Exec(ctx, `UPDATE external_sync_run SET finished_at=now(),status=$2,items_seen=$3,items_inserted=$4,items_updated=$5,items_failed=$6,error_summary=$7,metadata=$8::json WHERE id=$1`, run, status, s.seen, s.inserted, s.updated, s.failed, summary, string(metadata))
		if err == nil {
			err = e
		}
		fmt.Printf("Commander Spellbook %s. runId=%s seen=%d inserted=%d updated=%d failed=%d\n", status, run, s.seen, s.inserted, s.updated, s.failed)
	}()
	client := &http.Client{Timeout: 30 * time.Second}
	for _, kind := range endpoints {
		address := "https://backend.commanderspellbook.com/" + kind + "/?limit=500"
		for address != "" {
			u, e := url.Parse(address)
			if e != nil || u.Scheme != "https" || u.Host != "backend.commanderspellbook.com" {
				return fmt.Errorf("invalid Spellbook pagination URL")
			}
			page, e := spellPage(ctx, client, address)
			if e != nil {
				return e
			}
			results, ok := page["results"].([]any)
			if !ok {
				return fmt.Errorf("invalid Spellbook results")
			}
			for _, v := range results {
				m := spellObject(v)
				if m == nil {
					continue
				}
				s.seen++
				if kind == "variants" {
					e = s.variant(m)
				} else {
					e = s.upsert(kind, m)
				}
				if e != nil {
					return e
				}
			}
			address = strings.TrimSpace(deckString(page["next"]))
			time.Sleep(500 * time.Millisecond)
			if _, err = conn.Exec(ctx, `UPDATE external_sync_run SET items_seen=$2,items_inserted=$3,items_updated=$4,items_failed=$5,metadata=(metadata::jsonb||jsonb_build_object('current_endpoint',$6::text))::json WHERE id=$1`, run, s.seen, s.inserted, s.updated, s.failed, kind); err != nil {
				return err
			}
			fmt.Printf("Spellbook progress endpoint=%s seen=%d inserted=%d updated=%d failed=%d\n", kind, s.seen, s.inserted, s.updated, s.failed)
		}
	}
	return nil
}
