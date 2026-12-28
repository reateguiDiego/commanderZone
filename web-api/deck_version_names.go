package main

import "context"

// Resolve names when reading history so changes to the card language also apply
// to existing entries. The stored printing IDs remain stable across languages.
func deckVersionCardNames(ctx context.Context, db queryer, owner string, changes []versionChange) (map[string]string, error) {
	names := map[string]string{}
	seen := map[string]bool{}
	ids := []string{}
	for _, change := range changes {
		for _, card := range change.Cards {
			if !seen[card.ID] {
				seen[card.ID] = true
				ids = append(ids, card.ID)
			}
		}
	}
	if len(ids) == 0 {
		return names, nil
	}

	var lang string
	if err := db.QueryRow(ctx, `SELECT card_language FROM app_user WHERE id=$1`, owner).Scan(&lang); err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `SELECT scryfall_id,name FROM card WHERE scryfall_id=ANY($1::varchar[])`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, name string
		if err = rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		names[id] = name
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if lang != "en" {
		localized, err := localizedDisplayNames(ctx, db, ids, lang)
		if err != nil {
			return nil, err
		}
		for id, name := range localized {
			names[id] = name
		}
	}
	return names, nil
}
