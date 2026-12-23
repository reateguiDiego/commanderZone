package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func inviteSendPath(method, path string) bool {
	return method == http.MethodPost && inviteReadPath(path) && path != "/rooms/invites/incoming"
}
func (s service) sendInvite(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	roomID := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	var status, owner string
	var maxPlayers int
	var gameID *string
	err = tx.QueryRow(ctx, `SELECT status,owner_id,max_players,game_id FROM room WHERE id=$1 FOR UPDATE`, roomID).Scan(&status, &owner, &maxPlayers, &gameID)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(404, "Room not found.")
		return
	}
	if err != nil {
		internal()
		return
	}
	if status != "waiting" {
		fail(409, "Only waiting rooms can receive invites.")
		return
	}
	var member bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2)`, roomID, userID).Scan(&member)
	if err != nil {
		internal()
		return
	}
	if !member {
		fail(403, "Only room players can invite friends.")
		return
	}
	var payload struct {
		UserID string `json:"userId"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
	recipient := strings.TrimSpace(payload.UserID)
	var exists, joined, friends bool
	var count int
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE id=$1), EXISTS(SELECT 1 FROM room_player WHERE room_id=$2 AND user_id=$1), (SELECT count(*) FROM room_player WHERE room_id=$2), EXISTS(SELECT 1 FROM friendship WHERE status='accepted' AND ((requester_id=$1 AND recipient_id=$3) OR (requester_id=$3 AND recipient_id=$1)))`, recipient, roomID, userID).Scan(&exists, &joined, &count, &friends)
	if err != nil {
		internal()
		return
	}
	if !exists {
		fail(404, "User not found.")
		return
	}
	if recipient == userID {
		fail(400, "You cannot invite yourself.")
		return
	}
	if joined {
		fail(409, "User is already in the room.")
		return
	}
	if count >= maxPlayers {
		fail(409, "Room is full.")
		return
	}
	if !friends {
		fail(403, "Only accepted friends can be invited.")
		return
	}
	var inviteID string
	err = tx.QueryRow(ctx, `SELECT id FROM room_invite WHERE room_id=$1 AND recipient_id=$2 AND status='pending' ORDER BY created_at,id LIMIT 1`, roomID, recipient).Scan(&inviteID)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `INSERT INTO room_invite(id,room_id,sender_id,recipient_id,status,created_at,updated_at) VALUES(gen_random_uuid()::text,$1,$2,$3,'pending',CURRENT_TIMESTAMP AT TIME ZONE 'UTC',CURRENT_TIMESTAMP AT TIME ZONE 'UTC') RETURNING id`, roomID, userID, recipient).Scan(&inviteID)
	}
	if err != nil {
		internal()
		return
	}
	var assistant bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM table_assistant_room WHERE room_id=$1)`, roomID).Scan(&assistant)
	if err != nil {
		internal()
		return
	}
	if !assistant && gameID == nil {
		grace := 1800
		if v := os.Getenv("WAITING_ROOM_INACTIVITY_GRACE_SECONDS"); v != "" {
			grace, err = strconv.Atoi(v)
			if err != nil || grace < 1 {
				internal()
				return
			}
		}
		_, err = tx.Exec(ctx, `UPDATE room SET waiting_expires_at=(CURRENT_TIMESTAMP AT TIME ZONE 'UTC')+make_interval(secs=>$2),updated_at=CURRENT_TIMESTAMP AT TIME ZONE 'UTC' WHERE id=$1`, roomID, grace)
		if err != nil {
			internal()
			return
		}
	}
	row, err := readObject(ctx, tx, `SELECT to_jsonb(i) FROM room_invite i WHERE id=$1`, inviteID)
	if err != nil {
		internal()
		return
	}
	view, err := s.inviteView(ctx, tx, row)
	if err != nil {
		internal()
		return
	}
	var assistantState map[string]any
	if assistant {
		assistantState, err = readObject(ctx, tx, `SELECT to_jsonb(a) FROM (SELECT snapshot,version FROM table_assistant_room WHERE room_id=$1) a`, roomID)
		if err != nil {
			internal()
			return
		}
	}
	if assistant {
		if err = queueAssistantEvent(ctx, tx, roomID, "friend.invited", assistantState, map[string]any{"inviteId": inviteID, "status": "pending", "recipientId": recipient}); err != nil {
			internal()
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	seen := map[string]bool{}
	for _, id := range []string{row["sender_id"].(string), owner, recipient} {
		if seen[id] {
			continue
		}
		seen[id] = true
		if err = s.events.publish(ctx, "rooms/invites/users/"+id, map[string]any{"type": "room.invite.created", "recipientId": id, "inviteId": inviteID, "status": "pending", "roomId": roomID}, false); err != nil {
			internal()
			return
		}
	}
	if assistant {
		s.flushAssistantEvents(ctx, roomID, 10)
	}
	writeJSON(w, 201, map[string]any{"invite": view})
}
