package main

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const playableDerivedSQL = playableSQL + ` AND EXISTS(SELECT 1 FROM jsonb_each_text(coalesce(c.legalities::jsonb,'{}'::jsonb)) l WHERE l.key<>'alchemy' AND l.value='legal')`

func rebuildEntries(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `DELETE FROM card_search_entry`); err != nil {
		return err
	}
	langs := []string{}
	for l := range languageLabels {
		langs = append(langs, l)
	}
	sort.Strings(langs)
	for _, lang := range langs {
		_, err := tx.Exec(ctx, `INSERT INTO card_search_entry(lang,dedupe_key,card_id,name,sort_name,normalized_name,mana_value,rarity,set_code,set_name,legal_standard,legal_pioneer,legal_modern,legal_legacy,legal_vintage,legal_commander,legal_brawl,legal_pauper,updated_at) SELECT $1,dedupe_key,id,display_name,sort_name,normalized_name,mana_value,rarity,set_code,set_name,legal_standard,legal_pioneer,legal_modern,legal_legacy,legal_vintage,legal_commander,legal_brawl,legal_pauper,now() FROM (SELECT c.id,md5(c.normalized_name||'|'||lower(coalesce(c.type_line,''))||'|'||lower(coalesce(c.mana_cost,''))) dedupe_key,coalesce(nullif(c.printed_name,''),c.name) display_name,lower(immutable_unaccent(coalesce(nullif(c.printed_name,''),c.name))) sort_name,c.normalized_name,c.mana_value,c.rarity,lower(c.set_code) set_code,c.set_name,coalesce(c.legalities::jsonb->>'standard'='legal',false) legal_standard,coalesce(c.legalities::jsonb->>'pioneer'='legal',false) legal_pioneer,coalesce(c.legalities::jsonb->>'modern'='legal',false) legal_modern,coalesce(c.legalities::jsonb->>'legacy'='legal',false) legal_legacy,coalesce(c.legalities::jsonb->>'vintage'='legal',false) legal_vintage,coalesce(c.legalities::jsonb->>'commander'='legal',false) legal_commander,coalesce(c.legalities::jsonb->>'brawl'='legal',false) legal_brawl,coalesce(c.legalities::jsonb->>'pauper'='legal',false) legal_pauper,row_number() OVER(PARTITION BY c.normalized_name,lower(coalesce(c.type_line,'')),lower(coalesce(c.mana_cost,'')) ORDER BY CASE WHEN c.lang=$1 THEN 0 WHEN c.lang='en' THEN 1 WHEN c.lang='ph' THEN 2 WHEN c.lang='la' THEN 3 WHEN c.lang='qya' THEN 4 WHEN c.lang='grc' THEN 5 WHEN c.lang='he' THEN 6 WHEN c.lang='sa' THEN 7 WHEN c.lang='ar' THEN 8 WHEN c.lang IS NULL THEN 10 ELSE 9 END,c.scryfall_id,c.name) rn FROM card c WHERE `+playableDerivedSQL+`) ranked WHERE rn=1`, lang)
		if err != nil {
			return err
		}
		fmt.Printf("Rebuilt search entries: %s\n", lang)
	}
	return nil
}

type optionKey struct{ kind, code, lang string }
type derivedOption struct {
	label string
	order int
	count any
}

