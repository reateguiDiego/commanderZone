package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"strings"
	"sync"
)

func deckAnalysisRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return method == "GET" && len(p) >= 3 && p[0] == "decks" && p[2] == "analysis" && (len(p) == 3 || len(p) == 4 && p[3] == "advanced")
}
func analysisDeckHash(ctx context.Context, q queryer, id string, options map[string]any) (string, error) {
	type item struct {
		CardID   string  `json:"cardId"`
		OracleID *string `json:"oracleId"`
		Quantity int     `json:"quantity"`
		Section  string  `json:"section"`
		Status   string  `json:"status"`
	}
	sections := []string{"main", "commander"}
	if options["includeSideboard"] == true {
		sections = append(sections, "sideboard")
	}
	if options["includeMaybeboard"] == true {
		sections = append(sections, "maybeboard")
	}
	rows, err := q.Query(ctx, `SELECT coalesce(nullif(btrim(c.id),''),'missing'),nullif(btrim(c.oracle_id),''),greatest(1,dc.quantity),dc.section,CASE WHEN nullif(btrim(c.oracle_id),'') IS NULL THEN 'unmatched' ELSE 'matched' END FROM deck_card dc LEFT JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section=ANY($2::varchar[]) ORDER BY 4,5,2 NULLS FIRST,1,3`, id, sections)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	items := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.CardID, &v.OracleID, &v.Quantity, &v.Section, &v.Status); err != nil {
			return "", err
		}
		items = append(items, v)
	}
	if err = rows.Err(); err != nil {
		return "", err
	}
	return hashJSON(items), nil
}
func analysisOptions(r *http.Request) map[string]any {
	q := r.URL.Query()
	if q.Get("view") == "bracket" || q.Get("fields") == "bracket" {
		return map[string]any{"view": "bracket"}
	}
	boolOption := func(key string, fallback bool) bool {
		v := q.Get(key)
		if v == "" {
			return fallback
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "on", "yes":
			return true
		}
		return false
	}
	curve := q.Get("curvePlayabilityMode")
	if curve != "draw" {
		curve = "play"
	}
	mana := q.Get("manaSourcesMode")
	if mana != "landsAndRamp" {
		mana = "landsOnly"
	}
	return map[string]any{"includeCommanderInAnalysis": boolOption("includeCommanderInAnalysis", true), "includeSideboard": boolOption("includeSideboard", false), "includeMaybeboard": boolOption("includeMaybeboard", false), "curvePlayabilityMode": curve, "manaSourcesMode": mana}
}
func analysisVersions(ctx context.Context, q queryer) (map[string]string, error) {
	rows, err := q.Query(ctx, `SELECT key,version FROM deck_analysis_data_version`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	versions := map[string]string{"semantic": "initial", "mana": "initial", "combo": "initial", "rules": "initial", "board_wipe": "initial"}
	for rows.Next() {
		var k, v string
		if err = rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if strings.TrimSpace(v) != "" {
			versions[k] = v
		}
	}
	if versions["board_wipe"] != "initial" {
		versions["semantic"] += "|board_wipe:" + versions["board_wipe"]
	}
	return versions, rows.Err()
}
func (s service) analysisRead(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) bool {
	parts := strings.Split(r.URL.Path, "/")
	id := parts[2]
	advanced := len(parts) == 5
	var exists bool
	var lang string
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck WHERE id=$1 AND owner_id=$2),card_language FROM app_user WHERE id=$2`, id, owner).Scan(&exists, &lang); err != nil {
		return false
	}
	if !exists {
		writeJSON(w, 404, map[string]string{"error": "Deck not found."})
		return true
	}
	return s.analysisForDeck(ctx, w, r, id, lang, advanced, owner)
}

// The process-local guard spans the calculation without reserving a connection.
// The save transaction also checks for results produced by another instance.
var advancedCalculations sync.Map

func analysisInputs(hash string, versions map[string]string) map[string]any {
	return map[string]any{
		"deck_hash": hash, "semantic_data_version": versions["semantic"],
		"mana_data_version": versions["mana"], "combo_data_version": versions["combo"],
		"rules_version": versions["rules"],
	}
}

func matchingAnalysis(snapshot, fields map[string]any) map[string]any {
	for field, value := range fields {
		if snapshot[field] != value {
			return nil
		}
	}
	result, _ := snapshot["result_json"].(map[string]any)
	return result
}

// Use READ COMMITTED so the checks see edits committed while waiting for locks.
// Deck writers lock the parent row. The version table lock also covers the
// first insertion of an optional version such as board_wipe.
func lockAdvancedInputs(ctx context.Context, tx pgx.Tx, id, owner string, fields map[string]any) (bool, error) {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT CASE WHEN $2='' THEN visibility='public' AND is_valid ELSE owner_id=$2 END
		FROM deck WHERE id=$1 FOR UPDATE`, id, owner).Scan(&allowed)
	if err != nil || !allowed {
		return false, err
	}
	if _, err = tx.Exec(ctx, "LOCK TABLE deck_analysis_data_version IN SHARE MODE"); err != nil {
		return false, err
	}
	hash, err := analysisDeckHash(ctx, tx, id, nil)
	if err != nil {
		return false, err
	}
	versions, err := analysisVersions(ctx, tx)
	if err != nil {
		return false, err
	}
	for field, value := range analysisInputs(hash, versions) {
		if fields[field] != value {
			return false, nil
		}
	}
	return true, nil
}

