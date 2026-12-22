package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
)

func touchAnalysisVersion(ctx context.Context, tx pgx.Tx, key string) error {
	id, err := deckUUID()
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO deck_analysis_data_version(key,version,updated_at) VALUES($1,$2,now()) ON CONFLICT(key) DO UPDATE SET version=excluded.version,updated_at=now()`, key, id)
	return err
}

func seedAnalysisRules(ctx context.Context, tx pgx.Tx) error {
	rules := []struct{ archetype, metric, min, max, severity string }{
		{"", "lands", "34", "38", "warning"}, {"", "ramp", "8", "", "warning"}, {"", "draw", "8", "", "warning"}, {"", "spot_removal", "6", "", "warning"}, {"", "board_wipe", "2", "", "warning"}, {"", "protection", "2", "", "warning"}, {"", "wincon", "2", "", "warning"}, {"", "graveyard_hate", "1", "", "info"}, {"", "tutor", "0", "", "info"},
		{"voltron", "protection", "5", "", "warning"}, {"voltron", "combat_finisher", "2", "", "warning"}, {"combo", "tutor", "4", "", "warning"}, {"combo", "protection", "3", "", "warning"}, {"control", "interaction_total", "10", "", "warning"}, {"control", "board_wipe", "3", "", "warning"}, {"aristocrats", "sacrifice_outlet", "4", "", "warning"}, {"aristocrats", "payoff", "4", "", "warning"}, {"aristocrats", "token_maker", "4", "", "info"}, {"reanimator", "reanimation", "5", "", "warning"}, {"reanimator", "graveyard_targets", "6", "", "warning"}, {"reanimator", "discard_outlets", "3", "", "warning"}, {"tokens", "token_maker", "8", "", "warning"}, {"tokens", "payoff", "3", "", "warning"}, {"spellslinger", "instant_sorcery_density", "20", "", "warning"}, {"spellslinger", "cost_reducer", "2", "", "info"}, {"stax", "stax", "5", "", "warning"}, {"stax", "protection", "3", "", "info"}}
	var changed int64
	for _, r := range rules {
		id, err := deckUUID()
		if err != nil {
			return err
		}
		scope := r.archetype
		if scope == "" {
			scope = "generic"
		}
		tag, err := tx.Exec(ctx, `INSERT INTO analysis_rule(id,format,archetype,power_band,metric,min_recommended,max_recommended,severity,message_key,active,updated_at) VALUES($1,'commander',nullif($2,''),NULL,$3,nullif($4,'')::numeric,nullif($5,'')::numeric,$6,$7,true,now()) ON CONFLICT(format,(coalesce(archetype,'')),(coalesce(power_band,'')),metric,message_key) DO UPDATE SET min_recommended=excluded.min_recommended,max_recommended=excluded.max_recommended,severity=excluded.severity,active=true,updated_at=now() WHERE (analysis_rule.min_recommended,analysis_rule.max_recommended,analysis_rule.severity,analysis_rule.active) IS DISTINCT FROM (excluded.min_recommended,excluded.max_recommended,excluded.severity,excluded.active)`, id, r.archetype, r.metric, r.min, r.max, r.severity, "deck_analysis.commander."+scope+"."+r.metric)
		if err != nil {
			return err
		}
		changed += tag.RowsAffected()
	}
	if changed > 0 {
		return touchAnalysisVersion(ctx, tx, "rules")
	}
	return nil
}

var oracleTypeWords = regexp.MustCompile(`[A-Za-z]+`)

func oracleProfile(row map[string]any) map[string]any {
	p := project(row, "oracle_id scryfall_id:default_scryfall_id name normalized_name mana_cost mana_value type_line oracle_text colors color_identity produced_mana keywords layout card_faces power toughness loyalty defense edhrec_rank is_game_changer")
	for _, k := range strings.Fields("mana_cost type_line oracle_text layout power toughness loyalty defense") {
		v := strings.TrimSpace(deckString(p[k]))
		if v == "" {
			p[k] = nil
		} else {
			p[k] = v
		}
	}
	for _, k := range strings.Fields("colors color_identity produced_mana keywords card_faces") {
		p[k] = analysisList(p[k])
	}
	types := map[string]bool{}
	for _, word := range oracleTypeWords.FindAllString(strings.ToLower(deckString(p["type_line"])), -1) {
		types[word] = true
	}
	for _, t := range strings.Fields("land creature artifact enchantment instant sorcery planeswalker battle legendary") {
		p["is_"+t] = types[t]
	}
	legality := analysisPath(row, "legalities", "commander")
	p["commander_legal"] = legality == "legal"
	p["commander_banned"] = legality == "banned"
	ability, _ := importPairAbility(row)
	p["can_be_commander"] = types["legendary"] && types["creature"] || strings.Contains(strings.ToLower(deckString(p["oracle_text"])), "can be your commander") || types["legendary"] && ability != "" || commanderCandidate(row)
	p["is_game_changer"] = row["is_game_changer"] == true
	return p
}

// Table and field names are fixed by callers; JSON values are parameterized.
func upsertAnalysisProfile(ctx context.Context, tx pgx.Tx, table, hashKey string, p map[string]any, fields string) (int64, error) {
	raw, err := phpGameJSON(p)
	if err != nil {
		return 0, err
	}
	hash := sha256.Sum256([]byte(raw))
	p[hashKey] = hex.EncodeToString(hash[:])
	encoded, err := json.Marshal(p)
	if err != nil {
		return 0, err
	}
	columns := append(strings.Fields(fields), hashKey)
	assign := []string{}
	for _, k := range columns {
		if k != columns[0] {
			assign = append(assign, k+"=excluded."+k)
		}
	}
	list := strings.Join(columns, ",")
	tag, err := tx.Exec(ctx, "INSERT INTO "+table+"("+list+",updated_at) SELECT "+list+",now() FROM jsonb_populate_record(NULL::"+table+",$1::jsonb) ON CONFLICT("+columns[0]+") DO UPDATE SET "+strings.Join(assign, ",")+",updated_at=now() WHERE "+table+"."+hashKey+" IS DISTINCT FROM excluded."+hashKey, string(encoded))
	return tag.RowsAffected(), err
}

const oracleFields = "oracle_id default_scryfall_id name normalized_name mana_cost mana_value type_line oracle_text colors color_identity produced_mana keywords layout card_faces power toughness loyalty defense commander_legal commander_banned can_be_commander is_land is_creature is_artifact is_enchantment is_instant is_sorcery is_planeswalker is_battle is_legendary edhrec_rank is_game_changer"

func rebuildOracleProfiles(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM card_oracle_profile p WHERE NOT EXISTS(SELECT 1 FROM card c WHERE c.oracle_id=p.oracle_id)`); err != nil {
		return err
	}
	// Keyset batches keep the transaction bounded in memory and avoid an active cursor during writes.
	cursor := ""
	for {
		rows, err := readObjects(ctx, tx, `SELECT to_jsonb(c) FROM (SELECT DISTINCT ON(oracle_id) * FROM card WHERE oracle_id>$1 ORDER BY oracle_id,(lang='en') DESC,(nullif(btrim(coalesce(oracle_text,'')),'') IS NOT NULL) DESC,commander_legal DESC,scryfall_id LIMIT 500) c ORDER BY oracle_id`, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			if _, err = upsertAnalysisProfile(ctx, tx, "card_oracle_profile", "data_hash", oracleProfile(row), oracleFields); err != nil {
				return err
			}
		}
	}
	return nil
}
func runAnalysisMaintenance(command string, args []string) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('deck-analysis-maintenance',0))`); err != nil {
		return err
	}
	switch command {
	case "semantic-data-rebuild":
		err = rebuildSemanticData(ctx, tx)
	case "semantic-archetypes-rebuild":
		err = rebuildSemanticArchetypes(ctx, tx)
	case "semantic-quality-rebuild":
		err = rebuildSemanticQualities(ctx, tx)
	case "semantic-roles-rebuild":
		err = rebuildSemanticRoles(ctx, tx)
	case "semantic-conditions-flags-rebuild":
		err = rebuildSemanticConditionsAndFlags(ctx, tx)
	case "mana-profile-rebuild":
		err = rebuildDerivedProfiles(ctx, tx, "card_mana_profile", "mana", "", manaProfile)
	case "board-wipe-profile-rebuild":
		err = rebuildDerivedProfiles(ctx, tx, "card_board_wipe_profile", "board_wipe", "analysis_hash", boardWipeProfile)
	case "combo-analysis-profile-rebuild":
		err = rebuildComboAnalysisProfiles(ctx, tx)
	case "analysis-rules-seed":
		err = seedAnalysisRules(ctx, tx)
	case "oracle-profile-rebuild":
		err = rebuildOracleProfiles(ctx, tx)
	case "card-analysis-profile-rebuild":
		err = rebuildAnalysisProfiles(ctx, tx)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const analysisProfileFields = "oracle_id name normalized_name mana_cost mana_value type_line colors color_identity produced_mana keywords commander_legal commander_banned can_be_commander is_land is_creature is_artifact is_enchantment is_instant is_sorcery is_planeswalker is_battle is_legendary edhrec_rank is_game_changer roles subroles role_scores condition_keys archetype_weights power_flags is_fast_mana is_free_interaction is_efficient_tutor is_cedh_staple"

func rebuildAnalysisProfiles(ctx context.Context, tx pgx.Tx) error {
	cursor := ""
	var changed int64
	for {
		rows, err := readObjects(ctx, tx, `SELECT to_jsonb(p)||jsonb_build_object('roles',coalesce(r.roles,'[]'::jsonb),'subroles',coalesce(r.subroles,'[]'::jsonb),'role_scores',coalesce(q.scores,'[]'::jsonb),'condition_keys',coalesce(c.keys,'[]'::jsonb),'archetype_weights',coalesce(a.weights,'[]'::jsonb),'power_flags',coalesce(f.flags,'[]'::jsonb)) FROM (SELECT * FROM card_oracle_profile WHERE oracle_id>$1 ORDER BY oracle_id LIMIT 500) p LEFT JOIN LATERAL (SELECT jsonb_agg(DISTINCT role ORDER BY role) FILTER(WHERE role IS NOT NULL AND role<>'') roles,jsonb_agg(DISTINCT subrole ORDER BY subrole) FILTER(WHERE subrole IS NOT NULL AND subrole<>'') subroles FROM card_role WHERE oracle_id=p.oracle_id AND active) r ON true LEFT JOIN LATERAL (SELECT jsonb_object_agg(role,jsonb_build_object('quality',quality,'speed',speed,'repeatability',repeatability,'mana_efficiency',mana_efficiency,'conditionality',conditionality,'score',score)) scores FROM card_role_quality WHERE oracle_id=p.oracle_id) q ON true LEFT JOIN LATERAL (SELECT jsonb_agg(DISTINCT condition_key ORDER BY condition_key) keys FROM card_condition WHERE oracle_id=p.oracle_id) c ON true LEFT JOIN LATERAL (SELECT jsonb_object_agg(archetype,weight) weights FROM (SELECT archetype,sum(weight) weight FROM card_archetype_signal WHERE oracle_id=p.oracle_id GROUP BY archetype) x) a ON true LEFT JOIN LATERAL (SELECT jsonb_agg(DISTINCT flag ORDER BY flag) flags FROM card_power_flag WHERE oracle_id=p.oracle_id) f ON true ORDER BY p.oracle_id`, cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			p := project(row, analysisProfileFields)
			p["is_fast_mana"] = analysisHas(p["roles"], "fast_mana") || analysisHas(p["power_flags"], "fast_mana")
			for _, flag := range []string{"free_interaction", "efficient_tutor", "cedh_staple"} {
				p["is_"+flag] = analysisHas(p["power_flags"], flag)
			}
			n, err := upsertAnalysisProfile(ctx, tx, "card_analysis_profile", "analysis_hash", p, analysisProfileFields)
			if err != nil {
				return err
			}
			changed += n
		}
	}
	if changed > 0 {
		return touchAnalysisVersion(ctx, tx, "semantic")
	}
	return nil
}

// Rebuild combo-dependent semantic data with one transaction and one consistent input snapshot.
func rebuildSemanticData(ctx context.Context, tx pgx.Tx) error {
	for _, rebuild := range []func(context.Context, pgx.Tx) error{
		rebuildComboAnalysisProfiles,
		rebuildSemanticRoles,
		rebuildSemanticConditionsAndFlags,
		rebuildSemanticQualities,
		rebuildSemanticArchetypes,
		rebuildAnalysisProfiles,
	} {
		if err := rebuild(ctx, tx); err != nil {
			return err
		}
	}
	return nil
}
