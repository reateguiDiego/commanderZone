package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func isMessageRead(method, path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return method == http.MethodPost && len(parts) == 3 && parts[0] == "messages" && parts[1] != "" && parts[2] == "read"
}

type publisher struct {
	endpoint string
	secret   []byte
	client   *http.Client
}

func (p publisher) publish(ctx context.Context, topic string, data map[string]any, private bool) error {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{"exp": time.Now().Add(time.Minute).Unix(), "mercure": map[string]any{"publish": []string{topic}}})
	token := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, p.secret)
	mac.Write([]byte(token))
	token += "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	form := url.Values{"topic": {topic}, "data": {string(body)}}
	if private {
		form.Set("private", "on")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errors.New("Mercure publish failed")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-CZ-Backend", "go")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func (s service) markMessageRead(ctx context.Context, w http.ResponseWriter, userID, messageID string) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	defer tx.Rollback(context.Background())
	var mid, subject, body string
	var created, read time.Time
	var raw []byte
	err = tx.QueryRow(ctx, `WITH updated AS (UPDATE user_message SET read_at=COALESCE(read_at,CURRENT_TIMESTAMP AT TIME ZONE 'UTC') WHERE id=$1 AND recipient_id=$2 RETURNING *), users AS (SELECT `+userColumns+` FROM app_user) SELECT m.id,m.subject,m.body,m.created_at,m.read_at,to_jsonb(u) FROM updated m LEFT JOIN users u ON u.id=m.sender_id`, messageID, userID).Scan(&mid, &subject, &body, &created, &read, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "Message not found."})
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	sender := map[string]any{"id": "system", "displayName": "CommanderZone"}
	if len(raw) > 0 && string(raw) != "null" {
		var u userView
		if err = json.Unmarshal(raw, &u); err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return
		}
		sender = u.public(false)
	}
	var unread int64
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM user_message WHERE recipient_id=$1 AND read_at IS NULL`, userID).Scan(&unread); err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if err = tx.Commit(ctx); err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	if err = s.events.publish(ctx, "messages/users/"+userID, map[string]any{"type": "message.list.changed"}, true); err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	writeJSON(w, 200, map[string]any{"message": map[string]any{"id": mid, "subject": subject, "body": body, "createdAt": atom(created), "readAt": atom(read), "sender": sender}, "unreadCount": unread})
}
