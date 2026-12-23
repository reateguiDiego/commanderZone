package main

import (
	"context"
	"strings"
)

func localizedFaceName(face map[string]any) string {
	for _, key := range []string{"printed_name", "printedName"} {
		if name, ok := trimmedScalar(face[key]).(string); ok {
			return name
		}
	}
	return ""
}

func localizedPrintedName(row map[string]any) string {
	if name, ok := trimmedScalar(row["printed_name"]).(string); ok {
		return name
	}
	faces := analysisList(row["card_faces"])
	if len(faces) < 2 {
		return ""
	}
	names := []string{}
	hasPrinted := false
	for _, item := range faces {
		face := analysisMap(item)
		name := localizedFaceName(face)
		if name != "" {
			hasPrinted = true
		} else if canonical, ok := trimmedScalar(face["name"]).(string); ok {
			name = canonical
		}
		if name != "" {
			names = append(names, name)
		}
	}
	if !hasPrinted {
		return ""
	}
	return strings.Join(names, " // ")
}

// Only the selected candidate's display name is returned. The candidate order
// is identical to the full payload lookup; there is no English fallback here.
const localizedDisplayNamesSQL = `WITH sources AS (
 SELECT scryfall_id,set_code,collector_number,normalized_name FROM card WHERE scryfall_id=ANY($1::varchar[])
), selected AS (
 SELECT c.scryfall_id AS source_id,coalesce(ep.id,el.id,np.id,nl.id) AS candidate_id,
 CASE WHEN ep.id IS NOT NULL THEN ep.status WHEN el.id IS NOT NULL THEN el.status WHEN np.id IS NOT NULL THEN np.status ELSE nl.status END AS image_status
 FROM sources c
 LEFT JOIN LATERAL (SELECT t.scryfall_id id,l.image_status status FROM card_print source JOIN card_print t ON t.set_code=source.set_code AND t.collector_number=source.collector_number JOIN card_print_locale l ON l.print_scryfall_id=t.scryfall_id AND l.lang=$2 WHERE source.scryfall_id=c.scryfall_id ORDER BY (t.scryfall_id<>c.scryfall_id),lower(coalesce(l.image_status,'')) IN ('missing','placeholder'),t.scryfall_id LIMIT 1) ep ON true
 LEFT JOIN LATERAL (SELECT t.scryfall_id id,t.image_status status FROM card t WHERE ep.id IS NULL AND t.set_code=c.set_code AND t.collector_number=c.collector_number AND t.lang=$2 ORDER BY (t.scryfall_id<>c.scryfall_id),lower(coalesce(t.image_status,'')) IN ('missing','placeholder'),t.scryfall_id LIMIT 1) el ON true
 LEFT JOIN LATERAL (SELECT t.scryfall_id id,l.image_status status FROM card_print source JOIN card_print t ON t.normalized_name=source.normalized_name JOIN card_print_locale l ON l.print_scryfall_id=t.scryfall_id AND l.lang=$2 WHERE ep.id IS NULL AND el.id IS NULL AND source.scryfall_id=c.scryfall_id ORDER BY lower(coalesce(l.image_status,'')) IN ('missing','placeholder'),t.set_code,t.collector_number,t.scryfall_id LIMIT 1) np ON true
 LEFT JOIN LATERAL (SELECT t.scryfall_id id,t.image_status status FROM card t WHERE ep.id IS NULL AND el.id IS NULL AND np.id IS NULL AND t.normalized_name=c.normalized_name AND t.lang=$2 ORDER BY lower(coalesce(t.image_status,'')) IN ('missing','placeholder'),t.set_code,t.collector_number,t.scryfall_id LIMIT 1) nl ON true
), names AS (
 SELECT s.source_id,coalesce(l.name,c.name) AS name,
 CASE WHEN l.print_scryfall_id IS NOT NULL THEN l.printed_name ELSE c.printed_name END AS printed_name,
 CASE WHEN l.print_scryfall_id IS NOT NULL THEN l.card_faces::jsonb ELSE c.card_faces::jsonb END AS faces
 FROM selected s LEFT JOIN card_print_locale l ON l.print_scryfall_id=s.candidate_id AND l.lang=$2
 LEFT JOIN card c ON c.scryfall_id=s.candidate_id AND c.lang=$2 AND l.print_scryfall_id IS NULL
 WHERE s.candidate_id IS NOT NULL AND lower(coalesce(s.image_status,'')) NOT IN ('missing','placeholder')
)
SELECT source_id,coalesce(nullif(btrim(printed_name),''),CASE WHEN jsonb_typeof(faces)='array' THEN (
 SELECT string_agg(coalesce(nullif(btrim(f->>'printed_name'),''),nullif(btrim(f->>'printedName'),''),nullif(btrim(f->>'name'),'')),' // ' ORDER BY ord)
 FROM jsonb_array_elements(faces) WITH ORDINALITY AS face(f,ord)
 HAVING count(*)>1 AND bool_or(coalesce(nullif(btrim(f->>'printed_name'),''),nullif(btrim(f->>'printedName'),'')) IS NOT NULL)
 ) END,name) AS display_name FROM names`

func localizedDisplayNames(ctx context.Context, q queryer, ids []string, lang string) (map[string]string, error) {
	result := map[string]string{}
	lang = strings.ToLower(strings.TrimSpace(lang))
	if _, ok := languageLabels[lang]; !ok || len(ids) == 0 {
		return result, nil
	}
	rows, err := q.Query(ctx, localizedDisplayNamesSQL, ids, lang)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var name *string
		if err = rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if name != nil && strings.TrimSpace(*name) != "" {
			result[id] = *name
		}
	}
	return result, rows.Err()
}
