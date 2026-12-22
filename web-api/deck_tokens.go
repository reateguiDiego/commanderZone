package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math/rand"
	"net/http"
	"sort"
	"strings"
)

func sortDeckLines(lines []any) {
	sort.Slice(lines, func(i, j int) bool {
		return lines[i].(map[string]any)["id"].(string) < lines[j].(map[string]any)["id"].(string)
	})
}
func (s service) deckTokens(ctx context.Context, id, lang string) ([]any, []any, error) {
	return s.resolveDeckTokens(ctx, id, lang, false)
}

func (s service) resolveDeckTokens(ctx context.Context, id, lang string, editor bool) ([]any, []any, error) {
	data, unresolved := []any{}, []any{}
	rows, err := readObjects(ctx, s.db, `SELECT jsonb_build_object('source',source.scryfall_id,'name',source.name,'section',dc.section,'relation',r.token_scryfall_id,'tokenName',r.token_name,'uri',r.token_uri) FROM deck_card dc JOIN card source ON source.id=dc.card_id JOIN card_token_relation r ON r.source_scryfall_id=source.scryfall_id OR r.source_oracle_id=source.oracle_id WHERE dc.deck_id=$1 ORDER BY dc.id,r.token_name,r.token_scryfall_id`, id)
	if err != nil {
		return nil, nil, err
	}
	ids := []string{}
	for _, r := range rows {
		if v, ok := r["relation"].(string); ok && v != "" {
			ids = append(ids, v)
		}
	}
	tokens, err := readObjects(ctx, s.db, `WITH sources AS (SELECT * FROM card WHERE scryfall_id=ANY($1::varchar[])), picks AS (SELECT DISTINCT ON(c.oracle_id) c.* FROM card c WHERE c.oracle_id IN (SELECT oracle_id FROM sources) AND `+usableTokenImage+` ORDER BY c.oracle_id,random()) SELECT jsonb_build_object('relation',s.scryfall_id,'card',CASE WHEN p.id IS NOT NULL THEN to_jsonb(p) ELSE to_jsonb(s) END) FROM sources s LEFT JOIN picks p ON p.oracle_id=s.oracle_id WHERE p.id IS NOT NULL OR `+usableTokenImageForSource, ids)
	if err != nil {
		return nil, nil, err
	}
	raw := []map[string]any{}
	byRelation := map[string]map[string]any{}
	for _, t := range tokens {
		c := t["card"].(map[string]any)
		raw = append(raw, c)
		byRelation[t["relation"].(string)] = c
	}
	localized, err := s.localizedDeckCards(ctx, raw, lang)
	if err != nil {
		return nil, nil, err
	}
	type candidates struct {
		resolved, missing []any
		seen              map[string]bool
	}
	groups := map[string]*candidates{}
	order := []string{}
	for _, r := range rows {
		source := r["source"].(string)
		g := groups[source]
		if g == nil {
			g = &candidates{seen: map[string]bool{}}
			groups[source] = g
			order = append(order, source)
		}
		tid, _ := r["relation"].(string)
		if tid == "" {
			continue
		}
		entry := map[string]any{"sourceCard": project(r, "source:scryfallId name section")}
		identity := "unresolved:" + tid
		if c := byRelation[tid]; c != nil {
			identity = "scryfall:" + tid
			if o, ok := c["oracle_id"].(string); ok && o != "" {
				identity = "oracle:" + o
			}
			entry["token"] = localized[c["scryfall_id"].(string)]
			entry["resolved"] = true
		} else {
			entry["token"] = project(r, "relation:scryfallId tokenName:name uri")
			entry["resolved"] = false
		}
		if g.seen[identity] {
			continue
		}
		g.seen[identity] = true
		if entry["resolved"] == true {
			g.resolved = append(g.resolved, entry)
		} else {
			g.missing = append(g.missing, entry)
		}
	}
	sourceNames := map[string]string{}
	if lang != "" && lang != "en" {
		sourceNames, err = localizedDisplayNames(ctx, s.db, order, lang)
		if err != nil {
			return nil, nil, err
		}
	}
	for _, source := range order {
		g := groups[source]
		if name := sourceNames[source]; name != "" && lang != "en" {
			for _, list := range [][]any{g.resolved, g.missing} {
				for _, item := range list {
					analysisMap(analysisMap(item)["sourceCard"])["name"] = name
				}
			}
		}
		if editor {
			data = append(data, g.resolved...)
			unresolved = append(unresolved, g.missing...)
			continue
		}
		if len(g.resolved) > 0 {
			data = append(data, g.resolved[rand.Intn(len(g.resolved))])
		} else if len(g.missing) > 0 {
			unresolved = append(unresolved, g.missing[rand.Intn(len(g.missing))])
		}
	}
	return data, unresolved, nil
}

const usableTokenImage = `(EXISTS(SELECT 1 FROM (VALUES ('normal'),('large'),('png'),('small')) f(k) WHERE jsonb_typeof(c.image_uris::jsonb->k)='string' AND c.image_uris::jsonb->>k<>'') OR EXISTS(SELECT 1 FROM jsonb_array_elements(CASE jsonb_typeof(c.card_faces::jsonb) WHEN 'array' THEN c.card_faces::jsonb WHEN 'object' THEN jsonb_path_query_array(c.card_faces::jsonb,'$.*') ELSE '[]'::jsonb END) f WHERE jsonb_typeof(f->'image_uris') IN ('array','object') AND f->'image_uris' NOT IN ('[]'::jsonb,'{}'::jsonb)))`

