package main

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var languageLabels = map[string]string{"en": "Ingles", "fr": "Frances", "de": "Aleman", "it": "Italiano", "es": "Espanol", "ja": "Japones", "zhs": "Chino simplificado", "pt": "Portugues", "ru": "Ruso", "ko": "Coreano", "zht": "Chino tradicional", "nl": "Holandes", "ca": "Catalan"}

type catalogCache struct {
	searches         responseCache
	searchMatches    responseCache
	searchResults    responseCache
	mu               sync.Mutex
	revision         int64
	coverageRevision int64
	glossaryRevision int64
	glossary         rulesGlossary
	options          map[string]any
	coverage         []languageCoverage
}

func newCatalogCache() *catalogCache {
	return &catalogCache{
		searches:      responseCache{maxEntries: 1024},
		searchResults: responseCache{maxEntries: 1024},
	}
}

type languageCoverage struct {
	Code       string  `json:"code"`
	Label      string  `json:"label"`
	Count      int64   `json:"distinctCardNames"`
	Percentage float64 `json:"percentageOfEnglish"`
}

func catalogMetadataPath(path string) bool {
	return path == "/cards/languages" || path == "/cards/search/options"
}
func optionSortKey(s string) string {
	s = norm.NFD.String(strings.TrimSpace(s))
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return r
	}, s)
	return strings.ToLower(strings.NewReplacer("?", "O", "?", "o", "?", "AE", "?", "ae", "?", "OE", "?", "oe").Replace(s))
}
func (s service) languageCoverage(ctx context.Context) ([]languageCoverage, error) {
	var revision int64
	if err := s.db.QueryRow(ctx, `SELECT revision FROM card_locale_revision WHERE id=1`).Scan(&revision); err != nil {
		return nil, err
	}
	cache := s.catalog
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.coverage != nil && cache.coverageRevision == revision {
		return cache.coverage, nil
	}
	rows, err := s.db.Query(ctx, `SELECT lang, count(coverage_name) FROM (SELECT DISTINCT lang, COALESCE(NULLIF(BTRIM(printed_name),''),BTRIM(name)) AS coverage_name FROM card_print_locale WHERE lang IS NOT NULL AND lang NOT IN ('ph','la','qya','grc','he','sa','ar')) AS names_by_language GROUP BY lang ORDER BY count(coverage_name) DESC,lang ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	data := []languageCoverage{}
	var english int64
	for rows.Next() {
		var v languageCoverage
		if err = rows.Scan(&v.Code, &v.Count); err != nil {
			return nil, err
		}
		v.Label = languageLabels[v.Code]
		if v.Label == "" {
			v.Label = v.Code
		}
		if v.Code == "en" {
			english = v.Count
		}
		data = append(data, v)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	for i := range data {
		if english > 0 {
			data[i].Percentage = math.Round(float64(data[i].Count)/float64(english)*10000) / 100
		}
	}
	cache.coverageRevision = revision
	cache.coverage = data
	return data, nil
}

type searchOption struct {
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	Count   *int64   `json:"cardCount,omitempty"`
}

func (s service) searchOptions(ctx context.Context, lang string) (any, error) {
	var revision int64
	if err := s.db.QueryRow(ctx, `SELECT revision FROM card_search_options_revision WHERE id=1`).Scan(&revision); err != nil {
		return nil, err
	}
	cache := s.catalog
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.revision != revision || cache.options == nil {
		cache.options = map[string]any{}
		cache.revision = revision
	}
	if value, ok := cache.options[lang]; ok {
		return value, nil
	}
	result := map[string]any{}
	for _, kind := range []string{"type", "subtype", "set", "rarity", "format"} {
		sql := `SELECT f.code,COALESCE(l.label,f.label),COALESCE(l.card_count,f.card_count),COALESCE((SELECT json_agg(DISTINCT a.label) FROM card_search_option a WHERE a.kind=f.kind AND a.code=f.code AND a.label<>COALESCE(l.label,f.label)),'[]'::json) FROM card_search_option f LEFT JOIN card_search_option l ON l.kind=f.kind AND l.code=f.code AND l.lang=$1 WHERE f.kind=$2 AND f.lang='en' ORDER BY f.sort_order,COALESCE(l.label,f.label),f.code`
		args := []any{lang, kind}
		if kind == "set" {
			sql = `SELECT f.code,COALESCE(l.label,f.label),f.card_count,COALESCE((SELECT json_agg(DISTINCT a.label) FROM card_search_set_option a WHERE a.code=f.code AND a.label<>COALESCE(l.label,f.label)),'[]'::json) FROM card_search_set_option f LEFT JOIN card_search_set_option l ON l.code=f.code AND l.lang=$1 WHERE f.lang='en' ORDER BY COALESCE(l.label,f.label),f.code`
			args = []any{lang}
		}
		rows, err := s.db.Query(ctx, sql, args...)
		if err != nil {
			return nil, err
		}
		options := []searchOption{}
		for rows.Next() {
			var v searchOption
			var raw []byte
			if err = rows.Scan(&v.Code, &v.Name, &v.Count, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			v.Code = strings.TrimSpace(v.Code)
			v.Name = strings.TrimSpace(v.Name)
			if v.Code == "" || v.Name == "" {
				continue
			}
			var aliases []string
			if err = json.Unmarshal(raw, &aliases); err != nil {
				rows.Close()
				return nil, err
			}
			seen := map[string]bool{}
			for _, alias := range aliases {
				alias = strings.TrimSpace(alias)
				if alias != "" && !seen[alias] {
					seen[alias] = true
					v.Aliases = append(v.Aliases, alias)
				}
			}
			options = append(options, v)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
		if kind == "type" || kind == "subtype" || kind == "set" {
			sort.SliceStable(options, func(i, j int) bool {
				a, b := optionSortKey(options[i].Name), optionSortKey(options[j].Name)
				if a == b {
					return options[i].Code < options[j].Code
				}
				return a < b
			})
		}
		key := kind + "s"
		if kind == "rarity" {
			key = "rarities"
		}
		result[key] = options
	}
	cache.options[lang] = result
	return result, nil
}
func (s service) catalogMetadata(ctx context.Context, w http.ResponseWriter, r *http.Request, id string) bool {
	if r.URL.Path == "/cards/languages" {
		lang := "en"
		if id != "" {
			if err := s.db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, id).Scan(&lang); err != nil {
				return false
			}
			lang = strings.ToLower(strings.TrimSpace(lang))
			if lang == "" {
				lang = "en"
			}
		}
		coverage, err := s.languageCoverage(ctx)
		if err != nil {
			return false
		}
		writeJSON(w, 200, map[string]any{"selectedCardLanguage": lang, "data": coverage})
		return true
	}
	lang := "en"
	if r.URL.Query().Has("lang") {
		lang = strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang")))
		if _, ok := languageLabels[lang]; !ok {
			writeJSON(w, 400, map[string]string{"error": "lang filter is invalid."})
			return true
		}
	}
	options, err := s.searchOptions(ctx, lang)
	if err != nil {
		return false
	}
	writeJSON(w, 200, options)
	return true
}
