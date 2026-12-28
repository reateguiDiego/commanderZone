package main

import (
	"context"
	"crypto/rand"
	"crypto/sha512"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const registrationWelcome = "Welcome to CommanderZone!\n\nThe website is still under construction, so you may find rough edges while we finish the core experience.\n\nWe are working to ship CommanderZone 1.0 soon.\nThanks for joining early and helping us shape it.\n\nIf you want to tell us something or share suggestions, you can reach us through [Contact](/contact).\n\n![Ms. Bumbleflower](https://api.scryfall.com/cards/blc/103?format=image&version=art_crop)\n\nCommanderZone"
const registrationError = "email, user name with 2-20 chars and password must be at least 8 chars and include at least one lowercase letter, one uppercase letter, one number, and one special character."
const verificationError = "Invalid or expired email verification token."

func validRegistrationEmail(email string) bool {
	a, err := mail.ParseAddress(email)
	_, domain, ok := strings.Cut(email, "@")
	return err == nil && a.Address == email && len(email) <= 180 && ok && strings.Contains(domain, ".")
}
func validRegistrationName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 2 && n <= 20 && !strings.ContainsRune(name, 0)
}
func validRegistrationPassword(p string) bool {
	if utf8.RuneCountInString(p) < 8 || len(p) > 4096 {
		return false
	}
	var lower, upper, digit, special bool
	for _, c := range p {
		switch {
		case c >= 'a' && c <= 'z':
			lower = true
		case c >= 'A' && c <= 'Z':
			upper = true
		case c >= '0' && c <= '9':
			digit = true
		default:
			special = true
		}
	}
	return lower && upper && digit && special
}
func registrationPassword(p string) (string, error) {
	if len(p) > 72 || strings.ContainsRune(p, 0) {
		sum := sha512.Sum512([]byte(p))
		p = base64.StdEncoding.EncodeToString(sum[:])[:72]
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(p), 13)
	return strings.Replace(string(hash), "$2a$", "$2y$", 1), err
}

type registrationMail struct {
	addr, from, name, publicURL string
	auth                        smtp.Auth
}

func loadRegistrationMail() *registrationMail {
	d, err := url.Parse(os.Getenv("MAILER_DSN"))
	if err != nil || d.Scheme != "smtp" || d.Hostname() == "" {
		return nil
	}
	port := d.Port()
	if port == "" {
		port = "25"
	}
	m := &registrationMail{addr: net.JoinHostPort(d.Hostname(), port), from: os.Getenv("MAILER_FROM_ADDRESS"), name: os.Getenv("MAILER_FROM_NAME"), publicURL: strings.TrimRight(strings.TrimSpace(os.Getenv("AUTH_PUBLIC_APP_URL")), "/")}
	if !validRegistrationEmail(m.from) || m.publicURL == "" {
		return nil
	}
	if d.User != nil {
		p, _ := d.User.Password()
		m.auth = smtp.PlainAuth("", d.User.Username(), p, d.Hostname())
	}
	return m
}
func (m *registrationMail) send(email, subject, body string) error {
	from := (&mail.Address{Name: m.name, Address: m.from}).String()
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n%s\r\n", from, email, subject, strings.ReplaceAll(body, "\n", "\r\n"))
	if subject == "Welcome" {
		boundary := "commanderzone-welcome-alt"
		paragraphs := strings.Split(registrationWelcome, "\n\n")
		for i, p := range paragraphs {
			if strings.HasPrefix(p, "![") {
				paragraphs[i] = "<figure><img src=\"https://api.scryfall.com/cards/blc/103?format=image&amp;version=art_crop\" alt=\"Ms. Bumbleflower\" style=\"max-width:100%;max-height:320px\"><figcaption>Ms. Bumbleflower</figcaption></figure>"
			} else {
				paragraphs[i] = "<p>" + strings.ReplaceAll(html.EscapeString(p), "\n", "<br>") + "</p>"
				paragraphs[i] = strings.ReplaceAll(paragraphs[i], "[Contact](/contact)", "<a href=\""+html.EscapeString(m.publicURL)+"/contact\" style=\"color:#f1c84b\">Contact</a>")
			}
		}
		rendered := "<!doctype html><html lang=\"en\"><body style=\"background:#111;color:#d7d7d7;font-family:Arial,sans-serif\"><div style=\"max-width:600px;margin:auto;background:#1c1c1c;padding:28px\"><div style=\"color:#f1c84b\">CommanderZone</div><h1>Welcome</h1>" + strings.Join(paragraphs, "") + "</div></body></html>"
		message = fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: multipart/alternative; boundary=%s\r\n\r\n--%s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\n%s\r\n--%s\r\nContent-Type: text/html; charset=UTF-8\r\n\r\n%s\r\n--%s--\r\n", from, email, subject, boundary, boundary, strings.ReplaceAll(body, "\n", "\r\n"), boundary, rendered, boundary)
	}
	return m.sendRaw(email, message)
}
func (m *registrationMail) sendRaw(email, message string) error {
	conn, err := net.DialTimeout("tcp", m.addr, 5*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	host, _, _ := net.SplitHostPort(m.addr)
	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err = client.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return err
		}
	}
	if m.auth != nil {
		if err = client.Auth(m.auth); err != nil {
			return err
		}
	}
	if err = client.Mail(m.from); err != nil {
		return err
	}
	if err = client.Rcpt(email); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err = io.WriteString(writer, message); err != nil {
		return err
	}
	if err = writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}
