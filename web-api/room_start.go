package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"strings"
	"unicode/utf16"

	"github.com/jackc/pgx/v5"
)

func roomStartPath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(p) == 3 && p[0] == "rooms" && p[2] == "start"
}
func phpGameJSON(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	s := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&", "/", `\/`).Replace(string(raw))
	var out strings.Builder
	for _, r := range s {
		if r > 127 {
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&out, `\u%04x`, u)
			}
		} else {
			out.WriteRune(r)
		}
	}
	return out.String(), nil
}
func (s service) startRoom(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	room, err := readObject(ctx, tx, `SELECT to_jsonb(r) FROM room r WHERE id=$1 FOR UPDATE`, id)
	if err == pgx.ErrNoRows {
		fail(404, "Room not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	if room["owner_id"] != user {
		fail(403, "Only the room owner can start the game.")
		return
	}
	if room["status"] != "waiting" {
		fail(409, "Room has already started.")
		return
	}
	players, err := readObjects(ctx, tx, `SELECT to_jsonb(p) FROM room_player p WHERE room_id=$1 ORDER BY joined_at,id FOR UPDATE`, id)
	if err != nil {
		internal()
		return
	}
	if len(players) < 2 {
		fail(400, "At least two players are required.")
		return
	}
	if len(players) != bracketInt(room["max_players"]) {
		fail(400, "The room must be full before starting the game.")
		return
	}
	rolls := [][]int{}
	for _, p := range players {
		if p["deck_id"] == nil {
			fail(400, "Every player needs a deck before starting the game.")
			return
		}
		rolls = append(rolls, roomPlayerRolls(p))
	}
	for i := range rolls {
		if canRollTurn(rolls, i) {
			fail(400, "Every player needs a unique turn-order roll before starting the game.")
			return
		}
	}
	invalid := []any{}
	for _, p := range players {
		deckID, playerID := deckString(p["deck_id"]), deckString(p["user_id"])
		var owner, format, display string
		err = tx.QueryRow(ctx, `SELECT d.owner_id,d.format,u.display_name FROM deck d JOIN app_user u ON u.id=$2 WHERE d.id=$1 FOR UPDATE OF d`, deckID, playerID).Scan(&owner, &format, &display)
		if err != nil {
			internal()
			return
		}
		item := map[string]any{"playerId": playerID, "displayName": display, "deckId": deckID}
		if owner != playerID {
			item["errors"] = []any{map[string]any{"code": "deck.owner_mismatch", "title": "Deck owner mismatch", "detail": "Player must use their own deck.", "cards": []any{}}}
			invalid = append(invalid, item)
			continue
		}
		validation, e := validateCommanderDeck(ctx, tx, deckID, format)
		if e != nil {
			internal()
			return
		}
		if err = persistDeckValidity(ctx, tx, deckID, validation.Valid); err != nil {
			internal()
			return
		}
		if !validation.Valid {
			item["validation"] = validation
			invalid = append(invalid, item)
		}
	}
	if len(invalid) > 0 {
		if err = tx.Commit(ctx); err != nil {
			internal()
			return
		}
		writeJSON(w, 400, map[string]any{"error": "Every player must have a Commander-valid deck before starting the game.", "invalidDecks": invalid})
		return
	}
	gameID, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	snapshot, err := s.initialGameSnapshot(ctx, tx, room, players, gameID)
	if err != nil {
		internal()
		return
	}
	raw, err := phpGameJSON(snapshot)
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO game(id,room_id,status,snapshot,created_at,updated_at,rematch_state,lifecycle_state,lifecycle_generation,lifecycle_fencing,lifecycle_version,control_plane_revision) VALUES($1,$2,'active',$3::json,now(),now(),'{"votes":[],"deadlineAt":null}','{"players":[]}',0,0,0,0)`, gameID, id, raw); err != nil {
		internal()
		return
	}
	eventID, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO game_event(id,game_id,created_by_id,type,payload,created_at,updated_at,client_action_id,version) VALUES($1,$2,$3,'game.started','{"status":"active","phase":"MULLIGAN","snapshotVersion":1}',now(),now(),$4,1)`, eventID, gameID, user, "game-started-"+gameID); err != nil {
		internal()
		return
	}
	delete(snapshot, "cardCatalog")
	compact, err := phpGameJSON(snapshot)
	if err != nil {
		internal()
		return
	}
	sum := sha256.Sum256([]byte(compact))
	snapshotID, err := deckUUID()
	if err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO game_snapshot_compact(id,game_id,version,snapshot,checksum,created_at) VALUES($1,$2,1,$3::json,$4,now())`, snapshotID, gameID, compact, hex.EncodeToString(sum[:])); err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE room SET game_id=$2,status='started',waiting_expires_at=NULL,updated_at=now() WHERE id=$1`, id, gameID); err != nil {
		internal()
		return
	}
	if _, err = tx.Exec(ctx, `DELETE FROM room_waiting_log_entry WHERE room_id=$1`, id); err != nil {
		internal()
		return
	}
	view, err := s.roomView(ctx, tx, id)
	if err != nil {
		internal()
		return
	}
	if err = s.enrichRoomBrackets(ctx, tx, view); err != nil {
		internal()
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	if err = s.events.publish(ctx, "rooms/"+id+"/waiting", map[string]any{"type": "room.started", "roomId": id, "room": view}, false); err != nil {
		internal()
		return
	}
	if err = s.localizeRoomCommanders(ctx, view, user); err != nil {
		internal()
		return
	}
	projection, status, err := s.authorizedGameProjection(ctx, gameID, user)
	if err != nil || status != http.StatusOK {
		internal()
		return
	}
	game, err := s.legacyGameView(ctx, gameID, user, projection, r)
	if err != nil || game == nil {
		internal()
		return
	}
	delete(game, "controlPlane")
	writeJSON(w, 201, map[string]any{"room": view, "game": game})
}
