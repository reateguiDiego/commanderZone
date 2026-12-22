package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type runtimeHandoff struct {
	EventID        string    `json:"eventId"`
	GameID         string    `json:"gameId"`
	Type           string    `json:"type"`
	Version        int64     `json:"version"`
	Generation     int64     `json:"generation"`
	Fencing        *int64    `json:"fencing"`
	OccurredAt     time.Time `json:"occurredAt"`
	PlayerID       string    `json:"playerId"`
	PlayerReason   string    `json:"playerReason"`
	WinnerID       string    `json:"winnerPlayerId"`
	FinishReason   string    `json:"finishReason"`
	ClientActionID string    `json:"clientActionId"`
	OwnershipMode  string    `json:"ownershipMode,omitempty"`
}

func (h runtimeHandoff) valid() bool {
	if h.EventID == "" || h.GameID == "" || h.Version < 1 || h.Generation < 1 || h.Fencing == nil || *h.Fencing < 0 || h.OccurredAt.IsZero() {
		return false
	}
	if h.OwnershipMode != "" && h.OwnershipMode != "single-node" && h.OwnershipMode != "postgres-lease" {
		return false
	}
	switch h.Type {
	case "player.conceded", "player.expelled":
		return h.PlayerID != ""
	case "game.finished":
		return h.FinishReason != ""
	case "game.all_players_disconnected", "game.all_disconnected_cancelled":
		return true
	}
	return false
}
func (s service) internalRuntimeLifecycle(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("GAME_RUNTIME_TICKET_SECRET")
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(raw)
	signature, e := hex.DecodeString(strings.TrimSpace(r.Header.Get("X-CommanderZone-Signature")))
	if secret == "" || err != nil || e != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		writeJSON(w, 401, map[string]string{"error": "Invalid runtime lifecycle signature."})
		return
	}
	var h runtimeHandoff
	if json.Unmarshal(raw, &h) != nil || !h.valid() {
		writeJSON(w, 422, map[string]string{"error": "Invalid lifecycle handoff."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	result, err := s.applyRuntimeHandoff(ctx, h)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, result)
}

func (s service) applyRuntimeHandoff(ctx context.Context, h runtimeHandoff) (map[string]any, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(context.Background())
	var generation, version, fencing int64
	var priorID *string
	var priorTime *time.Time
	var roomID, status string
	var retain bool
	err = tx.QueryRow(ctx, `SELECT room_id,status,lifecycle_generation,lifecycle_version,lifecycle_fencing,last_lifecycle_event_id,last_lifecycle_occurred_at,requires_moderation_review FROM game WHERE id=$1 FOR UPDATE`, h.GameID).Scan(&roomID, &status, &generation, &version, &fencing, &priorID, &priorTime, &retain)
	if errors.Is(err, pgx.ErrNoRows) {
		return map[string]any{"result": "gone"}, nil
	}
	if err != nil {
		return nil, err
	}
	game, err := readObject(ctx, tx, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, h.GameID)
	if err != nil {
		return nil, err
	}
	var reconciledAt *time.Time
	if raw := deckString(analysisPath(analysisMap(game["lifecycle_state"]), "reconciledAllDisconnectedAt")); raw != "" {
		parsed, parseErr := time.Parse(time.RFC3339Nano, raw)
		if parseErr != nil {
			return nil, parseErr
		}
		reconciledAt = &parsed
	}
	// PostgreSQL timestamps retain microseconds; compare at the same precision.
	h.OccurredAt = h.OccurredAt.UTC().Truncate(time.Microsecond)
	result := lifecycleProjectionResult(h, generation, version, fencing, priorID, priorTime, reconciledAt)
	if result == "applied" {
		presence := h.Type == "game.all_players_disconnected" || h.Type == "game.all_disconnected_cancelled"
		roomSQL := `SELECT to_jsonb(r) FROM room r WHERE id=$1`
		if !presence {
			roomSQL += " FOR UPDATE"
		}
		room, err := readObject(ctx, tx, roomSQL, roomID)
		if err != nil {
			return nil, err
		}
		reason := ""
		if h.Type == "player.conceded" {
			reason = "conceded"
		}
		if h.Type == "player.expelled" {
			reason = "expelled"
		}
		if h.Type == "game.finished" && h.PlayerID != "" && (h.PlayerReason == "conceded" || h.PlayerReason == "expelled") {
			reason = h.PlayerReason
		}
		if reason != "" {
			state := analysisMap(game["lifecycle_state"])
			players := analysisMap(state["players"])
			if players == nil {
				players = map[string]any{}
			}
			players[h.PlayerID] = map[string]any{"status": "conceded", "reason": reason, "occurredAt": atom(h.OccurredAt)}
			if state == nil {
				state = map[string]any{}
			}
			state["players"] = players
			raw, _ := json.Marshal(state)
			if _, err = tx.Exec(ctx, `UPDATE game SET lifecycle_state=$2::json WHERE id=$1`, h.GameID, string(raw)); err != nil {
				return nil, err
			}
		}
		if h.Type == "game.finished" && status != "finished" {
			state := map[string]any{"votes": phpArray(rematchVotes(game)), "deadlineAt": atom(h.OccurredAt.Add(time.Minute))}
			raw, _ := json.Marshal(state)
			if _, err = tx.Exec(ctx, `UPDATE game SET status='finished',winner_player_id=NULLIF($2,''),finished_at=$3,finish_reason=$4,all_disconnected_since=NULL,next_lifecycle_at=$5,rematch_state=$6::json WHERE id=$1`, h.GameID, h.WinnerID, h.OccurredAt, h.FinishReason, h.OccurredAt.Add(time.Minute), string(raw)); err != nil {
				return nil, err
			}
		}
		if status != "finished" && presence {
			if h.Type == "game.all_players_disconnected" {
				hot, e := configuredPositive("GAME_ALL_DISCONNECTED_HOT_GRACE_SECONDS", 120)
				if e != nil {
					return nil, e
				}
				_, err = tx.Exec(ctx, `UPDATE game SET all_disconnected_since=$2,all_disconnected_hibernate_requested_at=NULL,next_lifecycle_at=$3,lifecycle_state=(coalesce(lifecycle_state::jsonb,'{}'::jsonb)-'reconciledAllDisconnectedAt')::json WHERE id=$1 AND all_disconnected_since IS NULL`, h.GameID, h.OccurredAt, h.OccurredAt.Add(time.Duration(hot)*time.Second))
			} else {
				_, err = tx.Exec(ctx, `UPDATE game SET all_disconnected_since=NULL,all_disconnected_hibernate_requested_at=NULL,next_lifecycle_at=NULL,lifecycle_state=(coalesce(lifecycle_state::jsonb,'{}'::jsonb)-'reconciledAllDisconnectedAt')::json WHERE id=$1`, h.GameID)
			}
			if err != nil {
				return nil, err
			}
		}
		game, err = readObject(ctx, tx, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, h.GameID)
		if err != nil {
			return nil, err
		}
		roomChanged := false
		if reason == "expelled" {
			var display string
			err = tx.QueryRow(ctx, `SELECT u.display_name FROM room_player p JOIN app_user u ON u.id=p.user_id WHERE p.room_id=$1 AND p.user_id=$2`, roomID, h.PlayerID).Scan(&display)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
			if err == nil {
				if analysisPath(rematchVotes(game), h.PlayerID, "vote") != "leave_room" {
					id, e := deckUUID()
					if e != nil {
						return nil, e
					}
					if _, err = recordRematch(ctx, tx, game, h.PlayerID, display, "leave_room", "system:"+id); err != nil {
						return nil, err
					}
				}
				if _, err = tx.Exec(ctx, `DELETE FROM room_player WHERE room_id=$1 AND user_id=$2`, roomID, h.PlayerID); err != nil {
					return nil, err
				}
				var oldest string
				err = tx.QueryRow(ctx, `SELECT user_id FROM room_player WHERE room_id=$1 ORDER BY joined_at,id LIMIT 1`, roomID).Scan(&oldest)
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return nil, err
				}
				if err == nil {
					if room["owner_id"] == h.PlayerID {
						if _, err = tx.Exec(ctx, `UPDATE room SET owner_id=$2,updated_at=now() WHERE id=$1`, roomID, oldest); err != nil {
							return nil, err
						}
						room["owner_id"] = oldest
					}
					id, e := deckUUID()
					if e != nil {
						return nil, e
					}
					if strings.TrimSpace(display) == "" {
						display = "A player"
					}
					if _, err = tx.Exec(ctx, `INSERT INTO room_waiting_log_entry(id,room_id,label,tone,created_at) VALUES($1,$2,$3,'default',now())`, id, roomID, display+" left the room."); err != nil {
						return nil, err
					}
				}
				roomChanged = true
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE game SET lifecycle_generation=$2,lifecycle_fencing=$3,lifecycle_version=$4,last_lifecycle_event_id=$5,last_lifecycle_occurred_at=$6,control_plane_revision=control_plane_revision+1,updated_at=now() WHERE id=$1`, h.GameID, h.Generation, *h.Fencing, h.Version, h.EventID, h.OccurredAt); err != nil {
			return nil, err
		}
		archived := h.Type == "game.finished" && retain
		if archived {
			if err = claimGameClosure(ctx, tx, h.GameID); err != nil {
				return nil, err
			}
			for _, sql := range []string{`DELETE FROM game_snapshot_compact WHERE game_id=$1`, `DELETE FROM game_runtime_lifecycle_outbox WHERE game_id=$1`} {
				if _, err = tx.Exec(ctx, sql, h.GameID); err != nil {
					return nil, err
				}
			}
			if err = disposeActiveGame(ctx, tx, roomID, h.GameID, true); err != nil {
				return nil, err
			}
		}
		game, err = readObject(ctx, tx, `SELECT to_jsonb(g) FROM game g WHERE id=$1`, h.GameID)
		if err != nil {
			return nil, err
		}
		payload := map[string]any{"occurredAt": atom(h.OccurredAt)}
		for key, val := range map[string]string{"playerId": h.PlayerID, "playerReason": h.PlayerReason, "winnerPlayerId": h.WinnerID, "finishReason": h.FinishReason} {
			if val != "" {
				payload[key] = val
			}
		}
		var action any
		if h.ClientActionID != "" {
			action = h.ClientActionID
		}
		event := map[string]any{"id": h.EventID, "type": h.Type, "payload": payload, "version": h.Version, "clientActionId": action, "createdBy": nil, "createdAt": atom(h.OccurredAt)}
		control := rematchControl(game, room)
		if err = queueLifecycleNotification(ctx, tx, "games/"+h.GameID, map[string]any{"gameId": h.GameID, "event": event, "version": analysisPath(analysisMap(game["snapshot"]), "version"), "controlPlaneRevision": control["controlPlaneRevision"], "controlPlane": control}, false); err != nil {
			return nil, err
		}
		if archived {
			if err = queueLifecycleDeletion(ctx, tx, h.GameID, roomID, h.OccurredAt); err != nil {
				return nil, err
			}
		} else if roomChanged {
			view, e := s.roomView(ctx, tx, roomID)
			if e != nil {
				return nil, e
			}
			if err = s.enrichRoomBrackets(ctx, tx, view); err != nil {
				return nil, err
			}
			if err = queueLifecycleNotification(ctx, tx, "rooms/"+roomID+"/waiting", map[string]any{"type": "room.player.left", "roomId": roomID, "room": view}, false); err != nil {
				return nil, err
			}
		}
	}
	response := project(game, "id status winner_player_id:winnerPlayerId finish_reason:finishReason control_plane_revision:controlPlaneRevision")
	response["finishedAt"] = date(game["finished_at"])
	response["nextLifecycleAt"] = date(game["next_lifecycle_at"])
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"result": result, "game": response}, nil
}

func lifecycleProjectionResult(h runtimeHandoff, generation, version, fencing int64, priorID *string, priorTime, reconciledAt *time.Time) string {
	if priorID != nil && *priorID == h.EventID {
		return "duplicate"
	}
	presence := h.Type == "game.all_players_disconnected" || h.Type == "game.all_disconnected_cancelled"
	if presence && reconciledAt != nil && !h.OccurredAt.After(*reconciledAt) {
		return "stale"
	}
	if h.Generation != generation {
		if h.Generation < generation {
			return "stale"
		}
		return "applied"
	}
	if h.Version != version {
		if h.Version < version {
			return "stale"
		}
		return "applied"
	}
	if presence {
		if priorTime != nil && !h.OccurredAt.After(*priorTime) {
			return "stale"
		}
		if h.Type == "game.all_disconnected_cancelled" && h.OwnershipMode == "single-node" {
			return "applied"
		}
	}
	if *h.Fencing != fencing {
		if *h.Fencing < fencing {
			return "stale"
		}
		return "applied"
	}
	if priorTime != nil && !h.OccurredAt.After(*priorTime) {
		return "stale"
	}
	return "applied"
}