var typeCodes = strings.Fields("creature instant sorcery artifact enchantment planeswalker battle land")
var typeTranslations = map[string][]string{"en": strings.Split("Creature|Instant|Sorcery|Artifact|Enchantment|Planeswalker|Battle|Land", "|"), "es": strings.Split("Criatura|Instantaneo|Conjuro|Artefacto|Encantamiento|Planeswalker|Batalla|Tierra", "|"), "fr": strings.Split("Creature|Ephemere|Rituel|Artefact|Enchantement|Planeswalker|Bataille|Terrain", "|"), "de": strings.Split("Kreatur|Spontanzauber|Hexerei|Artefakt|Verzauberung|Planeswalker|Schlacht|Land", "|"), "it": strings.Split("Creatura|Istantaneo|Stregoneria|Artefatto|Incantesimo|Planeswalker|Battaglia|Terra", "|"), "pt": strings.Split("Criatura|Magica Instantanea|Feitico|Artefato|Encantamento|Planeswalker|Batalha|Terreno", "|")}
var rarityTranslations = map[string][]string{"en": {"Mythic", "Rare", "Uncommon", "Common"}, "es": {"Mitica", "Rara", "Infrecuente", "Comun"}, "fr": {"Mythique", "Rare", "Peu commune", "Commune"}, "de": {"Mythisch", "Selten", "Nicht ganz so haufig", "Haufig"}, "it": {"Mitica", "Rara", "Non comune", "Comune"}, "pt": {"Mitica", "Rara", "Incomum", "Comum"}}
var subtypeOverrides = map[string][]string{"beast": {"Beast", "Bestia", "bête", "Bestia", "Besta"}, "cat": {"Cat", "Felino", "chat", "Felino", "Felino"}, "dragon": {"Dragon", "Dragon", "dragon", "Drago", "Dragao"}, "elf": {"Elf", "Elfo", "elfe", "Elfo", "Elfo"}, "human": {"Human", "Humano", "humain", "Umano", "Humano"}, "soldier": {"Soldier", "Soldado", "soldat", "Soldato", "Soldado"}, "warrior": {"Warrior", "Guerrero", "guerrier", "Guerriero", "Guerreiro"}, "wizard": {"Wizard", "Mago", "sorcier", "Mago", "Mago"}, "zombie": {"Zombie", "Zombie", "zombie", "Zombie", "Zumbi"}}
var faceSplit = regexp.MustCompile(`\s+//\s+`)
var typeSplit = regexp.MustCompile(`\s+(?:-|—)\s+`)
var subtypeSplit = regexp.MustCompile(`[\s/／]+`)

