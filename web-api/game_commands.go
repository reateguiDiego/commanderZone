package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const legacyGameplayCommands = "game.concede|mulligan.take|mulligan.keep|mulligan.scry_confirm|dice.rolled|life.changed|commander.damage.changed|counter.changed|card.counter.changed|card.power_toughness.changed|card.moved|cards.moved|card.tapped|card.position.changed|card.dungeon_marker.changed|cards.position.changed|card.face_down.changed|card.face.changed|card.revealed|card.token.created|card.token_copy.created|card.controller.changed|turn.changed|battlefield.untap_all|zone.changed|zone.move_all|zone.random_card.selected|library.draw|library.draw_many|library.shuffle|library.move_top|library.reveal_top|library.reveal|library.view|library.play_top_revealed|library.reorder_top|stack.card_added|stack.item_removed|arrow.created|arrow.removed|attachment.created|attachment.removed|battlefield_stack.created|battlefield_stack.removed|helper.created|helper.updated|helper.removed"
const chatReactions = "like|dislike|love|laugh|angry|vomit|cry"

func gameCommandPath(r *http.Request) bool {
	p := strings.Split(r.URL.Path, "/")
	return os.Getenv("GAMEPLAY_HTTP_COMMANDS_ENABLED") != "0" && r.Method == http.MethodPost && len(p) == 4 && p[1] == "games" && p[2] != "" && p[3] == "commands"
}

func mutateChatReactions(current any, actor, name, reaction string, now time.Time) map[string]any {
	result := map[string]any{}
	selected := false
	for kind, raw := range analysisMap(current) {
		entries := []any{}
		for _, entry := range analysisList(raw) {
			if analysisMap(entry)["userId"] == actor {
				selected = selected || kind == reaction
				continue
			}
			entries = append(entries, entry)
		}
		if len(entries) > 0 {
			result[kind] = entries
		}
	}
	if !selected {
		result[reaction] = append(analysisList(result[reaction]), map[string]any{"userId": actor, "displayName": name, "createdAt": atom(now)})
	}
	return result
}

