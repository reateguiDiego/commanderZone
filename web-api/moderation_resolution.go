package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func moderationText(value any) (string, bool) {
	if value == nil {
		return "", true
	}
	text, ok := value.(string)
	return strings.TrimSpace(text), ok && !strings.ContainsRune(text, 0)
}

func strikeView(row map[string]any) map[string]any {
	var issuer any
	if row["issued_by_id"] != nil {
		issuer = reportUserSummary(row["issued_by_id"], row["issuer_name"])
	}
	return map[string]any{"id": row["id"], "description": row["description"], "issuedBy": issuer, "issuedAt": date(row["created_at"])}
}

func issueModerationStrike(ctx context.Context, tx pgx.Tx, actor, target, description string) (map[string]any, int, error) {
	id, err := deckUUID()
	if err != nil {
		return nil, 0, err
	}
	now := time.Now().UTC().Truncate(time.Second)
	row, err := readObject(ctx, tx, `WITH inserted AS (INSERT INTO user_strike(id,user_id,issued_by_id,description,created_at) VALUES($1,$2,$3,$4,$5) RETURNING *) SELECT to_jsonb(i)||jsonb_build_object('issuer_name',u.display_name) FROM inserted i JOIN app_user u ON u.id=i.issued_by_id`, id, target, actor, description, now)
	if err != nil {
		return nil, 0, err
	}
	var count int
	err = tx.QueryRow(ctx, `UPDATE app_user SET strikes_count=strikes_count+1,updated_at=$2 WHERE id=$1 RETURNING strikes_count`, target, now).Scan(&count)
	return strikeView(row), count, err
}

