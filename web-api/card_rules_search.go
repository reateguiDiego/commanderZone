package main

import (
	"regexp"
	"strings"
)

// Older printings can predate the ability word that appears in current Oracle text.
var localizedAbilityWords = map[string]struct{ lang, oracle string }{
	"aterrizaje": {"es", "landfall"},
}

var rulesLikeEscaper = strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")

func rulesTextCandidates(f *searchFilter, term string, exact bool) string {
	op := " LIKE "
	pattern := "%" + rulesLikeEscaper.Replace(term) + "%"
	if exact {
		op = " ~ "
		pattern = wholeRulesWord(term)
	}
	match := op + f.bind(pattern)
	// Match the card across editions before the language-specific representative is selected.
	branches := []string{
		"SELECT x.normalized_name FROM card x WHERE " + oracleRulesMatch("x", match),
		"SELECT x.normalized_name FROM card_print_locale l JOIN card x ON x.scryfall_id=l.print_scryfall_id WHERE " +
			oracleRulesMatch("l", match),
		"SELECT x.normalized_name FROM card_print_locale l JOIN card x ON x.scryfall_id=l.print_scryfall_id" +
			" WHERE l.printed_text IS NOT NULL AND lower(immutable_unaccent(l.printed_text))" + match,
	}
	if word, ok := localizedAbilityWords[term]; ok {
		branches = append(branches, "SELECT x.normalized_name FROM card x WHERE x.lang="+f.bind(word.lang)+
			" AND "+oracleRulesMatch("x", " ~ "+f.bind(wholeRulesWord(word.oracle))))
	}
	return "(" + strings.Join(branches, " UNION ") + ")"
}

func wholeRulesWord(term string) string {
	return "(^|[^[:alnum:]_])" + strings.ReplaceAll(regexp.QuoteMeta(term), " ", "[[:space:]]+") + "([^[:alnum:]_]|$)"
}

// Use the existing trigram index for candidates, then check only rules fields.
// Face names, types and image URLs also occur in the serialized face JSON.
func oracleRulesMatch(alias, match string) string {
	text := "coalesce(" + alias + ".oracle_text,'')"
	faces := alias + ".card_faces"
	return "lower(immutable_unaccent(" + text + "||' '||coalesce(" + faces + "::text,'')))" + match +
		" AND (lower(immutable_unaccent(" + text + "))" + match +
		" OR EXISTS (SELECT 1 FROM json_array_elements(CASE WHEN json_typeof(" + faces + ")='array' THEN " + faces + " ELSE '[]'::json END) face" +
		" WHERE lower(immutable_unaccent(coalesce(face->>'oracle_text',face->>'oracleText','')))" + match +
		" OR lower(immutable_unaccent(coalesce(face->>'printed_text',face->>'printedText','')))" + match + "))"
}