func (s service) gameCommand(w http.ResponseWriter, r *http.Request) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	if c.Impersonated {
		bad(403, "Impersonated sessions cannot enter rooms or games.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	eligible, err := s.recordActivity(ctx, r, c.ID)
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	gameID := strings.Split(r.URL.Path, "/")[2]
	access, err := gameAccess(ctx, s.db, gameID, c.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "Game not found.")
		return
	}
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	if access["room_status"] == "archived" || access["member"] != true {
		bad(403, "Game access denied.")
		return
	}
	var command map[string]any
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&command) != nil {
		bad(400, "Invalid command.")
		return
	}
	kind := strings.TrimSpace(deckString(command["type"]))
	if kind == "" {
		bad(400, "Command type is required.")
		return
	}
	if kind != "chat.message" && kind != "chat.reaction.toggled" {
		if !member(kind, legacyGameplayCommands) {
			bad(400, "Unknown game command: "+kind)
			return
		}
		bad(409, "This gameplay command is routed to the runtime WebSocket and cannot be applied through the legacy HTTP command endpoint.")
		return
	}
	payload := analysisMap(command["payload"])
	action := strings.TrimSpace(deckString(command["clientActionId"]))
	if utf8.RuneCountInString(action) > 120 {
		bad(400, "Invalid clientActionId.")
		return
	}
	// Resolve the legacy response before writing so a projection failure cannot cause a second write.
	snapshot, status, err := s.authorizedGameProjection(ctx, gameID, c.ID)
	if err != nil || status != 200 {
		bad(503, "Game state reconstruction failed.")
		return
	}
	legacy, err := s.legacyCommandSnapshot(ctx, gameID, c.ID, snapshot, r)
	if err != nil || legacy == nil {
		bad(503, "Game state reconstruction failed.")
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	// Serialize chat operations only; do not lock the gameplay event stream or game row.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "game-chat:"+gameID); err != nil {
		bad(500, "Internal server error.")
		return
	}
	access, err = gameAccess(ctx, tx, gameID, c.ID)
	if err != nil || access["member"] != true || access["room_status"] == "archived" {
		bad(403, "Game access denied.")
		return
	}
	canonical, _ := json.Marshal(map[string]any{"type": kind, "payload": payload})
	hash := sha256.Sum256(canonical)
	fingerprint := hex.EncodeToString(hash[:])
	var event map[string]any
	applied := true
	if action != "" {
		existing, e := readObject(ctx, tx, `SELECT jsonb_build_object('fingerprint',fingerprint,'event',event) FROM game_chat_command_receipt WHERE game_id=$1 AND actor_id=$2 AND action_id=$3`, gameID, c.ID, action)
		if e == nil {
			if existing["fingerprint"] != fingerprint {
				bad(409, "Client action already used.")
				return
			}
			event = analysisMap(existing["event"])
			applied = false
		} else if !errors.Is(e, pgx.ErrNoRows) {
			bad(500, "Internal server error.")
			return
		}
	}
	if applied {
		var name string
		if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, c.ID).Scan(&name); err != nil {
			bad(500, "Internal server error.")
			return
		}
		eventPayload := map[string]any{}
		now := time.Now().UTC()
		if kind == "chat.message" {
			message := strings.TrimSpace(deckString(payload["message"]))
			if message == "" {
				bad(400, "Message is required.")
				return
			}
			runes := []rune(message)
			message = string(runes[:min(800, len(runes))])
			target := deckString(payload["targetPlayerId"])
			var targetID, targetName any
			if target != "" && target != "all" {
				if target == c.ID {
					bad(400, "Private chat target must be another player.")
					return
				}
				if analysisPath(snapshot, "players", target) == nil {
					bad(400, "Chat target player not found.")
					return
				}
				var display string
				if err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, target).Scan(&display); err != nil {
					bad(400, "Chat target player not found.")
					return
				}
				targetID, targetName = target, display
			}
			id, e := deckUUID()
			if e != nil {
				bad(500, "Internal server error.")
				return
			}
			_, err = tx.Exec(ctx, `INSERT INTO game_chat_message(message_id,game_id,actor_id,actor_display_name,body,reactions,target_player_id,target_display_name,created_at,updated_at) VALUES($1,$2,$3,$4,$5,'[]',$6,$7,$8,$8)`, id, gameID, c.ID, name, message, targetID, targetName, now)
			eventPayload["private"] = targetID != nil
		} else {
			messageID, reaction := strings.TrimSpace(deckString(payload["messageId"])), strings.TrimSpace(deckString(payload["reaction"]))
			if !member(reaction, chatReactions) {
				bad(400, "chat.reaction.toggled requires a valid messageId and reaction.")
				return
			}
			row, e := readObject(ctx, tx, `SELECT to_jsonb(m) FROM game_chat_message m WHERE game_id=$1 AND message_id=$2 FOR UPDATE`, gameID, messageID)
			if errors.Is(e, pgx.ErrNoRows) {
				bad(400, "Chat message not found.")
				return
			}
			if e != nil {
				bad(500, "Internal server error.")
				return
			}
			if row["actor_id"] == c.ID || deckString(row["target_player_id"]) != "" && row["target_player_id"] != c.ID {
				bad(400, "You cannot react to this chat message.")
				return
			}
			reactions := mutateChatReactions(row["reactions"], c.ID, name, reaction, now)
			var encoded []byte
			if len(reactions) == 0 {
				encoded = []byte("[]")
			} else {
				encoded, _ = json.Marshal(reactions)
			}
			_, err = tx.Exec(ctx, `UPDATE game_chat_message SET reactions=$1::json,updated_at=$2 WHERE game_id=$3 AND message_id=$4`, string(encoded), now, gameID, messageID)
			eventPayload["messageId"], eventPayload["reaction"] = messageID, reaction
		}
		if err != nil {
			bad(500, "Internal server error.")
			return
		}
		eventID, e := deckUUID()
		if e != nil {
			bad(500, "Internal server error.")
			return
		}
		event = map[string]any{"id": eventID, "type": kind, "payload": eventPayload, "createdBy": c.ID, "createdAt": atom(now), "version": snapshot["version"], "clientActionId": nil}
		if action != "" {
			event["clientActionId"] = action
			raw, _ := json.Marshal(event)
			if _, err = tx.Exec(ctx, `INSERT INTO game_chat_command_receipt(game_id,actor_id,action_id,fingerprint,event) VALUES($1,$2,$3,$4,$5::jsonb)`, gameID, c.ID, action, fingerprint, string(raw)); err != nil {
				bad(500, "Internal server error.")
				return
			}
		}
		// The shared Mercure topic contains invalidation only, never private content or recipient.
		publicEvent := project(event, "id type createdBy createdAt version")
		publicEvent["payload"] = map[string]any{}
		publicEvent["clientActionId"] = nil
		if err = queueLifecycleNotification(ctx, tx, "games/"+gameID, map[string]any{"gameId": gameID, "version": snapshot["version"], "event": publicEvent}, false); err != nil {
			bad(500, "Internal server error.")
			return
		}
	}
	chat, err := gameStreamPage(ctx, tx, gameID, c.ID, "chat", 50, "", "")
	if err != nil {
		bad(500, "Internal server error.")
		return
	}
	legacy["chat"] = chat["data"]
	if err = tx.Commit(ctx); err != nil {
		bad(500, "Internal server error.")
		return
	}
	code := 201
	if !applied {
		code = 200
	}
	writeJSON(w, code, map[string]any{"event": event, "snapshot": legacy, "version": legacy["version"], "applied": applied})
}

