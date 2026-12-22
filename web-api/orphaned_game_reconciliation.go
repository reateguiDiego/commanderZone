package main

import (
	"context"
	"fmt"
	"time"
)

type runtimePresenceProbe func(context.Context, []string) (map[string]bool, error)

func probeRuntimePresence(ctx context.Context, ids []string) (map[string]bool, error) {
	status, data, err := runtimeRequest(ctx, "/lifecycle/presence", map[string]any{"gameIds": ids})
	if err != nil {
		return nil, err
	}
	if status != 200 {
		return nil, fmt.Errorf("runtime presence returned HTTP %d", status)
	}
	connections := analysisMap(data["connections"])
	result := make(map[string]bool, len(ids))
	for _, id := range ids {
		connected, ok := connections[id].(bool)
		if !ok {
			return nil, fmt.Errorf("runtime presence response is incomplete")
		}
		result[id] = connected
	}
	return result, nil
}

// The revision is read before probing. A concurrent admission either prevents
// the compare-and-set or cancels the newly scheduled deadline via its handoff.
func (s service) reconcileOrphanedGames(ctx context.Context, now time.Time, limit, hotGrace int, afterID *string, probe runtimePresenceProbe) (int, error) {
	limit = max(1, min(100, limit))
	rows, err := s.db.Query(ctx, `SELECT g.id,g.control_plane_revision FROM game g JOIN room r ON r.id=g.room_id AND r.game_id=g.id AND r.status='started' WHERE g.status='active' AND g.next_lifecycle_at IS NULL AND g.runtime_closing=FALSE AND g.id>$1 ORDER BY g.id LIMIT $2`, *afterID, limit)
	if err != nil {
		return 0, err
	}
	type candidate struct {
		id       string
		revision int64
	}
	candidates := []candidate{}
	ids := []string{}
	for rows.Next() {
		var c candidate
		if err = rows.Scan(&c.id, &c.revision); err != nil {
			rows.Close()
			return 0, err
		}
		candidates = append(candidates, c)
		ids = append(ids, c.id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, err
	}
	if len(candidates) == 0 {
		*afterID = ""
		return 0, nil
	}
	connections, err := probe(ctx, ids)
	if err != nil {
		return 0, err
	}
	// A partial response cannot establish absence for any candidate.
	for _, id := range ids {
		if _, ok := connections[id]; !ok {
			return 0, fmt.Errorf("runtime presence response is incomplete")
		}
	}
	scheduled := 0
	for _, c := range candidates {
		if connections[c.id] {
			continue
		}
		tag, err := s.db.Exec(ctx, `UPDATE game SET all_disconnected_since=$3,all_disconnected_hibernate_requested_at=NULL,next_lifecycle_at=$4,lifecycle_state=jsonb_set(coalesce(lifecycle_state::jsonb,'{}'::jsonb),'{reconciledAllDisconnectedAt}',to_jsonb($5::text))::json,control_plane_revision=control_plane_revision+1,updated_at=$3 WHERE id=$1 AND control_plane_revision=$2 AND status='active' AND next_lifecycle_at IS NULL AND runtime_closing=FALSE`, c.id, c.revision, now, now.Add(time.Duration(hotGrace)*time.Second), now.UTC().Format(time.RFC3339Nano))
		if err != nil {
			return scheduled, err
		}
		scheduled += int(tag.RowsAffected())
	}
	*afterID = ""
	if len(candidates) == limit {
		*afterID = candidates[len(candidates)-1].id
	}
	return scheduled, nil
}
