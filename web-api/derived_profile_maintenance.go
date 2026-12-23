package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

var maintenancePatterns sync.Map

func maintenanceMatch(pattern, value string) bool {
	expression, ok := maintenancePatterns.Load(pattern)
	if !ok {
		expression, _ = maintenancePatterns.LoadOrStore(pattern, regexp.MustCompile(pattern))
	}
	return expression.(*regexp.Regexp).MatchString(value)
}

func maintenancePick(condition bool, yes, no string) string {
	if condition {
		return yes
	}
	return no
}

func rebuildDerivedProfiles(ctx context.Context, tx pgx.Tx, table, version, hash string, generate func(map[string]any) map[string]any) error {
	cursor := ""
	var changed int64
	for {
		rows, err := readObjects(ctx, tx, "SELECT to_jsonb(p) FROM (SELECT * FROM card_oracle_profile WHERE oracle_id::text>$1 ORDER BY oracle_id::text LIMIT 500) p ORDER BY oracle_id::text", cursor)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			cursor = deckString(row["oracle_id"])
			profile := generate(row)
			fields := make([]string, 0, len(profile))
			for key := range profile {
				if key != "oracle_id" {
					fields = append(fields, key)
				}
			}
			sort.Strings(fields)
			fields = append([]string{"oracle_id"}, fields...)
			var count int64
			if hash != "" {
				count, err = upsertAnalysisProfile(ctx, tx, table, hash, profile, strings.Join(fields, " "))
			} else {
				raw, marshalErr := json.Marshal(profile)
				if marshalErr != nil {
					return marshalErr
				}
				assignments := make([]string, 0, len(fields)-1)
				left, right := []string{}, []string{}
				for _, field := range fields[1:] {
					assignments = append(assignments, field+"=excluded."+field)
					left = append(left, table+"."+field)
					right = append(right, "excluded."+field)
				}
				columns := strings.Join(fields, ",")
				tag, execErr := tx.Exec(ctx, "INSERT INTO "+table+"("+columns+",updated_at) SELECT "+columns+",now() FROM jsonb_populate_record(NULL::"+table+",$1::jsonb) ON CONFLICT(oracle_id) DO UPDATE SET "+strings.Join(assignments, ",")+",updated_at=now() WHERE ("+strings.Join(left, ",")+") IS DISTINCT FROM ("+strings.Join(right, ",")+")", string(raw))
				count, err = tag.RowsAffected(), execErr
			}
			if err != nil {
				return err
			}
			changed += count
		}
	}
	if changed > 0 {
		return touchAnalysisVersion(ctx, tx, version)
	}
	return nil
}