func (s service) adminModerationWrite(w http.ResponseWriter, r *http.Request, principal adminPrincipal) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	fail := func() { bad(500, "Internal server error.") }
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	var payload map[string]any
	if r.Method != "DELETE" {
		raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if readErr != nil || json.Unmarshal(raw, &payload) != nil {
			payload = nil
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	parts := strings.Split(r.URL.Path, "/")
	if parts[2] == "reports" {
		id := parts[3]
		outcome := deckString(payload["outcome"])
		note, noteOK := moderationText(payload["resolutionNote"])
		description, descriptionOK := moderationText(payload["strikeDescription"])
		if r.Method == "PATCH" {
			if outcome != "strike" && outcome != "nothing" {
				bad(400, "Unsupported resolution outcome.")
				return
			}
			if !noteOK || !descriptionOK {
				bad(400, "Resolution fields must be strings.")
				return
			}
		}
		row, err := readObject(ctx, tx, `SELECT jsonb_build_object('reported_user_id',reported_user_id) FROM user_report WHERE id=$1`, id)
		if errors.Is(err, pgx.ErrNoRows) {
			bad(404, "Report not found.")
			return
		}
		if err != nil {
			fail()
			return
		}
		targetID, _ := row["reported_user_id"].(string)
		var status string
		var target *adminPrincipal
		if targetID != "" {
			actor, p, e := adminLockPrincipals(ctx, tx, principal.id, targetID)
			if e != nil && !errors.Is(e, pgx.ErrNoRows) {
				fail()
				return
			}
			principal = actor
			if e == nil {
				target = &p
			}
		} else {
			if _, err = tx.Exec(ctx, `SELECT id FROM app_user WHERE id=$1 FOR UPDATE`, principal.id); err != nil {
				fail()
				return
			}
			principal, err = loadAdminPrincipal(ctx, tx, principal.id)
			if err != nil {
				fail()
				return
			}
		}
		row, err = readObject(ctx, tx, `SELECT to_jsonb(r) FROM user_report r WHERE id=$1 FOR UPDATE`, id)
		if errors.Is(err, pgx.ErrNoRows) {
			bad(404, "Report not found.")
			return
		}
		if err != nil {
			fail()
			return
		}
		status = deckString(row["status"])
		if row["reported_user_id"] == nil {
			target = nil
		}
		if !principal.canAccessModeration() {
			bad(403, "Admin access is required.")
			return
		}
		if !principal.canAccessReport(target, status) {
			bad(400, "You cannot access this report.")
			return
		}
		if r.Method == "DELETE" {
			if status != "resolved" {
				bad(400, "Only resolved reports can be purged.")
				return
			}
			snapshot, _ := row["game_evidence_snapshot_id"].(string)
			if snapshot != "" {
				if _, err = tx.Exec(ctx, `SELECT id FROM game_moderation_evidence_snapshot WHERE id=$1 FOR UPDATE`, snapshot); err != nil {
					fail()
					return
				}
			}
			if _, err = tx.Exec(ctx, `DELETE FROM user_report WHERE id=$1`, id); err != nil {
				fail()
				return
			}
			if snapshot != "" {
				if _, err = tx.Exec(ctx, `DELETE FROM game_moderation_evidence_snapshot WHERE id=$1 AND NOT EXISTS(SELECT 1 FROM user_report WHERE game_evidence_snapshot_id=$1)`, snapshot); err != nil {
					fail()
					return
				}
			}
			if tx.Commit(ctx) != nil {
				fail()
				return
			}
			s.invalidateModerationSummary(ctx)
			w.WriteHeader(204)
			return
		}
		if utf8.RuneCountInString(note) > 2000 {
			bad(400, "Resolution note cannot exceed 2000 characters.")
			return
		}
		if target == nil {
			bad(400, "You cannot resolve this report.")
			return
		}
		if status != "pending_review" {
			bad(400, "Only pending reports can be resolved.")
			return
		}
		var strike any
		if outcome == "strike" {
			if description == "" {
				bad(400, "A strike description is required when resolving with a strike.")
				return
			}
			if utf8.RuneCountInString(description) > 2000 {
				bad(400, "Strike description cannot exceed 2000 characters.")
				return
			}
			strike, _, err = issueModerationStrike(ctx, tx, principal.id, targetID, description)
			if err != nil {
				fail()
				return
			}
		}
		now := time.Now().UTC().Truncate(time.Second)
		row, err = readObject(ctx, tx, `UPDATE user_report r SET status='resolved',resolution_outcome=$2,resolution_note=NULLIF($3,''),resolved_by_id=$4::varchar,resolved_by_display_name=(SELECT coalesce(nullif(btrim(display_name),''),'Unknown moderator') FROM app_user WHERE id=$4::varchar),resolved_at=$5,updated_at=$5 WHERE id=$1 RETURNING to_jsonb(r)`, id, outcome, note, principal.id, now)
		if err != nil {
			fail()
			return
		}
		result, err := reportDetailView(ctx, tx, row)
		if err != nil {
			fail()
			return
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		s.invalidateModerationSummary(ctx)
		writeJSON(w, 200, map[string]any{"report": result, "strike": strike})
		return
	}
	targetID := parts[3]
	actor, target, err := adminLockPrincipals(ctx, tx, principal.id, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "User not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	if !actor.canAccessModeration() {
		bad(403, "Admin access is required.")
		return
	}
	if r.Method == "POST" {
		description, valid := moderationText(payload["description"])
		if !valid || payload["description"] == nil {
			bad(400, "Strike description is required.")
			return
		}
		if utf8.RuneCountInString(description) > 2000 {
			bad(400, "Strike description cannot exceed 2000 characters.")
			return
		}
		if !actor.canReviewTarget(target) {
			bad(400, "You cannot issue a strike to this user.")
			return
		}
		if description == "" {
			bad(400, "A strike description is required.")
			return
		}
		strike, count, err := issueModerationStrike(ctx, tx, actor.id, targetID, description)
		if err != nil {
			fail()
			return
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		writeJSON(w, 201, map[string]any{"strike": strike, "strikesCount": count})
		return
	}
	if !actor.canReviewTarget(target) {
		bad(403, "You cannot remove a strike from this user.")
		return
	}
	tag, err := tx.Exec(ctx, `DELETE FROM user_strike WHERE id=$1 AND user_id=$2`, parts[5], targetID)
	if err != nil {
		fail()
		return
	}
	if tag.RowsAffected() == 0 {
		bad(404, "Strike not found.")
		return
	}
	var count int
	err = tx.QueryRow(ctx, `UPDATE app_user SET strikes_count=greatest(0,strikes_count-1),updated_at=CASE WHEN strikes_count>0 THEN now() ELSE updated_at END WHERE id=$1 RETURNING strikes_count`, targetID).Scan(&count)
	if err != nil {
		fail()
		return
	}
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"strike": nil, "strikesCount": count})
}

func (s service) adminUserModeration(w http.ResponseWriter, r *http.Request, principal adminPrincipal) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	fail := func() { bad(500, "Internal server error.") }
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	principal, err = loadAdminPrincipal(ctx, tx, principal.id)
	if err != nil {
		fail()
		return
	}
	if !principal.canAccessModeration() {
		bad(403, "Admin access is required.")
		return
	}
	id := strings.Split(r.URL.Path, "/")[3]
	target, err := loadAdminPrincipal(ctx, tx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "User not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	if !principal.canReviewTarget(target) {
		bad(403, "You cannot access moderation details for this user.")
		return
	}
	if strings.HasSuffix(r.URL.Path, "/messages") {
		rows, err := readObjects(ctx, tx, `WITH users AS (SELECT `+userColumns+` FROM app_user) SELECT to_jsonb(m)||jsonb_build_object('sender',to_jsonb(u)) FROM user_message m LEFT JOIN users u ON u.id=m.sender_id WHERE m.recipient_id=$1 ORDER BY m.created_at DESC,m.id DESC`, id)
		if err != nil {
			fail()
			return
		}
		messages := []map[string]any{}
		for _, row := range rows {
			sender := map[string]any{"id": "system", "displayName": "CommanderZone"}
			if raw, ok := row["sender"].(map[string]any); ok {
				u, e := userFromRow(raw)
				if e != nil {
					fail()
					return
				}
				sender = u.public(false)
			}
			messages = append(messages, map[string]any{"id": row["id"], "subject": row["subject"], "body": row["body"], "createdAt": date(row["created_at"]), "readAt": date(row["read_at"]), "sender": sender})
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"messages": messages})
		return
	}
	user, err := readObject(ctx, tx, `SELECT jsonb_build_object('id',id,'displayName',display_name,'reportsMadeCount',reports_made_count,'reportsReceivedCount',reports_received_count,'strikesCount',strikes_count,'roles',ARRAY['ROLE_USER']||ARRAY(SELECT role_code FROM app_user_role WHERE user_id=u.id AND role_code<>'ROLE_USER' ORDER BY role_code)) FROM app_user u WHERE id=$1`, id)
	if err != nil {
		fail()
		return
	}
	rows, err := readObjects(ctx, tx, `SELECT to_jsonb(s)||jsonb_build_object('issuer_name',u.display_name) FROM user_strike s LEFT JOIN app_user u ON u.id=s.issued_by_id WHERE s.user_id=$1 ORDER BY s.created_at DESC,s.id DESC`, id)
	if err != nil {
		fail()
		return
	}
	strikes := []map[string]any{}
	for _, row := range rows {
		strikes = append(strikes, strikeView(row))
	}
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"user": user, "strikes": strikes})
}
