package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/mail"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func (s service) contact(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	var payload map[string]any
	if err != nil || json.Unmarshal(raw, &payload) != nil {
		fail(400, "name, email, subject and message are required and must be valid.")
		return
	}
	name := strings.TrimSpace(deckString(payload["name"]))
	email := strings.ToLower(strings.TrimSpace(deckString(payload["email"])))
	subject := strings.TrimSpace(deckString(payload["subject"]))
	message := strings.TrimSpace(deckString(payload["message"]))
	if name == "" || utf8.RuneCountInString(name) > 30 || !validRegistrationEmail(email) || subject == "" || utf8.RuneCountInString(subject) > 30 || message == "" || utf8.RuneCountInString(message) > 500 || strings.ContainsAny(name+subject, "\r\n\x00") {
		fail(400, "name, email, subject and message are required and must be valid.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	ip, _, _ := visitIP(r)
	now := time.Now().UTC().Truncate(time.Second)
	scopes := []authThrottleScope{{"contact-ip", ip, 5}, {"contact-email", email, 3}}
	limited, err := consumeAuthThrottle(ctx, tx, now, scopes)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	if limited {
		retry := 1
		for _, scope := range scopes {
			var start time.Time
			err = tx.QueryRow(ctx, `SELECT window_started_at FROM auth_request_throttle WHERE scope=$1 AND identifier=$2 AND window_started_at>$3`, scope.scope, scope.key, now.Add(-15*time.Minute)).Scan(&start)
			if err == pgx.ErrNoRows {
				continue
			}
			if err != nil {
				fail(500, "Internal server error.")
				return
			}
			retry = max(retry, int(start.Add(15*time.Minute).Sub(now)/time.Second))
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, 429, map[string]any{"error": "Too many contact requests. Please try again later.", "retryAfterSeconds": retry})
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(500, "Internal server error.")
		return
	}
	inbox := strings.TrimSpace(os.Getenv("CONTACT_INBOX_ADDRESS"))
	if inbox == "" {
		inbox = "info.dev.sunrise@gmail.com"
	}
	if s.registrationMail == nil || !validRegistrationEmail(inbox) {
		fail(503, "We could not send your message right now. Please try again later.")
		return
	}
	m := s.registrationMail
	body := fmt.Sprintf("Name: %s\nEmail: %s\nSubject: %s\n\nMessage:\n%s", name, email, subject, message)
	from := (&mail.Address{Name: m.name, Address: m.from}).String()
	reply := (&mail.Address{Name: name, Address: email}).String()
	mailBody := fmt.Sprintf("From: %s\r\nTo: %s\r\nReply-To: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", from, inbox, reply, mime.QEncoding.Encode("UTF-8", "CommanderZone contact - "+subject), strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n"))
	if err = m.sendRaw(inbox, mailBody); err != nil {
		fail(503, "We could not send your message right now. Please try again later.")
		return
	}
	writeJSON(w, 202, map[string]bool{"accepted": true})
}
