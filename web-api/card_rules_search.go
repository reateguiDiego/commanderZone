package main

import (
	"regexp"
	"strings"
	"unicode"
)

var rulesLikeEscaper = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")

func (g rulesGlossary) resolve(term, preferred string) (lang, oracle string) {
	matches := g[term]
	if word := matches[preferred]; word != "" {
		return preferred, word
	}
	if len(matches) == 1 {
		for lang, oracle = range matches {
			return lang, oracle
		}
	}
	// A phrase can contain a keyword without being a keyword itself.
	// Only narrow the language if the evidence is consistent.
	tokens := strings.FieldsFunc(term, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	for i := 0; i < len(tokens); i++ {
		// Prefer a multiword keyword (e.g. "toque mortal") over either token.
		for end := min(i+4, len(tokens)); end > i; end-- {
			candidates := g[strings.Join(tokens[i:end], " ")]
			if len(candidates) != 1 {
				continue
			}
			for code := range candidates {
				if lang != "" && lang != code {
					return preferred, ""
				}
				lang = code
			}
			i = end - 1
			break
		}
	}
	if lang == "" {
		lang = preferred
	}
	return lang, ""
}

func rulesTextCandidates(f *searchFilter, term, preferred string, exact bool, glossary rulesGlossary) string {
	lang, oracle := glossary.resolve(term, preferred)
	if lang == "en" && oracle != "" {
		// Oracle is English across every printing. Keep the requested edition
		// available for face text and cards without an English printing.
		lang = preferred
	}
	recognized := oracle != ""
	op := " LIKE "
	pattern := "%" + rulesLikeEscaper.Replace(term) + "%"
	// A CJK phrase can be adjacent to other letters without a word separator.
	cjk := strings.ContainsFunc(term, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	})
	if (exact || recognized) && !cjk {
		op = " ~ "
		pattern = wholeRulesWord(term)
	}
	if recognized && oracle != term {
		return keywordCandidates(f, lang, oracle, op, pattern, cjk)
	}
	match := op + f.bind(pattern)
	// Search across editions within the requested language and its English fallback.
	cardLanguage, localeLanguage := "", ""
	if lang != "" {
		preferred := f.bind(lang)
		cardLanguage = "(x.lang IN ('en'," + preferred + ") OR x.lang IS NULL) AND "
		localeLanguage = "l.lang IN ('en'," + preferred + ") AND "
	}
	branches := []string{
		"SELECT x.normalized_name FROM card x WHERE " + cardLanguage + oracleRulesMatch("x", match),
		"SELECT x.normalized_name FROM card_print_locale l JOIN card x ON x.scryfall_id=l.print_scryfall_id WHERE " +
			localeLanguage + oracleRulesMatch("l", match),
		"SELECT x.normalized_name FROM card_print_locale l JOIN card x ON x.scryfall_id=l.print_scryfall_id" +
			" WHERE " + localeLanguage + "l.printed_text IS NOT NULL AND lower(immutable_unaccent(l.printed_text))" + match,
	}
	return "(" + strings.Join(branches, " UNION ") + ")"
}

// Oracle covers older editions. The printed branch covers literal mentions
// and only inspects the chosen language, including individually printed faces.
func keywordCandidates(f *searchFilter, lang, oracle, op, pattern string, cjk bool) string {
	edition := lang
	if lang == "ca" || lang == "nl" {
		edition = "en"
	}
	langParam := f.bind(edition)
	oracleMatch := " ~ " + f.bind(wholeRulesWord(oracle))
	canonical := "SELECT x.normalized_name FROM card x WHERE x.lang=" + langParam +
		" AND " + oracleRulesMatch("x", oracleMatch)
	if edition != lang {
		return "(" + canonical + ")"
	}
	match := op + f.bind(pattern)
	printed := "lower(immutable_unaccent(l.printed_text))"
	if cjk {
		// Avoid folding every printed paragraph for short, already normalized glyphs.
		printed = "l.printed_text"
	}
	// Separate the branches so PostgreSQL can use the partial printed-text
	// index instead of scanning all localized paragraphs to inspect faces.
	localized := "SELECT x.normalized_name FROM card_print_locale l JOIN card x ON x.scryfall_id=l.print_scryfall_id" +
		" WHERE l.lang=" + langParam + " AND "
	literal := localized + "l.printed_text IS NOT NULL AND " + printed + match
	faces := localized + oracleRulesMatch("l", match)
	if cjk {
		faces = localized + "CASE WHEN json_typeof(l.card_faces)='array' THEN json_array_length(l.card_faces)>0 ELSE false END" +
			" AND public.card_face_rules_text(l.card_faces)" + match
	}
	return "(" + canonical + " UNION " + literal + " UNION " + faces + ")"
}

func wholeRulesWord(term string) string {
	return "(^|[^[:alnum:]_])" + strings.ReplaceAll(regexp.QuoteMeta(term), " ", "[[:space:]]+") + "([^[:alnum:]_]|$)"
}

// The index uses decoded text. Recheck each field so a phrase cannot span faces
// or combine Oracle text with a translation.
func oracleRulesMatch(alias, match string) string {
	text := "coalesce(" + alias + ".oracle_text,'')"
	faces := alias + ".card_faces"
	return "lower(immutable_unaccent(" + text + "||' '||public.card_face_rules_text(" + faces + ")))" + match +
		" AND (lower(immutable_unaccent(" + text + "))" + match +
		" OR EXISTS (SELECT 1 FROM json_array_elements(CASE WHEN json_typeof(" + faces + ")='array' THEN " + faces + " ELSE '[]'::json END) face" +
		" WHERE lower(immutable_unaccent(coalesce(face->>'oracle_text',face->>'oracleText','')))" + match +
		" OR lower(immutable_unaccent(coalesce(face->>'printed_text',face->>'printedText','')))" + match + "))"
}
