package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func assistantJoinPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(p) == 4 && p[0] == "table-assistant" && p[1] == "rooms" && p[3] == "join"
}

func assistantAttachParticipant(state, host map[string]any, device any, now time.Time) {
	participants := analysisList(state["participants"])
	user := host["id"]
	for _, value := range participants {
		participant := analysisMap(value)
		if analysisPath(participant, "user", "id") == user {
			participant["connected"] = true
			participant["deviceId"] = device
			if state["mode"] == "per-player-device" && participant["assignedPlayerId"] == nil {
				for _, candidate := range analysisList(state["players"]) {
					player := analysisMap(candidate)
					if player["assignedParticipantId"] == nil {
						participant["assignedPlayerId"] = player["id"]
						player["assignedParticipantId"] = participant["id"]
						player["assignedUserId"] = user
						break
					}
				}
			}
			return
		}
	}
	id := "participant-" + strconv.Itoa(len(participants)+1)
	var assigned any
	if state["mode"] == "per-player-device" {
		for _, value := range analysisList(state["players"]) {
			player := analysisMap(value)
			if player["assignedParticipantId"] == nil {
				assigned = player["id"]
				player["assignedParticipantId"] = id
				player["assignedUserId"] = user
				break
			}
		}
	}
	state["participants"] = append(participants, map[string]any{"id": id, "role": "player", "user": host, "deviceId": device, "assignedPlayerId": assigned, "connected": true, "joinedAt": atom(now)})
}

// Lock the actual Room first, then its assistant state, matching invitation
// and room-membership mutations. All callers share this ordering.
func assistantLockedRoom(ctx context.Context, tx pgx.Tx, id string) (map[string]any, map[string]any, error) {
	room, err := readObject(ctx, tx, "SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE", id)
	if err != nil {
		return nil, nil, err
	}
	assistant, err := readObject(ctx, tx, "SELECT to_jsonb(a) FROM table_assistant_room a WHERE room_id=$1 FOR UPDATE", id)
	return room, assistant, err
}

func persistAssistantSnapshot(ctx context.Context, tx pgx.Tx, assistant, state map[string]any, action any, now time.Time) (map[string]any, error) {
	version := bracketInt(assistant["version"]) + 1
	state["id"] = assistant["room_id"]
	state["version"] = version
	state["updatedAt"] = atom(now)
	raw, err := json.Marshal(state)
	if err != nil {
		return nil, err
	}
	applied := append([]any{}, analysisList(assistant["applied_action_ids"])...)
	if action != nil {
		applied = append(applied, action)
		if len(applied) > 200 {
			applied = applied[len(applied)-200:]
		}
	}
	ids, err := json.Marshal(applied)
	if err != nil {
		return nil, err
	}
	return readObject(ctx, tx, "UPDATE table_assistant_room SET snapshot=$2::json,version=$3,applied_action_ids=$4::json,updated_at=$5 WHERE id=$1 RETURNING to_jsonb(table_assistant_room)", assistant["id"], string(raw), version, string(ids), now)
}

func (s service) joinAssistantRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	id := strings.Split(strings.Trim(r.URL.Path, "/"), "/")[2]
	payload := map[string]any{}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	room, assistant, err := assistantLockedRoom(ctx, tx, id)
	if err == pgx.ErrNoRows {
		fail(404, "Table assistant room not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	if room["status"] != "waiting" {
		fail(409, "Table assistant room is closed.")
		return
	}
	var member bool
	var count int
	err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2),(SELECT count(*) FROM room_player WHERE room_id=$1)", id, user).Scan(&member, &count)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	// Keep the membership limit enforced by Room::addPlayer. Avoid creating a
	// snapshot-only participant when the backing room has no available seat.
	if !member && count >= bracketInt(room["max_players"]) {
		fail(409, "Room is full.")
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	if !member {
		player, e := deckUUID()
		if e != nil {
			fail(500, "Internal server error.")
			return
		}
		if _, err = tx.Exec(ctx, "INSERT INTO room_player(id,room_id,user_id,turn_rolls,joined_at,updated_at) VALUES($1,$2,$3,'[]',$4,$4)", player, id, user, now); err != nil {
			fail(500, "Internal server error.")
			return
		}
		if _, err = tx.Exec(ctx, "UPDATE room SET updated_at=$2 WHERE id=$1", id, now); err != nil {
			fail(500, "Internal server error.")
			return
		}
	}
	host, err := s.fullUser(ctx, tx, user)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	state := analysisMap(assistant["snapshot"])
	assistantAttachParticipant(state, host, assistantString(payload["deviceId"]), now)
	assistant, err = persistAssistantSnapshot(ctx, tx, assistant, state, nil, now)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	result, err := s.assistantRoomView(ctx, tx, id, assistant)
	if err == nil {
		err = queueAssistantEvent(ctx, tx, id, "participant.joined", assistant, map[string]any{"userId": user})
	}
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	s.flushAssistantEvents(ctx, id, 10)
	writeJSON(w, 200, map[string]any{"tableAssistantRoom": result})
}
