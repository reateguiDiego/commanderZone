package main

import (
	"context"
	"net/http"
	"strings"
)

func inviteReadPath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return path == "/rooms/invites/incoming" || (len(parts) == 3 && parts[0] == "rooms" && parts[2] == "invites")
}
func (s service) inviteView(ctx context.Context, q queryer, row map[string]any) (map[string]any, error) {
	out := project(row, "id status")
	out["createdAt"] = date(row["created_at"])
	out["updatedAt"] = date(row["updated_at"])
	var err error
	out["room"], err = s.roomView(ctx, q, row["room_id"].(string))
	if err != nil {
		return nil, err
	}
	for _, side := range []string{"sender", "recipient"} {
		u, err := readObject(ctx, q, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+` FROM app_user WHERE id=$1) u`, row[side+"_id"])
		if err != nil {
			return nil, err
		}
		v, err := userFromRow(u)
		if err != nil {
			return nil, err
		}
		out[side] = v.public(false)
	}
	return out, nil
}
func (s service) readInvites(ctx context.Context, w http.ResponseWriter, r *http.Request, userID string) bool {
	sql := `SELECT to_jsonb(i) FROM room_invite i WHERE recipient_id=$1 AND status='pending' ORDER BY created_at DESC`
	arg := userID
	if r.URL.Path != "/rooms/invites/incoming" {
		roomID := strings.Split(r.URL.Path, "/")[2]
		var exists, member bool
		if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room WHERE id=$1), EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2)`, roomID, userID).Scan(&exists, &member); err != nil {
			return false
		}
		if !exists {
			writeJSON(w, 404, map[string]string{"error": "Room not found."})
			return true
		}
		if !member {
			writeJSON(w, 403, map[string]string{"error": "Room access denied."})
			return true
		}
		sql = `SELECT to_jsonb(i) FROM room_invite i WHERE room_id=$1 AND status='pending' ORDER BY created_at DESC`
		arg = roomID
	}
	rows, err := readObjects(ctx, s.db, sql, arg)
	if err != nil {
		return false
	}
	data := []any{}
	for _, row := range rows {
		v, err := s.inviteView(ctx, s.db, row)
		if err != nil {
			return false
		}
		data = append(data, v)
	}
	writeJSON(w, 200, map[string]any{"data": data})
	return true
}
