package main

import (
	"context"
	"net/mail"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminMessageRendering(t *testing.T) {
	body := "## Update\n\n[Decks](/decks) [bad](javascript:alert)\n\n- Item\n---\n![Image](data:image/png;base64,aGVsbG8=)\n<strong>text</strong>"
	rendered := renderAdminEmail("Notice", body, "https://example.test")
	for _, expected := range []string{"<h1", "<h2", "<ul", "<hr", `href="https://example.test/decks"`, `src="cid:admin-message-image-1@commanderzone"`, "&lt;strong&gt;"} {
		if !strings.Contains(rendered.html, expected) {
			t.Fatal(expected)
		}
	}
	if strings.Contains(rendered.html, `href="javascript:`) || len(rendered.images) != 1 {
		t.Fatal("unsafe or missing image")
	}
	message, err := adminEmailMIME(mail.Address{Address: "sender@example.test"}, mail.Address{Address: "target@example.test"}, "Notice", body, rendered)
	if err != nil || !strings.Contains(message, "multipart/related") || !strings.Contains(message, "Content-Id: <admin-message-image-1@commanderzone>") {
		t.Fatal(err, message)
	}
}
func TestAdminMessageValidation(t *testing.T) {
	payload := map[string]any{"recipientId": "all", "subject": "Notice", "body": "Text", "sendEmail": true}
	if input, msg := parseAdminMessage(payload); msg != "" || input.delivery != "both" {
		t.Fatal(input, msg)
	}
	payload["delivery"] = "email"
	if input, msg := parseAdminMessage(payload); msg != "" || input.delivery != "email" {
		t.Fatal(input, msg)
	}
	payload["subject"] = "Header\r\nBcc: other"
	if _, msg := parseAdminMessage(payload); msg == "" {
		t.Fatal("header injection accepted")
	}
}
func TestAdminMessageDatabaseInsert(t *testing.T) {
	dsn := os.Getenv("AUTH_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("AUTH_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	now := time.Now().UTC().Truncate(time.Second)
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',$4,$4)`, id, id+"@example.test", id[len(id)-20:], now)
	if err != nil {
		t.Fatal(err)
	}
	recipients, err := adminMessageRecipients(ctx, tx, id, now)
	if err != nil || len(recipients) != 1 {
		t.Fatal(recipients, err)
	}
	if err = insertAdminMessages(ctx, tx, id, recipients, adminMessageInput{subject: "Notice", body: "Body"}, now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM user_message WHERE recipient_id=$1 AND sender_id=$1 AND subject='Notice' AND read_at IS NULL`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