func splitLine(v string) (string, string) {
	parts := typeSplit.Split(v, 2)
	if len(parts) == 1 {
		return strings.TrimSpace(parts[0]), ""
	}
	return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
}
func subtypeWords(v string) []string {
	out := []string{}
	for _, p := range subtypeSplit.Split(strings.TrimSpace(v), -1) {
		p = strings.Trim(p, " \t\n\r\x00\x0b,.;:?!\"'")
		if p != "" && !member(strings.ToLower(p), "and|y|e|et|und") {
			out = append(out, p)
		}
	}
	return out
}
func rebuildOptions(ctx context.Context, tx pgx.Tx) error {
	options := map[optionKey]derivedOption{}
	priority := map[optionKey]int{}
	set := func(kind, code, lang, label string, order int) {
		code = strings.ToLower(strings.TrimSpace(code))
		lang = strings.ToLower(strings.TrimSpace(lang))
		if lang == "" {
			lang = "en"
		}
		label = strings.Join(strings.Fields(label), " ")
		if code != "" && label != "" {
			options[optionKey{kind, code, lang}] = derivedOption{label, order, nil}
		}
	}
	for lang, labels := range typeTranslations {
		for i, code := range typeCodes {
			set("type", code, lang, labels[i], i)
		}
	}
	for lang, labels := range rarityTranslations {
		for i, code := range strings.Fields("mythic rare uncommon common") {
			set("rarity", code, lang, labels[i], i)
		}
	}
	for i, code := range strings.Fields("standard pioneer modern legacy vintage commander brawl pauper") {
		set("format", code, "en", strings.ToUpper(code[:1])+code[1:], i)
	}
	rows, err := tx.Query(ctx, `WITH english_type_lines AS (SELECT DISTINCT ON(normalized_name) normalized_name,default_type_line FROM card_print WHERE default_lang='en' AND default_type_line IS NOT NULL AND default_type_line<>'' ORDER BY normalized_name,scryfall_id) SELECT DISTINCT coalesce(e.default_type_line,p.default_type_line,c.type_line),coalesce(l.type_line,c.type_line),coalesce(l.lang,c.lang,'en') FROM card c LEFT JOIN card_print p ON p.scryfall_id=c.scryfall_id LEFT JOIN english_type_lines e ON e.normalized_name=coalesce(p.normalized_name,c.normalized_name) LEFT JOIN card_print_locale l ON l.print_scryfall_id=p.scryfall_id WHERE `+playableDerivedSQL)
	if err != nil {
		return err
	}
	for rows.Next() {
		var def, local *string
		var lang string
		if err = rows.Scan(&def, &local, &lang); err != nil {
			rows.Close()
			return err
		}
		if def == nil {
			continue
		}
		defaults := faceSplit.Split(*def, -1)
		locals := faceSplit.Split(valueOr(local, *def), -1)
		for i, face := range defaults {
			localized := face
			if i < len(locals) {
				localized = locals[i]
			}
			base, sub := splitLine(face)
			lb, ls := splitLine(localized)
			lp := strings.Fields(lb)
			for j, token := range strings.Fields(strings.ToLower(base)) {
				for index, code := range typeCodes {
					if token == code {
						if _, static := typeTranslations[lang]; !static {
							label := typeTranslations["en"][index]
							if j < len(lp) {
								label = lp[j]
							}
							set("type", code, lang, label, index)
						}
						break
					}
				}
			}
			ds, lsTokens := subtypeWords(sub), subtypeWords(ls)
			for j, token := range ds {
				code := strings.ToLower(token)
				label := token
				p := 1
				if len(ds) == 1 && len(lsTokens) == 1 {
					p = 0
				}
				if j < len(lsTokens) {
					label = lsTokens[j]
				}
				for _, candidate := range lsTokens {
					if strings.EqualFold(candidate, code) {
						label = candidate
						p = 0
						break
					}
				}
				key := optionKey{"subtype", code, lang}
				old, exists := options[key]
				prefer := label != token && strings.EqualFold(old.label, token)
				if exists && p >= priority[key] && !prefer {
					continue
				}
				set("subtype", code, lang, label, 0)
				priority[key] = p
				set("subtype", code, "en", token, 0)
				priority[optionKey{"subtype", code, "en"}] = 0
			}
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for code, labels := range subtypeOverrides {
		if _, ok := options[optionKey{"subtype", code, "en"}]; ok {
			for i, lang := range []string{"en", "es", "fr", "it", "pt"} {
				set("subtype", code, lang, labels[i], 0)
			}
		}
	}
	if _, err = tx.Exec(ctx, `DELETE FROM card_search_option; DELETE FROM card_search_set_option`); err != nil {
		return err
	}
	optionRows := [][]any{}
	for key, v := range options {
		if _, ok := options[optionKey{key.kind, key.code, "en"}]; ok {
			optionRows = append(optionRows, []any{key.kind, key.code, key.lang, v.label, v.count, v.order, time.Now().UTC()})
		}
	}
	if _, err = tx.CopyFrom(ctx, pgx.Identifier{"card_search_option"}, []string{"kind", "code", "lang", "label", "card_count", "sort_order", "updated_at"}, pgx.CopyFromRows(optionRows)); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `WITH counts AS (SELECT code,count(*) AS card_count FROM (SELECT DISTINCT lower(c.set_code) code,c.normalized_name,lower(coalesce(c.type_line,'')),lower(coalesce(c.mana_cost,'')) FROM card c WHERE `+playableDerivedSQL+` AND c.set_code IS NOT NULL AND c.set_code<>'') s GROUP BY code), labels AS (SELECT DISTINCT ON (lower(coalesce(p.set_code,c.set_code)),coalesce(l.lang,c.lang,'en')) lower(coalesce(p.set_code,c.set_code)) code,coalesce(l.lang,c.lang,'en') lang,coalesce(nullif(l.set_name,''),nullif(p.default_set_name,''),nullif(c.set_name,'')) label FROM card c LEFT JOIN card_print p ON p.scryfall_id=c.scryfall_id LEFT JOIN card_print_locale l ON l.print_scryfall_id=p.scryfall_id WHERE `+playableDerivedSQL+` AND coalesce(p.set_code,c.set_code) IS NOT NULL AND coalesce(nullif(l.set_name,''),nullif(p.default_set_name,''),nullif(c.set_name,'')) IS NOT NULL ORDER BY lower(coalesce(p.set_code,c.set_code)),coalesce(l.lang,c.lang,'en'),coalesce(nullif(l.set_name,''),nullif(p.default_set_name,''),nullif(c.set_name,''))) INSERT INTO card_search_set_option(code,lang,label,card_count,updated_at) SELECT c.code,l.lang,l.label,c.card_count,now() FROM counts c JOIN labels l ON l.code=c.code UNION ALL SELECT c.code,'en',upper(c.code),c.card_count,now() FROM counts c WHERE NOT EXISTS(SELECT 1 FROM labels l WHERE l.code=c.code AND l.lang='en')`)
	return err
}
func rebuildCatalog(ctx context.Context, conn interface {
	Begin(context.Context) (pgx.Tx, error)
}, mode string) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if mode == "all" || mode == "options" {
		if err = rebuildOptions(ctx, tx); err != nil {
			return err
		}
	}
	if mode == "all" || mode == "entries" {
		if err = rebuildRulesGlossary(ctx, tx); err != nil {
			return err
		}
		if err = rebuildEntries(ctx, tx); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
