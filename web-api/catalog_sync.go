package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var errBulkMissing = errors.New("Scryfall bulk type unavailable")

func bulkURLAllowed(u *url.URL) bool {
	if u == nil || u.Scheme != "https" || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "scryfall.com" || strings.HasSuffix(host, ".scryfall.com") || host == "scryfall.io" || strings.HasSuffix(host, ".scryfall.io")
}

var bulkClient = &http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) > 5 || !bulkURLAllowed(r.URL) {
		return errors.New("bulk redirect not allowed")
	}
	return nil
}}

func bulkGET(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil || !bulkURLAllowed(u) {
		return nil, errors.New("invalid bulk URL")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	agent := os.Getenv("SCRYFALL_USER_AGENT")
	if agent == "" {
		return nil, errors.New("SCRYFALL_USER_AGENT is required for downloads")
	}
	r.Header.Set("User-Agent", agent)
	r.Header.Set("Accept", "application/json;q=0.9,*/*;q=0.8")
	res, err := bulkClient.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		if res.StatusCode == 404 {
			return nil, errBulkMissing
		}
		return nil, fmt.Errorf("bulk HTTP %d", res.StatusCode)
	}
	return res, nil
}
func streamBulk(ctx context.Context, kind, file string, visit func(map[string]any) (bool, error)) error {
	var input io.ReadCloser
	gz := strings.HasSuffix(strings.ToLower(file), ".jsonl.gz")
	if file != "" {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		input = f
	} else {
		metadata, err := bulkGET(ctx, "https://api.scryfall.com/bulk-data/"+kind)
		if err != nil {
			return err
		}
		var m struct {
			URI   string `json:"download_uri"`
			JSONL string `json:"jsonl_download_uri"`
		}
		err = json.NewDecoder(metadata.Body).Decode(&m)
		metadata.Body.Close()
		if err != nil {
			return err
		}
		if m.URI == "" {
			m.URI = m.JSONL
			gz = true
		}
		if m.URI == "" {
			return errBulkMissing
		}
		res, err := bulkGET(ctx, m.URI)
		if err != nil {
			return err
		}
		input = res.Body
	}
	defer input.Close()
	if gz {
		reader, err := gzip.NewReader(input)
		if err != nil {
			return err
		}
		defer reader.Close()
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "" {
				continue
			}
			var row map[string]any
			if err = json.Unmarshal(scanner.Bytes(), &row); err != nil {
				return err
			}
			done, err := visit(row)
			if err != nil || done {
				return err
			}
		}
		return scanner.Err()
	}
	decoder := json.NewDecoder(input)
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('[') {
		return errors.New("expected bulk JSON array")
	}
	for decoder.More() {
		var row map[string]any
		if err = decoder.Decode(&row); err != nil {
			return err
		}
		done, err := visit(row)
		if err != nil || done {
			return err
		}
	}
	_, err = decoder.Token()
	return err
}
func sourceString(row map[string]any, key string) any {
	v := row[key]
	if v == nil {
		if faces, ok := row["card_faces"].([]any); ok && len(faces) > 0 {
			if face, ok := faces[0].(map[string]any); ok {
				v = face[key]
			}
		}
	}
	return scalar(v)
}
func arrayOrEmpty(v any) any {
	if v == nil {
		return []any{}
	}
	return v
}
func cardImportRow(data map[string]any, rulings any) map[string]any {
	row := project(data, "id:scryfall_id oracle_id name colors color_identity legalities all_parts produced_mana prices layout set:set_code collector_number lang printed_name flavor_name image_status edhrec_rank keywords")
	name, _ := data["name"].(string)
	row["normalized_name"] = strings.ToLower(strings.Join(strings.Fields(name), " "))
	for _, k := range strings.Fields("mana_cost type_line oracle_text power toughness loyalty defense set_name rarity") {
		row[k] = sourceString(data, k)
	}
	faces := []any{}
	if list, ok := data["card_faces"].([]any); ok {
		for _, face := range list {
			if _, ok := face.(map[string]any); ok {
				faces = append(faces, face)
			}
		}
	}
	row["card_faces"] = faces
	if data["oracle_text"] == nil {
		texts := []string{}
		for _, face := range faces {
			if v, ok := face.(map[string]any)["oracle_text"].(string); ok && strings.TrimSpace(v) != "" {
				texts = append(texts, strings.TrimSpace(v))
			}
		}
		row["oracle_text"] = nil
		if len(texts) > 0 {
			row["oracle_text"] = strings.Join(texts, "\n//\n")
		}
	}
	images := data["image_uris"]
	if images == nil && len(faces) > 0 {
		images = faces[0].(map[string]any)["image_uris"]
	}
	row["image_uris"] = arrayOrEmpty(images)
	root := map[string]any{}
	for _, k := range strings.Fields("power toughness loyalty defense") {
		root[k] = sourceString(data, k)
	}
	root["handModifier"] = sourceString(data, "hand_modifier")
	root["lifeModifier"] = sourceString(data, "life_modifier")
	faceStats := []any{}
	for _, face := range faces {
		m := face.(map[string]any)
		v := stats(m)
		v["name"] = scalar(m["name"])
		v["handModifier"] = scalar(m["hand_modifier"])
		v["lifeModifier"] = scalar(m["life_modifier"])
		faceStats = append(faceStats, v)
	}
	row["face_stats"] = map[string]any{"root": root, "faces": faceStats}
	for _, k := range strings.Fields("colors color_identity legalities all_parts produced_mana prices keywords") {
		row[k] = arrayOrEmpty(row[k])
	}
	if row["layout"] == nil {
		row["layout"] = "normal"
	}
	row["mana_value"] = data["cmc"]
	if row["mana_value"] == nil {
		row["mana_value"] = data["mana_value"]
	}
	legal, _ := data["legalities"].(map[string]any)
	row["commander_legal"] = legal["commander"] == "legal"
	row["is_game_changer"] = data["game_changer"] == true || data["is_game_changer"] == true
	row["has_rulings"] = rulings
	return row
}

