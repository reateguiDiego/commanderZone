package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type adminMessageInput struct{ recipient, subject, body, delivery string }

func parseAdminMessage(payload map[string]any) (adminMessageInput, string) {
	input := adminMessageInput{recipient: strings.TrimSpace(deckString(payload["recipientId"])), subject: strings.TrimSpace(deckString(payload["subject"])), body: strings.TrimSpace(deckString(payload["body"]))}
	if input.recipient == "" {
		return input, "recipientId is required."
	}
	if input.subject == "" || utf8.RuneCountInString(input.subject) > 30 || strings.ContainsAny(input.subject, "\r\n\x00") {
		return input, "Subject is required and must be 30 characters or fewer."
	}
	if input.body == "" || utf8.RuneCountInString(input.body) > 200000 || strings.ContainsRune(input.body, 0) {
		return input, "Message is required and must be 200000 characters or fewer."
	}
	value := payload["delivery"]
	if value == nil {
		legacy := payload["sendEmail"]
		if legacy == nil {
			legacy = false
		}
		send, ok := legacy.(bool)
		if !ok {
			return input, "sendEmail must be a boolean."
		}
		input.delivery = "internal"
		if send {
			input.delivery = "both"
		}
	} else {
		delivery, ok := value.(string)
		if !ok || !profileMember(delivery, "internal|email|both") {
			return input, "delivery must be one of: internal, email, both."
		}
		input.delivery = delivery
	}
	return input, ""
}

type adminMessageRecipient struct{ id, email, name string }

func adminMessageRecipients(ctx context.Context, q queryer, recipient string, now time.Time) ([]adminMessageRecipient, error) {
	sql := `SELECT id,email,display_name FROM app_user`
	args := []any{}
	switch recipient {
	case "all":
	case "never_connected":
		sql += " WHERE last_seen_at IS NULL"
	case "recently_connected":
		sql += " WHERE last_seen_at BETWEEN $1 AND $2"
		args = append(args, now.AddDate(0, 0, -7), now)
	case "recently_created":
		sql += " WHERE created_at BETWEEN $1 AND $2"
		args = append(args, now.AddDate(0, 0, -7), now)
	case "tier_0", "tier_1", "tier_2", "tier_3":
		tier := strings.ReplaceAll(recipient, "_", "")
		if tier == "tier0" {
			tier = "none"
		}
		sql += " WHERE premium_tier=$1"
		args = append(args, tier)
	default:
		sql += " WHERE id=$1"
		args = append(args, recipient)
	}
	rows, err := q.Query(ctx, sql+" ORDER BY display_name,id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []adminMessageRecipient{}
	for rows.Next() {
		var r adminMessageRecipient
		if err = rows.Scan(&r.id, &r.email, &r.name); err != nil {
			return nil, err
		}
		result = append(result, r)
	}
	return result, rows.Err()
}
func insertAdminMessages(ctx context.Context, tx pgx.Tx, actor string, recipients []adminMessageRecipient, input adminMessageInput, now time.Time) error {
	ids := make([]string, len(recipients))
	messageIDs := make([]string, len(recipients))
	for i, r := range recipients {
		uid, err := deckUUID()
		if err != nil {
			return err
		}
		ids[i] = r.id
		messageIDs[i] = uid
	}
	_, err := tx.Exec(ctx, `INSERT INTO user_message(id,sender_id,recipient_id,subject,body,created_at) SELECT messages.id,$1,messages.recipient,$2,$3,$4 FROM unnest($5::text[],$6::text[]) AS messages(id,recipient)`, actor, input.subject, input.body, now, messageIDs, ids)
	return err
}
func (s service) notifyAdminMessages(ctx context.Context, recipients []adminMessageRecipient) {
	if s.events.endpoint == "" {
		return
	}
	// Bounded parallelism avoids one hub request per recipient serially.
	jobs := make(chan string)
	var workers sync.WaitGroup
	for i := 0; i < min(16, len(recipients)); i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for id := range jobs {
				if err := s.events.publish(ctx, "messages/users/"+id, map[string]any{"type": "message.list.changed"}, true); err != nil {
					log.Print("administrative message invalidation failed")
				}
			}
		}()
	}
	for _, r := range recipients {
		select {
		case jobs <- r.id:
		case <-ctx.Done():
			close(jobs)
			workers.Wait()
			return
		}
	}
	close(jobs)
	workers.Wait()
}
func (s service) adminSendMessages(w http.ResponseWriter, r *http.Request, principal adminPrincipal) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func(err error) {
		log.Printf("administrative message operation failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 2<<20))
	if err != nil {
		bad(400, "Invalid request.")
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	input, message := parseAdminMessage(payload)
	if message != "" {
		bad(400, message)
		return
	}
	sendsEmail := input.delivery != "internal"
	sendsInternal := input.delivery != "email"
	fallback := func() {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		r.ContentLength = int64(len(raw))
		s.fallback.ServeHTTP(w, r)
	}
	if sendsEmail && s.registrationMail == nil {
		fallback()
		return
	}
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail(err)
		return
	}
	if !eligible {
		fallback()
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, `SELECT id FROM app_user WHERE id=$1 FOR UPDATE`, principal.id); err != nil {
		fail(err)
		return
	}
	principal, err = loadAdminPrincipal(ctx, tx, principal.id)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(401, "Authentication required.")
		return
	}
	if err != nil {
		fail(err)
		return
	}
	if !principal.canManageAdminActions() {
		bad(403, "Admin access is required.")
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	recipients, err := adminMessageRecipients(ctx, tx, input.recipient, now)
	if err != nil {
		fail(err)
		return
	}
	if len(recipients) == 0 {
		bad(404, "Recipient not found.")
		return
	}
	if sendsInternal {
		if err = insertAdminMessages(ctx, tx, principal.id, recipients, input, now); err != nil {
			fail(err)
			return
		}
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	if sendsInternal {
		s.notifyAdminMessages(ctx, recipients)
	}
	if sendsEmail {
		rendered := renderAdminEmail(input.subject, input.body, s.registrationMail.publicURL)
		from := mail.Address{Name: s.registrationMail.name, Address: s.registrationMail.from}
		for _, recipient := range recipients {
			if err = ctx.Err(); err != nil {
				fail(err)
				return
			}
			message, err := adminEmailMIME(from, mail.Address{Name: recipient.name, Address: recipient.email}, input.subject, input.body, rendered)
			if err != nil {
				fail(err)
				return
			}
			if err = s.registrationMail.sendRaw(recipient.email, message); err != nil {
				fail(err)
				return
			}
		}
	}
	writeJSON(w, 201, map[string]int{"sent": len(recipients)})
}
