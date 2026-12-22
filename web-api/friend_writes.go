package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

func friendMutation(method, path string) string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if method == http.MethodPost && path == "/friends/requests" {
		return "request"
	}
	if len(parts) == 4 && parts[0] == "friends" && parts[1] == "requests" && method == http.MethodPost && (parts[3] == "accept" || parts[3] == "decline") {
		return parts[3]
	}
	if method == http.MethodDelete && len(parts) == 3 && parts[0] == "friends" && parts[1] == "requests" {
		return "cancel"
	}
	if method == http.MethodDelete && len(parts) == 2 && parts[0] == "friends" {
		return "remove"
	}
	return ""
}

func (s service) mutateFriend(ctx context.Context, w http.ResponseWriter, r *http.Request, userID, action string) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	internal := func() { fail(500, "Internal server error.") }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	var friendID, friendshipID string
	status := 204
	listPath := ""
	switch action {
	case "request":
		var payload struct {
			UserID string `json:"userId"`
		}
		_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&payload)
		friendID = strings.TrimSpace(payload.UserID)
		if friendID == "" {
			fail(400, "userId is required.")
			return
		}
		var name string
		err = tx.QueryRow(ctx, `SELECT display_name FROM app_user WHERE id=$1`, friendID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) || strings.TrimSpace(name) == "CommanderZone" {
			fail(404, "User not found.")
			return
		}
		if err != nil {
			internal()
			return
		}
		if friendID == userID {
			fail(400, "You cannot send a friend request to yourself.")
			return
		}
		err = tx.QueryRow(ctx, `INSERT INTO friendship(id,requester_id,recipient_id,relation_key,status,created_at,updated_at) VALUES(gen_random_uuid()::text,$1,$2,least($1::varchar,$2::varchar)||':'||greatest($1::varchar,$2::varchar),'pending',CURRENT_TIMESTAMP AT TIME ZONE 'UTC',CURRENT_TIMESTAMP AT TIME ZONE 'UTC') ON CONFLICT(relation_key) DO UPDATE SET requester_id=EXCLUDED.requester_id,recipient_id=EXCLUDED.recipient_id,status='pending',updated_at=EXCLUDED.updated_at WHERE friendship.status NOT IN ('pending','accepted','blocked') RETURNING id`, userID, friendID).Scan(&friendshipID)
		if errors.Is(err, pgx.ErrNoRows) {
			fail(409, "Friendship already exists.")
			return
		}
		status = 201
		listPath = "/friends/requests/outgoing"
	case "accept":
		friendshipID = parts[2]
		err = tx.QueryRow(ctx, `UPDATE friendship SET status='accepted',updated_at=CURRENT_TIMESTAMP AT TIME ZONE 'UTC' WHERE id=$1 AND recipient_id=$2 AND status='pending' RETURNING requester_id`, friendshipID, userID).Scan(&friendID)
		status = 200
		listPath = "/friends"
	case "decline":
		err = tx.QueryRow(ctx, `DELETE FROM friendship WHERE id=$1 AND recipient_id=$2 AND status='pending' RETURNING requester_id`, parts[2], userID).Scan(&friendID)
	case "cancel":
		err = tx.QueryRow(ctx, `DELETE FROM friendship WHERE id=$1 AND requester_id=$2 AND status='pending' RETURNING recipient_id`, parts[2], userID).Scan(&friendID)
	case "remove":
		friendID = parts[1]
		var exists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE id=$1)`, friendID).Scan(&exists)
		if err != nil {
			internal()
			return
		}
		if !exists {
			fail(404, "User not found.")
			return
		}
		err = tx.QueryRow(ctx, `DELETE FROM friendship WHERE status='accepted' AND ((requester_id=$1 AND recipient_id=$2) OR (requester_id=$2 AND recipient_id=$1)) RETURNING id`, userID, friendID).Scan(&friendshipID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		message := "Friend request not found."
		if action == "remove" {
			message = "Friendship not found."
		}
		fail(404, message)
		return
	}
	if err != nil {
		internal()
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	for _, id := range []string{userID, friendID} {
		if err = s.events.publish(ctx, "friends/users/"+id, map[string]any{"type": "friend.list.changed", "userId": id}, false); err != nil {
			internal()
			return
		}
	}
	if status == 204 {
		w.Header().Set("X-CZ-Backend", "go")
		w.WriteHeader(204)
		return
	}
	result, err := s.readFriends(ctx, userID, listPath)
	if err != nil {
		internal()
		return
	}
	for _, item := range result.(map[string]any)["data"].([]any) {
		if item.(map[string]any)["id"] == friendshipID {
			writeJSON(w, status, map[string]any{"friendship": item})
			return
		}
	}
	internal()
}