// All writes for a single printing share one transaction, preserving existing card IDs.
func importPrinting(ctx context.Context, tx pgx.Tx, data map[string]any, rulings any, skip bool) (bool, error) {
	id, _ := data["id"].(string)
	if id == "" || data["name"] == nil {
		return false, nil
	}
	if status, _ := data["image_status"].(string); member(strings.ToLower(strings.TrimSpace(status)), "missing|placeholder") {
		return false, nil
	}
	if skip {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM card WHERE scryfall_id=$1)`, id).Scan(&exists); err != nil || exists {
			return false, err
		}
	}
	row := cardImportRow(data, rulings)
	raw, err := json.Marshal(row)
	if err != nil {
		return false, err
	}
	columns := strings.Fields("scryfall_id oracle_id name normalized_name mana_cost type_line oracle_text power toughness loyalty defense keywords edhrec_rank is_game_changer face_stats colors color_identity legalities image_uris card_faces all_parts mana_value produced_mana prices layout commander_legal set_code set_name rarity collector_number lang printed_name flavor_name image_status")
	updates := []string{}
	for _, c := range columns[1:] {
		updates = append(updates, c+"=EXCLUDED."+c)
	}
	sql := `INSERT INTO card(id,` + strings.Join(columns, ",") + `,has_rulings,updated_at) SELECT gen_random_uuid()::text,` + strings.Join(columns, ",") + `,coalesce(has_rulings,false),now() FROM jsonb_populate_record(NULL::card,$1::jsonb) ON CONFLICT(scryfall_id) DO UPDATE SET ` + strings.Join(updates, ",") + `,has_rulings=coalesce(($1::jsonb->>'has_rulings')::boolean,card.has_rulings),updated_at=now()`
	if _, err = tx.Exec(ctx, sql, raw); err != nil {
		return false, err
	}
	if err = upsertPrintViews(ctx, tx, id, sourceString(data, "printed_type_line"), trimmedScalar(data["printed_text"]), false); err != nil {
		return false, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM card_token_relation WHERE source_scryfall_id=$1`, id); err != nil {
		return false, err
	}
	if parts, ok := data["all_parts"].([]any); ok {
		for _, part := range parts {
			p, ok := part.(map[string]any)
			if !ok || p["component"] != "token" {
				continue
			}
			token, _ := p["id"].(string)
			if token == "" {
				continue
			}
			name, _ := p["name"].(string)
			if strings.TrimSpace(name) == "" {
				name = "Unknown token"
			}
			if _, err = tx.Exec(ctx, `INSERT INTO card_token_relation(source_scryfall_id,source_oracle_id,token_scryfall_id,token_name,token_uri,updated_at) VALUES($1,$2,$3,$4,$5,now()) ON CONFLICT(source_scryfall_id,token_scryfall_id) DO NOTHING`, id, row["oracle_id"], token, name, trimmedScalar(p["uri"])); err != nil {
				return false, err
			}
		}
	}
	return true, nil
}
func syncCatalog(args []string) error {
	return syncCatalogCards(args, true)
}