// Convert the selected, authorized compact projection to the existing HTTP command response.
func (s service) legacyCommandSnapshot(ctx context.Context, id, viewer string, projection map[string]any, r *http.Request) (map[string]any, error) {
	request := r.Clone(ctx)
	request.URL.RawQuery = ""
	boot, err := s.buildBootstrapV2(ctx, id, viewer, projection, request)
	if err != nil || boot == nil {
		return nil, err
	}
	result := project(analysisMap(boot["game"]), "version ownerId status gamePhase mulligan disconnectVotes rematch controlPlaneRevision winnerPlayerId finishedAt finishReason allDisconnectedSince nextLifecycleAt")
	metadata, err := readObject(ctx, s.db, `SELECT jsonb_build_object('createdAt',created_at,'updatedAt',updated_at,'timer',snapshot->'timer') FROM game WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	result["createdAt"], result["updatedAt"], result["timer"] = date(metadata["createdAt"]), date(metadata["updatedAt"]), metadata["timer"]
	result["turn"], result["counters"], result["chat"], result["eventLog"] = boot["turn"], boot["sharedCounters"], boot["chat"], boot["eventLog"]
	for key, value := range analysisMap(boot["relations"]) {
		result[key] = value
	}
	players := map[string]any{}
	for id, raw := range analysisMap(boot["players"]) {
		player := analysisMap(raw)
		zones := map[string]any{}
		for _, zoneID := range analysisStrings(player["zoneIds"]) {
			zone := analysisMap(analysisMap(boot["zones"])[zoneID])
			name := deckString(zone["name"])
			cards := []map[string]any{}
			for _, iid := range analysisStrings(zone["instanceIds"]) {
				instance := analysisMap(analysisMap(boot["instances"])[iid])
				card := map[string]any{}
				if instance["hidden"] == true {
					card = project(instance, "instanceId ownerId controllerId hidden faceDown tapped position rotation counters")
					card["name"] = "Hidden card"
					if name != "hand" {
						card["name"] = "Face-down card"
					}
				} else {
					static := analysisMap(analysisMap(boot["staticCards"])[deckString(instance["cardRef"])])
					for k, v := range static {
						card[k] = v
					}
					for k, v := range instance {
						if v != nil {
							card[k] = v
						}
					}
				}
				if player["playerId"] != viewer && (name == "hand" || name == "library") {
					for _, key := range []string{"cardKey", "cardRef", "printId", "cardVersion", "language", "viewerVisibility"} {
						delete(card, key)
					}
				}
				card["zone"] = name
				cards = append(cards, card)
			}
			zones[name] = cards
		}
		player["zones"] = zones
		delete(player, "zoneIds")
		players[id] = player
	}
	result["players"] = players
	return result, nil
}