var usableTokenImageForSource = strings.ReplaceAll(usableTokenImage, "c.", "s.")

func hashJSON(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (s service) deckEditorTokens(ctx context.Context, w http.ResponseWriter, id, lang string) bool {
	dh, err := analysisDeckHash(ctx, s.db, id, map[string]any{})
	if err != nil {
		return false
	}
	tv, err := deckTokenDataVersion(ctx, s.db, id)
	if err != nil {
		return false
	}
	const pv = "deck_editor_tokens_v5"
	if lang == "" {
		lang = "en"
	}
	snap, err := readObject(ctx, s.db, `SELECT to_jsonb(t) FROM deck_editor_token_snapshot t WHERE deck_id=$1 AND card_language=$2`, id, lang)
	if err != nil && err != pgx.ErrNoRows {
		return false
	}
	reason := "missing"
	var result map[string]any
	if snap != nil {
		switch {
		case snap["deck_hash"] != dh:
			reason = "deck_hash_changed"
		case snap["payload_version"] != pv:
			reason = "payload_version_changed"
		case snap["token_data_version"] != tv:
			reason = "token_data_changed"
		default:
			reason = "fresh"
			result, _ = snap["result_json"].(map[string]any)
		}
	}
	if reason != "fresh" || result == nil {
		data, missing, err := s.resolveDeckTokens(ctx, id, lang, true)
		if err != nil {
			return false
		}
		refs := map[string]any{}
		entries := []any{}
		for _, v := range data {
			e := v.(map[string]any)
			t := e["token"].(map[string]any)
			ref := "scryfall:" + t["scryfallId"].(string)
			compact := project(t, "id scryfallId name manaCost typeLine power toughness loyalty colorIdentity imageUris layout set collectorNumber lang printedName flavorName")
			compact["oracleText"] = nil
			compact["colors"] = []any{}
			compact["legalities"] = []any{}
			compact["commanderLegal"] = false
			faces := []any{}
			list, _ := t["cardFaces"].([]any)
			for _, f := range list {
				face := project(f.(map[string]any), "name manaCost typeLine power toughness loyalty imageUris")
				face["oracleText"] = nil
				face["colors"] = []any{}
				faces = append(faces, face)
			}
			compact["cardFaces"] = faces
			if _, exists := refs[ref]; !exists {
				refs[ref] = compact
			}
			entries = append(entries, map[string]any{"sourceCard": e["sourceCard"], "tokenRef": ref, "resolved": true})
		}
		var tokens any = refs
		if len(refs) == 0 {
			tokens = []any{}
		}
		result = map[string]any{"deckId": id, "data": entries, "tokens": tokens, "unresolved": missing}
		raw, _ := json.Marshal(result)
		snap, err = readObject(ctx, s.db, `INSERT INTO deck_editor_token_snapshot(id,deck_id,deck_hash,card_language,payload_version,token_data_version,result_json,calculated_at,created_at,updated_at) VALUES(gen_random_uuid()::text,$1,$2,$3,$4,$5,$6::jsonb,now(),now(),now()) ON CONFLICT(deck_id,card_language) DO UPDATE SET deck_hash=excluded.deck_hash,payload_version=excluded.payload_version,token_data_version=excluded.token_data_version,result_json=excluded.result_json,calculated_at=excluded.calculated_at,updated_at=excluded.updated_at RETURNING to_jsonb(deck_editor_token_snapshot)`, id, dh, lang, pv, tv, string(raw))
		if err != nil {
			return false
		}
	}
	result["deckId"] = id
	result["snapshot"] = map[string]any{"hit": reason == "fresh", "reason": reason, "calculatedAt": date(snap["calculated_at"]), "deckHash": dh, "cardLanguage": lang, "payloadVersion": pv, "tokenDataVersion": tv}
	writeJSON(w, 200, result)
	return true
}

func deckTokenDataVersion(ctx context.Context, q queryer, id string) (string, error) {
	var hasLocaleRevision bool
	if err := q.QueryRow(ctx, `SELECT to_regclass('public.card_locale_revision') IS NOT NULL`).Scan(&hasLocaleRevision); err != nil {
		return "", err
	}
	revision := "NULL::text"
	if hasLocaleRevision {
		revision = "(SELECT revision::text FROM card_locale_revision WHERE id=1)"
	}
	rows, err := q.Query(ctx, `SELECT source.scryfall_id,source.updated_at::text,`+revision+`,r.token_scryfall_id,r.updated_at::text,t.updated_at::text FROM deck_card dc JOIN card source ON source.id=dc.card_id LEFT JOIN card_token_relation r ON r.source_scryfall_id=source.scryfall_id OR r.source_oracle_id=source.oracle_id LEFT JOIN card t ON t.scryfall_id=r.token_scryfall_id WHERE dc.deck_id=$1 ORDER BY source.scryfall_id,r.token_scryfall_id`, id)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	type versionItem struct {
		Source          string  `json:"source_scryfall_id"`
		SourceUpdated   *string `json:"source_updated_at"`
		LocaleRevision  *string `json:"locale_revision"`
		Token           *string `json:"token_scryfall_id"`
		RelationUpdated *string `json:"relation_updated_at"`
		TokenUpdated    *string `json:"token_updated_at"`
	}
	versions := []versionItem{}
	for rows.Next() {
		var v versionItem
		if err = rows.Scan(&v.Source, &v.SourceUpdated, &v.LocaleRevision, &v.Token, &v.RelationUpdated, &v.TokenUpdated); err != nil {
			return "", err
		}
		versions = append(versions, v)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	return hashJSON(versions), nil
}
