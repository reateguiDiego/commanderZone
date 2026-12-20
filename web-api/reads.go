package main

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

// Project only fields exposed by the existing PHP user serializers.
const userColumns = `id, display_name, public_handle, display_name_style_preset, display_name_style_text_color, avatar_type, avatar_preset, avatar_initial_letter, avatar_initial_background_color, avatar_initial_text_color, last_seen_at`

type userView struct {
	ID           string  `json:"id"`
	Name         string  `json:"display_name"`
	Handle       *string `json:"public_handle"`
	Preset       string  `json:"display_name_style_preset"`
	Color        *string `json:"display_name_style_text_color"`
	AvatarType   string  `json:"avatar_type"`
	AvatarPreset *string `json:"avatar_preset"`
	Letter       *string `json:"avatar_initial_letter"`
	Background   *string `json:"avatar_initial_background_color"`
	TextColor    *string `json:"avatar_initial_text_color"`
}

func valueOr(v *string, fallback string) string {
	if v != nil {
		return *v
	}
	return fallback
}
func (u userView) style() map[string]any {
	kind := "preset"
	if u.Preset == "plain" {
		kind = "plain"
	}
	result := map[string]any{"type": kind, "presetId": u.Preset}
	if u.Color != nil {
		result["textColor"] = *u.Color
	}
	return result
}
func (u userView) avatar() map[string]any {
	result := map[string]any{"type": u.AvatarType, "imageUrl": nil}
	switch u.AvatarType {
	case "preset":
		result["imageUrl"] = u.AvatarPreset
	case "upload":
		result["imageUrl"] = "/users/" + u.ID + "/avatar"
	case "initial":
		letter := "P"
		if name := strings.TrimSpace(u.Name); name != "" {
			r, _ := utf8.DecodeRuneInString(name)
			letter = strings.ToUpper(string(r))
		}
		result["initial"] = map[string]string{"letter": valueOr(u.Letter, letter), "backgroundColor": valueOr(u.Background, "#edcd83"), "textColor": valueOr(u.TextColor, "#16120a")}
	}
	return result
}
func (u userView) public(friend bool) map[string]any {
	result := map[string]any{"id": u.ID, "displayName": u.Name, "displayNameStyle": u.style(), "avatar": u.avatar()}
	if friend {
		result["username"] = username(u.Name)
		result["canonicalPath"] = "/community/users/" + escapePath(username(u.Name))
	}
	return result
}
func username(name string) string {
	value := strings.Join(strings.Fields(name), "-")
	if value == "" {
		return "Player"
	}
	return value
}
func escapePath(v string) string { return strings.ReplaceAll(url.QueryEscape(v), "+", "%20") }
func atom(t time.Time) string    { return t.UTC().Format("2006-01-02T15:04:05+00:00") }

func (s service) readMessages(ctx context.Context, id string) (any, error) {
	rows, err := s.db.Query(ctx, `WITH users AS (SELECT `+userColumns+` FROM app_user) SELECT m.id,m.subject,m.body,m.created_at,m.read_at, to_jsonb(u) FROM user_message m LEFT JOIN users u ON u.id=m.sender_id WHERE m.recipient_id=$1 ORDER BY m.created_at DESC LIMIT 50`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	data := []any{}
	for rows.Next() {
		var mid, subject, body string
		var created time.Time
		var read *time.Time
		var raw []byte
		if err = rows.Scan(&mid, &subject, &body, &created, &read, &raw); err != nil {
			return nil, err
		}
		sender := map[string]any{"id": "system", "displayName": "CommanderZone"}
		if len(raw) > 0 && string(raw) != "null" {
			var u userView
			if err = json.Unmarshal(raw, &u); err != nil {
				return nil, err
			}
			sender = u.public(false)
		}
		var readAt any
		if read != nil {
			readAt = atom(*read)
		}
		data = append(data, map[string]any{"id": mid, "subject": subject, "body": body, "createdAt": atom(created), "readAt": readAt, "sender": sender})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	var unread int64
	err = s.db.QueryRow(ctx, `SELECT count(*) FROM user_message WHERE recipient_id=$1 AND read_at IS NULL`, id).Scan(&unread)
	return map[string]any{"data": data, "unreadCount": unread}, err
}

func (s service) readFriends(ctx context.Context, id, path string) (any, error) {
	rows, err := s.db.Query(ctx, `WITH users AS (SELECT `+userColumns+` FROM app_user)
 SELECT f.id,f.status,f.created_at,f.updated_at,to_jsonb(a),to_jsonb(b),CASE WHEN friend.last_seen_at IS NULL OR friend.last_seen_at < (CURRENT_TIMESTAMP AT TIME ZONE 'UTC')-interval '5 minutes' THEN 'offline' WHEN EXISTS(SELECT 1 FROM room_player rp JOIN room r ON r.id=rp.room_id WHERE rp.user_id=friend.id AND r.status='started') THEN 'in_game' ELSE 'online' END
 FROM friendship f JOIN users a ON a.id=f.requester_id JOIN users b ON b.id=f.recipient_id JOIN users friend ON friend.id=CASE WHEN f.requester_id=$1 THEN f.recipient_id ELSE f.requester_id END
 WHERE ($2='/friends' AND f.status='accepted' AND (f.requester_id=$1 OR f.recipient_id=$1)) OR ($2='/friends/requests/incoming' AND f.status='pending' AND f.recipient_id=$1) OR ($2='/friends/requests/outgoing' AND f.status='pending' AND f.requester_id=$1)
 ORDER BY CASE WHEN $2='/friends' THEN f.updated_at ELSE f.created_at END DESC`, id, path)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	data := []any{}
	for rows.Next() {
		var fid, status, presence string
		var created, updated time.Time
		var ra, rb []byte
		var a, b userView
		if err = rows.Scan(&fid, &status, &created, &updated, &ra, &rb, &presence); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(ra, &a); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(rb, &b); err != nil {
			return nil, err
		}
		friend := a
		if a.ID == id {
			friend = b
		}
		view := friend.public(true)
		if path == "/friends" {
			view["presence"] = presence
		}
		data = append(data, map[string]any{"id": fid, "status": status, "createdAt": atom(created), "updatedAt": atom(updated), "requester": a.public(true), "recipient": b.public(true), "friend": view})
	}
	return map[string]any{"data": data}, rows.Err()
}

func (s service) searchFriends(ctx context.Context, id, query string) (any, error) {
	data := []any{}
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < 2 {
		return map[string]any{"data": data}, nil
	}
	rows, err := s.db.Query(ctx, `WITH users AS (SELECT `+userColumns+` FROM app_user) SELECT to_jsonb(u),f.status FROM users u LEFT JOIN friendship f ON f.relation_key=CASE WHEN u.id<$1 THEN u.id||':'||$1 ELSE $1||':'||u.id END WHERE lower(u.display_name) LIKE $2 AND u.id<>$1 AND lower(u.display_name)<>'commanderzone' ORDER BY u.display_name LIMIT 8`, id, "%"+strings.ToLower(query)+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var status *string
		var u userView
		if err = rows.Scan(&raw, &status); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &u); err != nil {
			return nil, err
		}
		name := username(u.Name)
		data = append(data, map[string]any{"id": u.ID, "username": name, "canonicalPath": "/community/users/" + escapePath(name), "displayName": u.Name, "displayNameStyle": u.style(), "friendshipStatus": status})
	}
	return map[string]any{"data": data}, rows.Err()
}