func (s service) registrationAudit(event, email, id string) {
	log.Printf("security.audit event=%s emailHash=%s userId=%s", event, loginHash(s.loginConfig.appSecret, email), id)
}
func (s service) sendVerification(email, id, token string) {
	err := s.registrationMail.send(email, "CommanderZone - Verify your email", "Welcome to CommanderZone.\n\nPlease verify your email to secure your account.\nVerification link: "+s.registrationMail.publicURL+"/email-verification?token="+url.QueryEscape(token))
	event := "auth.mail.email_verification.sent"
	if err != nil {
		event = "auth.mail.email_verification.failed"
	}
	s.registrationAudit(event, email, id)
}
func (s service) issueVerification(ctx context.Context, tx pgx.Tx, r *http.Request, id, email string, now time.Time) (string, error) {
	return s.issueEmailVerification(ctx, tx, r, id, email, "register", now)
}
func (s service) issueEmailVerification(ctx context.Context, tx pgx.Tx, r *http.Request, id, email, purpose string, now time.Time) (string, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	uid, err := deckUUID()
	if err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `UPDATE email_verification_token SET used_at=$2,updated_at=$2 WHERE user_id=$1 AND purpose=$3 AND used_at IS NULL AND expires_at>$2`, id, now, purpose)
	if err != nil {
		return "", err
	}
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	agent := []rune(r.UserAgent())
	if len(agent) > 255 {
		agent = agent[:255]
	}
	_, err = tx.Exec(ctx, `INSERT INTO email_verification_token(id,user_id,token_hash,email,purpose,expires_at,created_at,updated_at,request_ip,request_user_agent) VALUES($1,$2,$3,$4,$9,$5,$6,$6,NULLIF($7,''),NULLIF($8,''))`, uid, id, loginHash(s.loginConfig.appSecret, token), email, now.Add(24*time.Hour), now, ip, string(agent), purpose)
	return token, err
}
func (s service) registration(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func(err error) {
		log.Printf("registration operation failed: %T", err)
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
	}
	bad := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	path := r.URL.Path
	if r.Method == "GET" {
		email := path == "/auth/email-availability"
		value := strings.TrimSpace(r.URL.Query().Get("displayName"))
		field := "display_name"
		valid := validRegistrationName(value)
		if email {
			value = strings.TrimSpace(r.URL.Query().Get("email"))
			field = "email"
			valid = validRegistrationEmail(value)
		}
		exists := false
		if valid {
			if err := s.db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM app_user WHERE lower("+field+")=$1)", strings.ToLower(value)).Scan(&exists); err != nil {
				fail(err)
				return
			}
		}
		writeJSON(w, 200, map[string]bool{"available": valid && !exists})
		return
	}
	var payload map[string]any
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		bad(400, "Invalid request.")
		return
	}
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	email := strings.ToLower(strings.TrimSpace(deckString(payload["email"])))
	name := strings.TrimSpace(deckString(payload["displayName"]))
	password := deckString(payload["password"])
	if path == "/auth/register" && (!validRegistrationEmail(email) || !validRegistrationName(name) || !validRegistrationPassword(password)) {
		bad(400, registrationError)
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail(err)
		return
	}
	defer tx.Rollback(context.Background())
	now := time.Now().UTC().Truncate(time.Second)
	lock := func(key string) error {
		_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key)
		return err
	}
	debug := func(result map[string]any, token string) {
		if os.Getenv("APP_ENV") == "test" {
			result["emailVerificationToken"] = token
		}
	}
	if path == "/auth/register" {
		for _, key := range []string{"auth.email:" + email, "auth.name:" + strings.ToLower(name), "auth.handle:" + username(name)} {
			if err = lock(key); err != nil {
				fail(err)
				return
			}
		}
		var emailExists, nameExists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE lower(email)=$1),EXISTS(SELECT 1 FROM app_user WHERE lower(display_name)=$2 OR public_handle=$3)`, email, strings.ToLower(name), username(name)).Scan(&emailExists, &nameExists)
		if err != nil {
			fail(err)
			return
		}
		if emailExists {
			bad(409, "Email is already registered.")
			return
		}
		if nameExists {
			bad(409, "User name is already taken.")
			return
		}
		hash, err := registrationPassword(password)
		if err != nil {
			fail(err)
			return
		}
		id, err := deckUUID()
		if err != nil {
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO app_user(id,email,display_name,public_handle,password,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$6)`, id, email, name, username(name), hash, now)
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				if pe.ConstraintName == "uniq_user_email" {
					bad(409, "Email is already registered.")
				} else {
					bad(409, "User name is already taken.")
				}
				return
			}
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_USER')`, id)
		if err != nil {
			fail(err)
			return
		}
		mid, err := deckUUID()
		if err != nil {
			fail(err)
			return
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_message(id,recipient_id,subject,body,created_at) VALUES($1,$2,'Welcome',$3,$4)`, mid, id, registrationWelcome, now)
		if err != nil {
			fail(err)
			return
		}
		token, err := s.issueVerification(ctx, tx, r, id, email, now)
		if err != nil {
			fail(err)
			return
		}
		user, err := s.fullUser(ctx, tx, id)
		if err != nil {
			fail(err)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			fail(err)
			return
		}
		s.registrationAudit("auth.registered", email, id)
		if s.events.endpoint != "" {
			if err = s.events.publish(ctx, "messages/users/"+id, map[string]any{"type": "message.list.changed"}, true); err != nil {
				log.Print("registration message event failed")
			}
		}
		event := "auth.mail.registration_welcome.sent"
		if s.registrationMail.send(email, "Welcome", registrationWelcome) != nil {
			event = "auth.mail.registration_welcome.failed"
		}
		s.registrationAudit(event, email, id)
		s.sendVerification(email, id, token)
		result := map[string]any{"user": user, "verificationRequired": true}
		debug(result, token)
		writeJSON(w, 201, result)
		return
	}
	if path == "/auth/email-verification/request" {
		accepted := map[string]any{"accepted": true}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		limited, err := consumeVerificationThrottle(ctx, tx, ip, email, now)
		if err != nil {
			fail(err)
			return
		}
		if limited || !validRegistrationEmail(email) {
			if err = tx.Commit(ctx); err != nil {
				fail(err)
				return
			}
			writeJSON(w, 202, accepted)
			return
		}
		var id string
		err = tx.QueryRow(ctx, `SELECT id FROM app_user WHERE email=$1 AND email_verified_at IS NULL FOR UPDATE`, email).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			if err = tx.Commit(ctx); err != nil {
				fail(err)
				return
			}
			writeJSON(w, 202, accepted)
			return
		}
		if err != nil {
			fail(err)
			return
		}
		token, err := s.issueVerification(ctx, tx, r, id, email, now)
		if err != nil {
			fail(err)
			return
		}
		if err = tx.Commit(ctx); err != nil {
			fail(err)
			return
		}
		s.registrationAudit("auth.email_verification.requested", email, id)
		s.sendVerification(email, id, token)
		debug(accepted, token)
		writeJSON(w, 202, accepted)
		return
	}
	token := strings.TrimSpace(deckString(payload["token"]))
	if token == "" {
		bad(400, "token is required.")
		return
	}
	hash := loginHash(s.loginConfig.appSecret, token)
	var id, current string
	var pending *string
	err = tx.QueryRow(ctx, `SELECT u.id,u.email,u.pending_email FROM app_user u JOIN email_verification_token t ON t.user_id=u.id WHERE t.token_hash=$1 FOR UPDATE OF u`, hash).Scan(&id, &current, &pending)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(400, verificationError)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	var target, purpose string
	err = tx.QueryRow(ctx, `SELECT email,purpose FROM email_verification_token WHERE token_hash=$1 AND used_at IS NULL AND expires_at>$2 FOR UPDATE`, hash, now).Scan(&target, &purpose)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(400, verificationError)
		return
	}
	if err != nil {
		fail(err)
		return
	}
	if purpose == "email_change" {
		if pending == nil || *pending != target {
			bad(400, verificationError)
			return
		}

		var exists bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE lower(email)=$1 AND id<>$2)`, target, id).Scan(&exists)
		if err != nil {
			fail(err)
			return
		}
		if exists {
			bad(409, "Email is already registered.")
			return
		}
		_, err = tx.Exec(ctx, `UPDATE app_user SET email=$2,pending_email=NULL,email_verified_at=$3,updated_at=$3 WHERE id=$1`, id, target, now)
	} else {
		if strings.ToLower(current) != target {
			bad(400, verificationError)
			return
		}
		_, err = tx.Exec(ctx, `UPDATE app_user SET email_verified_at=$2,updated_at=$2 WHERE id=$1`, id, now)
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			bad(409, "Email is already registered.")
			return
		}
		fail(err)
		return
	}
	_, err = tx.Exec(ctx, `UPDATE email_verification_token SET used_at=$2,updated_at=$2 WHERE token_hash=$1`, hash, now)
	if err != nil {
		fail(err)
		return
	}
	refresh, err := s.loginConfig.issueRefreshSession(ctx, tx, r, id, now, false)
	if err != nil {
		fail(err)
		return
	}
	user, err := s.fullUser(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	roles, err := loginRoles(ctx, tx, id)
	if err != nil {
		fail(err)
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail(err)
		return
	}
	s.registrationAudit("auth.email_verification.completed", target, id)
	s.activity.invalidate(id)
	s.loginConfig.setSessionCookie(w, r, refresh, now)
	writeJSON(w, 200, map[string]any{"verified": true, "user": user, "token": loginJWT(s.secret, id, roles, now, s.loginConfig.accessTTL)})
}

