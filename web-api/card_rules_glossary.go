package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"
)

//go:embed card_rules_keywords.tsv
var keywordTable string

type glossaryEntry struct {
	Term   string `json:"term"`
	Lang   string `json:"lang"`
	Label  string `json:"label"`
	Oracle string `json:"oracle_term"`
	Source string `json:"source"`
}

func glossarySeed() []glossaryEntry {
	rows := strings.Split(strings.TrimSpace(keywordTable), "\n")
	langs := strings.Split(rows[0], "\t")
	var entries []glossaryEntry
	for _, row := range rows[1:] {
		columns := strings.Split(row, "\t")
		for i, lang := range langs {
			if columns[i] == "-" {
				continue
			}
			for _, label := range strings.Split(columns[i], ";") {
				entries = append(entries, glossaryEntry{foldSearch(label), lang, label, columns[0], "glossary"})
			}
		}
	}
	return entries
}

// The refresh shares the catalog transaction. Preserve manual overrides and
// only import canonical labels from Scryfall, which supplies no translations for keywords.
func rebuildRulesGlossary(ctx context.Context, tx pgx.Tx) error {
	entries := glossarySeed()
	rows, err := tx.Query(ctx, `SELECT DISTINCT keyword FROM card c
		CROSS JOIN LATERAL json_array_elements_text(c.keywords) AS keyword
		WHERE c.lang='en' AND keyword<>'' ORDER BY keyword`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var label string
		if err = rows.Scan(&label); err != nil {
			return err
		}
		if term := foldSearch(label); term != "" {
			entries = append(entries, glossaryEntry{term, "en", label, term, "catalog"})
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, "DELETE FROM card_rules_glossary WHERE source <> 'manual'"); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO card_rules_glossary(term,lang,label,oracle_term,source)
		SELECT term,lang,label,oracle_term,source FROM jsonb_to_recordset($1::jsonb)
			AS e(term text,lang text,label text,oracle_term text,source text)
		ORDER BY source DESC ON CONFLICT (term,lang) DO NOTHING`, raw)
	return err
}

type rulesGlossary map[string]map[string]string

func readRulesGlossary(ctx context.Context, db queryer) (rulesGlossary, error) {
	rows, err := db.Query(ctx, "SELECT term,lang,oracle_term FROM card_rules_glossary")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	words := rulesGlossary{}
	for rows.Next() {
		var term, lang, oracle string
		if err = rows.Scan(&term, &lang, &oracle); err != nil {
			return nil, err
		}
		if words[term] == nil {
			words[term] = map[string]string{}
		}
		words[term][lang] = oracle
	}
	return words, rows.Err()
}

func (s service) rulesGlossary(ctx context.Context, revision int64) (rulesGlossary, error) {
	if s.catalog == nil {
		return readRulesGlossary(ctx, s.db)
	}
	cache := s.catalog
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.glossary != nil && cache.glossaryRevision == revision {
		return cache.glossary, nil
	}
	words, err := readRulesGlossary(ctx, s.db)
	if err == nil {
		cache.glossary, cache.glossaryRevision = words, revision
	}
	return words, err
}