func (s service) analysisForDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, id, lang string, advanced bool, owner string) bool {
	public := owner == ""
	options := analysisOptions(r)
	if advanced {
		options = map[string]any{}
	}
	// Read context and result in one consistent database snapshot.
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return false
	}
	defer tx.Rollback(context.Background())
	if public || advanced {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM deck WHERE id=$1 AND
			CASE WHEN $2='' THEN visibility='public' AND is_valid ELSE owner_id=$2 END)`, id, owner).Scan(&exists); err != nil {
			return false
		}
		if !exists {
			writeJSON(w, 404, map[string]string{"error": "Deck not found."})
			return true
		}
	}
	dh, err := analysisDeckHash(ctx, tx, id, options)
	if err != nil {
		return false
	}
	versions, err := analysisVersions(ctx, tx)
	if err != nil {
		return false
	}
	fields := analysisInputs(dh, versions)
	var snapshot map[string]any
	if advanced {
		const analyzer = "advanced-v1.22.0"
		const monte = "monte-carlo-v3"
		seed := sha256.Sum256([]byte(dh + "|" + analyzer + "|" + monte))
		fields["analyzer_version"] = analyzer
		fields["monte_carlo_version"] = monte
		fields["monte_carlo_runs"] = float64(10000)
		fields["monte_carlo_seed"] = hex.EncodeToString(seed[:])
		snapshot, err = readObject(ctx, tx, `SELECT to_jsonb(s) FROM deck_advanced_analysis_snapshot s WHERE deck_id=$1`, id)
	} else {
		oh := hashJSON(options)
		fields["options_hash"] = oh
		fields["analyzer_version"] = "basic_deck_analysis_v2"
		snapshot, err = readObject(ctx, tx, `SELECT to_jsonb(s) FROM deck_analysis_snapshot s WHERE deck_id=$1 AND options_hash=$2`, id, oh)
	}
	if err != nil && err != pgx.ErrNoRows {
		return false
	}
	result := matchingAnalysis(snapshot, fields)
	if result == nil && !advanced {
		signals, e := calculateBracketAnalysis(ctx, tx, id)
		if e != nil {
			return false
		}
		result = map[string]any{"bracket": classifyBracket(signals)}
		if options["view"] != "bracket" {
			result, e = basicStats(ctx, tx, id, options)
			if e != nil {
				return false
			}
			result["bracket"] = classifyBracket(signals)
			result["bracketSignals"] = signals
		}
		if err = tx.Commit(ctx); err != nil {
			return false
		}
		return s.saveBasicAnalysis(ctx, w, id, options, fields, result, snapshot, public)
	}
	reason := "fresh"
	if result == nil && advanced {
		if _, running := advancedCalculations.LoadOrStore(id, struct{}{}); running {
			return false
		}
		defer advancedCalculations.Delete(id)
		calculate, err := prepareAdvancedAnalysis(ctx, tx, id, fields)
		if err != nil {
			return false
		}
		if err = tx.Commit(ctx); err != nil {
			return false
		}
		result, err = calculate()
		if err != nil {
			return false
		}
		raw, e := json.Marshal(result)
		if e != nil {
			return false
		}
		uuid, e := deckUUID()
		if e != nil {
			return false
		}
		tx, err = s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
		if err != nil {
			return false
		}
		defer tx.Rollback(context.Background())
		valid, err := lockAdvancedInputs(ctx, tx, id, owner, fields)
		if err != nil || !valid {
			return false
		}
		snapshot, err = readObject(ctx, tx, `SELECT to_jsonb(s) FROM deck_advanced_analysis_snapshot s WHERE deck_id=$1`, id)
		if err != nil && err != pgx.ErrNoRows {
			return false
		}
		if current := matchingAnalysis(snapshot, fields); current != nil {
			result = current
		} else {
			reason = advancedSnapshotReason(snapshot, fields)
			snapshot, err = readObject(ctx, tx, `INSERT INTO deck_advanced_analysis_snapshot(id,deck_id,deck_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,monte_carlo_version,monte_carlo_runs,monte_carlo_seed,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::jsonb,now(),now(),now()) ON CONFLICT(deck_id) DO UPDATE SET deck_hash=excluded.deck_hash,analyzer_version=excluded.analyzer_version,semantic_data_version=excluded.semantic_data_version,mana_data_version=excluded.mana_data_version,combo_data_version=excluded.combo_data_version,rules_version=excluded.rules_version,monte_carlo_version=excluded.monte_carlo_version,monte_carlo_runs=excluded.monte_carlo_runs,monte_carlo_seed=excluded.monte_carlo_seed,result_json=excluded.result_json,calculated_at=excluded.calculated_at,updated_at=excluded.updated_at RETURNING to_jsonb(deck_advanced_analysis_snapshot)`, uuid, id, dh, fields["analyzer_version"], versions["semantic"], versions["mana"], versions["combo"], versions["rules"], fields["monte_carlo_version"], bracketInt(fields["monte_carlo_runs"]), fields["monte_carlo_seed"], string(raw))
			if err != nil {
				return false
			}
		}
	}
	if result == nil {
		return false
	}
	result["snapshot"] = map[string]any{"hit": reason == "fresh", "reason": reason, "calculatedAt": date(snapshot["calculated_at"]), "deckHash": dh, "analyzerVersion": fields["analyzer_version"], "semanticDataVersion": versions["semantic"], "manaDataVersion": versions["mana"], "comboDataVersion": versions["combo"], "rulesVersion": versions["rules"]}
	metadata := result["snapshot"].(map[string]any)
	if advanced {
		metadata["monteCarloVersion"] = fields["monte_carlo_version"]
		metadata["monteCarloRuns"] = fields["monte_carlo_runs"]
		if err = s.localizeAnalysisImages(ctx, tx, result, lang); err != nil {
			return false
		}
	} else {
		metadata["optionsHash"] = fields["options_hash"]
	}
	if err = tx.Commit(ctx); err != nil {
		return false
	}
	writeJSON(w, 200, result)
	return true
}
func walkAnalysis(v any, visit func(map[string]any)) {
	switch node := v.(type) {
	case map[string]any:
		visit(node)
		for _, child := range node {
			walkAnalysis(child, visit)
		}
	case []any:
		for _, child := range node {
			walkAnalysis(child, visit)
		}
	}
}
func firstAnalysisImage(v any) string {
	images, _ := v.(map[string]any)
	for _, key := range []string{"normal", "large", "small", "png", "border_crop", "art_crop"} {
		if s := strings.TrimSpace(deckString(images[key])); s != "" {
			return s
		}
	}
	return ""
}
func (s service) localizeAnalysisImages(ctx context.Context, q queryer, result map[string]any, lang string) error {
	ids := []string{}
	seen := map[string]bool{}
	walkAnalysis(result, func(node map[string]any) {
		if id, ok := node["scryfallId"].(string); ok && id != "" && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	})
	if len(ids) == 0 {
		return nil
	}
	lang = strings.ToLower(strings.TrimSpace(lang))
	if _, ok := languageLabels[lang]; !ok {
		lang = "en"
	}
	// Image-only localization uses the exact printing and English fallback.
	rows, err := readObjects(ctx, q, `WITH sources AS (SELECT * FROM card WHERE scryfall_id=ANY($1::varchar[])) SELECT jsonb_build_object('id',c.scryfall_id,'payload',COALESCE(l.payload, CASE WHEN p.scryfall_id IS NOT NULL THEN jsonb_build_object('image_uris',p.default_image_uris,'card_faces',p.default_card_faces) ELSE to_jsonb(c) END)) FROM sources c LEFT JOIN card_print p ON p.scryfall_id=c.scryfall_id LEFT JOIN LATERAL (SELECT to_jsonb(cl) payload FROM card_print tp JOIN card_print_locale cl ON cl.print_scryfall_id=tp.scryfall_id WHERE tp.set_code=c.set_code AND tp.collector_number=c.collector_number AND cl.lang IN ($2,'en') AND lower(coalesce(cl.image_status,'')) NOT IN ('missing','placeholder') ORDER BY (cl.lang<>$2),(tp.scryfall_id<>c.scryfall_id),tp.scryfall_id LIMIT 1) l ON true`, ids, lang)
	if err != nil {
		return err
	}
	lookup := map[string]map[string]any{}
	for _, r := range rows {
		lookup[deckString(r["id"])] = localizationPayload(r["payload"].(map[string]any), false)
	}
	walkAnalysis(result, func(node map[string]any) {
		card := lookup[deckString(node["scryfallId"])]
		if card == nil {
			return
		}
		if images, ok := card["imageUris"].(map[string]any); ok && len(images) > 0 {
			node["imageUris"] = images
		}
		localFaces, _ := card["cardFaces"].([]any)
		if len(localFaces) > 0 {
			current, _ := node["cardFaces"].([]any)
			if len(current) == 0 {
				node["cardFaces"] = localFaces
			} else {
				for i, v := range current {
					if i >= len(localFaces) {
						break
					}
					f, ok := v.(map[string]any)
					if !ok {
						continue
					}
					lf := localFaces[i].(map[string]any)
					if images, ok := lf["imageUris"].(map[string]any); ok && len(images) > 0 {
						f["imageUris"] = images
					}
				}
			}
		}
		url := firstAnalysisImage(node["imageUris"])
		if url == "" {
			if faces, ok := node["cardFaces"].([]any); ok {
				for _, v := range faces {
					if f, ok := v.(map[string]any); ok {
						url = firstAnalysisImage(f["imageUris"])
						if url != "" {
							break
						}
					}
				}
			}
		}
		if url == "" {
			url = strings.TrimSpace(deckString(node["imageUrl"]))
		}
		if url == "" {
			node["imageUrl"] = nil
		} else {
			node["imageUrl"] = url
		}
	})
	return nil
}

func (s service) saveBasicAnalysis(ctx context.Context, w http.ResponseWriter, id string, options, fields, result, previous map[string]any, public bool) bool {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(context.Background())
	var deckID string
	if err = tx.QueryRow(ctx, `SELECT id FROM deck WHERE id=$1 FOR SHARE`, id).Scan(&deckID); err != nil {
		return false
	}
	var locked bool
	if err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, "deck-analysis:basic:"+id).Scan(&locked); err != nil || !locked {
		return false
	}
	if public {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deck WHERE id=$1 AND visibility='public' AND is_valid)", id).Scan(&exists); err != nil {
			return false
		}
		if !exists {
			writeJSON(w, 404, map[string]string{"error": "Deck not found."})
			return true
		}
	}
	dh, err := analysisDeckHash(ctx, tx, id, options)
	if err != nil || dh != fields["deck_hash"] {
		return false
	}
	versions, err := analysisVersions(ctx, tx)
	if err != nil {
		return false
	}
	for field, key := range map[string]string{"semantic_data_version": "semantic", "mana_data_version": "mana", "combo_data_version": "combo", "rules_version": "rules"} {
		if fields[field] != versions[key] {
			return false
		}
	}
	if public {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM deck WHERE id=$1 AND visibility='public' AND is_valid)", id).Scan(&exists); err != nil {
			return false
		}
		if !exists {
			writeJSON(w, 404, map[string]string{"error": "Deck not found."})
			return true
		}
	}
	// Another calculator may have finished while the statistics were calculated.
	current, err := readObject(ctx, tx, `SELECT to_jsonb(s) FROM deck_analysis_snapshot s WHERE deck_id=$1 AND options_hash=$2`, id, fields["options_hash"])
	if err != nil && err != pgx.ErrNoRows {
		return false
	}
	hit := current != nil
	for k, v := range fields {
		if current[k] != v {
			hit = false
		}
	}
	reason := "fresh"
	if hit {
		result, _ = current["result_json"].(map[string]any)
		if result == nil {
			return false
		}
	} else {
		reason = "missing"
		if current != nil {
			for _, f := range []struct{ key, reason string }{{"deck_hash", "deck_hash_changed"}, {"options_hash", "options_changed"}, {"analyzer_version", "analyzer_version_changed"}, {"semantic_data_version", "semantic_data_changed"}, {"mana_data_version", "mana_data_changed"}, {"combo_data_version", "combo_data_changed"}, {"rules_version", "rules_changed"}} {
				if current[f.key] != fields[f.key] {
					reason = f.reason
					break
				}
			}
		}
		current, err = persistBasicAnalysis(ctx, tx, id, fields, result)
		if err != nil {
			return false
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return false
	}
	if !hit {
		s.communityCache.invalidateRevision()
	}
	result["snapshot"] = map[string]any{"hit": hit, "reason": reason, "calculatedAt": date(current["calculated_at"]), "deckHash": dh, "optionsHash": fields["options_hash"], "analyzerVersion": fields["analyzer_version"], "semanticDataVersion": versions["semantic"], "manaDataVersion": versions["mana"], "comboDataVersion": versions["combo"], "rulesVersion": versions["rules"]}
	writeJSON(w, 200, result)
	return true
}

func advancedSnapshotReason(snapshot, fields map[string]any) string {
	if snapshot == nil {
		return "missing"
	}
	for _, field := range []struct{ key, reason string }{{"deck_hash", "deck_hash_changed"}, {"analyzer_version", "analyzer_version_changed"}, {"semantic_data_version", "semantic_data_changed"}, {"mana_data_version", "mana_data_changed"}, {"combo_data_version", "combo_data_changed"}, {"rules_version", "rules_changed"}, {"monte_carlo_version", "monte_carlo_version_changed"}, {"monte_carlo_runs", "monte_carlo_runs_changed"}, {"monte_carlo_seed", "monte_carlo_version_changed"}} {
		if snapshot[field.key] != fields[field.key] {
			return field.reason
		}
	}
	return "missing"
}

func persistBasicAnalysis(ctx context.Context, tx pgx.Tx, id string, fields, result map[string]any) (map[string]any, error) {
	raw, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	uuid, err := deckUUID()
	if err != nil {
		return nil, err
	}
	return readObject(ctx, tx, `INSERT INTO deck_analysis_snapshot(id,deck_id,deck_hash,options_hash,analyzer_version,semantic_data_version,mana_data_version,combo_data_version,rules_version,result_json,calculated_at,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,now(),now(),now()) ON CONFLICT(deck_id,options_hash) DO UPDATE SET deck_hash=excluded.deck_hash,analyzer_version=excluded.analyzer_version,semantic_data_version=excluded.semantic_data_version,mana_data_version=excluded.mana_data_version,combo_data_version=excluded.combo_data_version,rules_version=excluded.rules_version,result_json=excluded.result_json,calculated_at=excluded.calculated_at,updated_at=excluded.updated_at RETURNING to_jsonb(deck_analysis_snapshot)`, uuid, id, fields["deck_hash"], fields["options_hash"], fields["analyzer_version"], fields["semantic_data_version"], fields["mana_data_version"], fields["combo_data_version"], fields["rules_version"], string(raw))
}

func calculateAndSaveBracket(ctx context.Context, tx pgx.Tx, id string) (map[string]any, error) {
	var deckID string
	if err := tx.QueryRow(ctx, `SELECT id FROM deck WHERE id=$1 FOR SHARE`, id).Scan(&deckID); err != nil {
		return nil, err
	}
	var locked bool
	err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0))`, "deck-analysis:basic:"+id).Scan(&locked)
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, fmt.Errorf("deck analysis already running")
	}
	options := map[string]any{"view": "bracket"}
	hash, err := analysisDeckHash(ctx, tx, id, options)
	if err != nil {
		return nil, err
	}
	versions, err := analysisVersions(ctx, tx)
	if err != nil {
		return nil, err
	}
	fields := map[string]any{"deck_hash": hash, "options_hash": hashJSON(options), "analyzer_version": "basic_deck_analysis_v2", "semantic_data_version": versions["semantic"], "mana_data_version": versions["mana"], "combo_data_version": versions["combo"], "rules_version": versions["rules"]}
	snapshot, err := readObject(ctx, tx, `SELECT to_jsonb(s) FROM deck_analysis_snapshot s WHERE deck_id=$1 AND options_hash=$2`, id, fields["options_hash"])
	if err != nil && err != pgx.ErrNoRows {
		return nil, err
	}
	if snapshot != nil {
		fresh := true
		for field, expected := range fields {
			if snapshot[field] != expected {
				fresh = false
				break
			}
		}
		if result := analysisMap(analysisPath(snapshot, "result_json", "bracket")); fresh && bracketInt(result["bracket"]) >= 1 && bracketInt(result["bracket"]) <= 5 {
			return result, nil
		}
	}
	signals, err := calculateBracketAnalysis(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	bracket := classifyBracket(signals)
	currentHash, err := analysisDeckHash(ctx, tx, id, options)
	if err != nil {
		return nil, err
	}
	if currentHash != hash {
		return nil, fmt.Errorf("deck changed during analysis")
	}
	currentVersions, err := analysisVersions(ctx, tx)
	if err != nil {
		return nil, err
	}
	for key, version := range versions {
		if currentVersions[key] != version {
			return nil, fmt.Errorf("analysis data changed during analysis")
		}
	}
	_, err = persistBasicAnalysis(ctx, tx, id, fields, map[string]any{"bracket": bracket})
	return bracket, err
}