type authThrottleScope struct {
	scope, key string
	limit      int
}

func consumeVerificationThrottle(ctx context.Context, tx pgx.Tx, ip, email string, now time.Time) (bool, error) {
	return consumeAuthThrottle(ctx, tx, now, []authThrottleScope{{"email-verification-request-ip", ip, 5}, {"email-verification-request-email", email, 3}})
}
func consumeAuthThrottle(ctx context.Context, tx pgx.Tx, now time.Time, scopes []authThrottleScope) (bool, error) {
	for _, v := range scopes {
		if v.key == "" || utf8.RuneCountInString(v.key) > 191 {
			continue
		}
		_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, v.scope+":"+v.key)
		if err != nil {
			return false, err
		}
		var hits int
		err = tx.QueryRow(ctx, `SELECT hits FROM auth_request_throttle WHERE scope=$1 AND identifier=$2 AND window_started_at>$3 FOR UPDATE`, v.scope, v.key, now.Add(-15*time.Minute)).Scan(&hits)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		if hits >= v.limit {
			return true, nil
		}
	}
	for _, v := range scopes {
		if v.key == "" || utf8.RuneCountInString(v.key) > 191 {
			continue
		}
		id, err := deckUUID()
		if err != nil {
			return false, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO auth_request_throttle(id,scope,identifier,hits,window_started_at,updated_at) VALUES($1,$2,$3,1,$4,$4) ON CONFLICT(scope,identifier) DO UPDATE SET hits=CASE WHEN auth_request_throttle.window_started_at<=$5 THEN 1 ELSE auth_request_throttle.hits+1 END,window_started_at=CASE WHEN auth_request_throttle.window_started_at<=$5 THEN $4 ELSE auth_request_throttle.window_started_at END,updated_at=$4`, id, v.scope, v.key, now, now.Add(-15*time.Minute))
		if err != nil {
			return false, err
		}
	}
	return false, nil
}