func syncCatalogCards(args []string, includePrecons bool) error {
	flags := flag.NewFlagSet("scryfall-sync", flag.ContinueOnError)
	file := flags.String("file", "", "Local cards JSON or JSONL gzip")
	precons := flags.String("precons-file", "", "Local MTGJSON AllDeckFiles.tar.gz")
	rulingsFile := flags.String("rulings-file", "", "Local rulings JSON")
	kind := flags.String("bulk-type", "all_cards", "Bulk type")
	limit := flags.Int("limit", 0, "Maximum imported cards, zero means unlimited")
	skip := flags.Bool("skip-existing", false, "Skip existing IDs")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !member(*kind, "all_cards|default_cards") || *limit < 0 {
		return errors.New("invalid bulk type or limit")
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
	var locked bool
	if err = conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(34821056)`).Scan(&locked); err != nil {
		return err
	}
	if !locked {
		return errors.New("catalog import already running")
	}
	defer conn.Exec(ctx, `SELECT pg_advisory_unlock(34821056)`)
	rulings := map[string]bool{}
	available := *rulingsFile != "" || *file == ""
	if available {
		err = streamBulk(ctx, "rulings", *rulingsFile, func(row map[string]any) (bool, error) {
			if id, ok := row["oracle_id"].(string); ok {
				rulings[id] = true
			}
			return false, nil
		})
		if errors.Is(err, errBulkMissing) {
			available = false
		} else if err != nil {
			return err
		}
	}
	count := 0
	err = streamBulk(ctx, *kind, *file, func(row map[string]any) (bool, error) {
		var has any
		if v, ok := row["has_rulings"].(bool); ok {
			has = v
		} else if available {
			id, _ := row["oracle_id"].(string)
			has = rulings[id]
		}
		tx, err := conn.Begin(ctx)
		if err != nil {
			return false, err
		}
		defer tx.Rollback(ctx)
		imported, err := importPrinting(ctx, tx, row, has, *skip)
		if err != nil {
			return false, err
		}
		if err = tx.Commit(ctx); err != nil {
			return false, err
		}
		if imported {
			count++
			if count%500 == 0 {
				fmt.Printf("Imported %d cards\n", count)
			}
		}
		return *limit > 0 && count >= *limit, nil
	})
	if err != nil {
		return err
	}
	fmt.Printf("Imported %d cards. Rebuilding derived catalog.\n", count)
	if err := rebuildCatalog(ctx, conn, "all"); err != nil {
		return err
	}
	if includePrecons && (*precons != "" || (*file == "" && *limit == 0)) {
		return syncPrecons(ctx, conn, *precons)
	}
	return nil
}

func upsertPrintViews(ctx context.Context, tx pgx.Tx, id string, printedType, printedText any, backfill bool) error {
	_, err := tx.Exec(ctx, `INSERT INTO card_print(scryfall_id,oracle_id,normalized_name,set_code,collector_number,default_name,default_lang,default_set_name,default_mana_cost,default_type_line,default_oracle_text,default_image_uris,default_card_faces,layout,commander_legal,updated_at) SELECT scryfall_id,oracle_id,normalized_name,set_code,collector_number,name,CASE WHEN $2::boolean THEN coalesce(nullif(btrim(lang),''),'en') ELSE lang END,set_name,mana_cost,type_line,oracle_text,image_uris,card_faces,layout,commander_legal,now() FROM card WHERE scryfall_id=$1 ON CONFLICT(scryfall_id) DO UPDATE SET oracle_id=EXCLUDED.oracle_id,normalized_name=EXCLUDED.normalized_name,set_code=EXCLUDED.set_code,collector_number=EXCLUDED.collector_number,default_name=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_name ELSE card_print.default_name END,default_lang=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_lang ELSE card_print.default_lang END,default_set_name=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_set_name ELSE card_print.default_set_name END,default_mana_cost=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_mana_cost ELSE card_print.default_mana_cost END,default_type_line=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_type_line ELSE card_print.default_type_line END,default_oracle_text=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_oracle_text ELSE card_print.default_oracle_text END,default_image_uris=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_image_uris ELSE card_print.default_image_uris END,default_card_faces=CASE WHEN EXCLUDED.default_lang='en' OR card_print.default_lang IS NULL THEN EXCLUDED.default_card_faces ELSE card_print.default_card_faces END,layout=EXCLUDED.layout,commander_legal=EXCLUDED.commander_legal,updated_at=now()`, id, backfill)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO card_print_locale(
			print_scryfall_id,lang,name,printed_name,mana_cost,type_line,oracle_text,printed_text,set_name,image_uris,card_faces,image_status,updated_at)
		SELECT scryfall_id,CASE WHEN $3::boolean THEN coalesce(nullif(btrim(lang),''),'en') ELSE lang END,
			name,printed_name,mana_cost,coalesce($2::varchar,type_line),oracle_text,$4,set_name,image_uris,card_faces,image_status,now()
		FROM card WHERE scryfall_id=$1 AND ($3::boolean OR (lang IS NOT NULL AND lang<>''))
		ON CONFLICT(print_scryfall_id,lang) DO UPDATE SET
			name=EXCLUDED.name,printed_name=EXCLUDED.printed_name,mana_cost=EXCLUDED.mana_cost,
			type_line=EXCLUDED.type_line,oracle_text=EXCLUDED.oracle_text,
			printed_text=coalesce(EXCLUDED.printed_text,card_print_locale.printed_text),
			set_name=EXCLUDED.set_name,image_uris=EXCLUDED.image_uris,card_faces=EXCLUDED.card_faces,
			image_status=EXCLUDED.image_status,updated_at=now()`, id, printedType, backfill, printedText)
	if err != nil {
		return err
	}
	return nil
}
