package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const reportCategories = "harassment|discrimination_or_unwanted_sexual_content|threats_or_safety|personal_data_exposure|spam_advertising_scam_phishing|impersonation|public_offensive_content|intentional_game_disruption|serious_gameplay_deception|other_problem"

type reportInput struct {
	source, category               string
	target, game, message, comment *string
}

func parseReportInput(payload map[string]any) (reportInput, string) {
	var in reportInput
	source, ok := payload["source"].(string)
	in.source = strings.TrimSpace(source)
	if !ok || !profileMember(in.source, "profile|game_player|chat_message") {
		return in, "Unsupported report source."
	}
	category, ok := payload["category"].(string)
	in.category = strings.TrimSpace(category)
	if !ok || !profileMember(in.category, reportCategories) {
		return in, "Unsupported report category."
	}
	for _, field := range []struct {
		name string
		dest **string
	}{{"reportedUserId", &in.target}, {"gameId", &in.game}, {"messageId", &in.message}} {
		value := payload[field.name]
		if value == nil {
			continue
		}
		s, ok := value.(string)
		s = strings.TrimSpace(s)
		if !ok || s == "" || strings.ContainsRune(s, 0) {
			return in, "Report references must be non-empty strings."
		}
		*field.dest = &s
	}
	if value := payload["comment"]; value != nil {
		s, ok := value.(string)
		if !ok {
			return in, "Report comment must be a string."
		}
		s = strings.TrimSpace(s)
		if utf8.RuneCountInString(s) > 2000 || strings.ContainsRune(s, 0) {
			return in, "Report comment cannot exceed 2000 characters."
		}
		if s != "" {
			in.comment = &s
		}
	}
	valid := in.source == "profile" && in.target != nil && in.game == nil && in.message == nil || in.source == "game_player" && in.target != nil && in.game != nil && in.message == nil || in.source == "chat_message" && in.target == nil && in.game != nil && in.message != nil
	if !valid {
		return in, "Invalid report source and reference combination."
	}
	return in, ""
}
func (s service) invalidateModerationSummary(ctx context.Context) {
	if s.events.endpoint != "" {
		_ = s.events.publish(ctx, "admin/reports/summary", map[string]any{"type": "moderation.reports.invalidated"}, true)
	}
}
func (s service) submitReport(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	bad := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	fail := func() { bad(500, "Internal server error.") }
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	if c.Impersonated {
		bad(403, "Impersonated sessions cannot submit reports.")
		return
	}
	eligible, err := s.recordActivity(ctx, r, c.ID)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	var payload map[string]any
	if raw, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20)); readErr != nil || json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	in, message := parseReportInput(payload)
	if message != "" {
		bad(400, message)
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	var roomID string
	if in.game != nil {
		var status string
		err = tx.QueryRow(ctx, `SELECT room_id,status FROM game WHERE id=$1 FOR UPDATE`, *in.game).Scan(&roomID, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			bad(404, "Game not found.")
			return
		}
		if err != nil {
			fail()
			return
		}
		if _, err = tx.Exec(ctx, `SELECT id FROM room WHERE id=$1 FOR UPDATE`, roomID); err != nil {
			fail()
			return
		}
		var member bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2)`, roomID, c.ID).Scan(&member); err != nil {
			fail()
			return
		}
		if status != "active" || !member {
			bad(400, "Only active game participants can report this game.")
			return
		}
		if in.source == "chat_message" {
			var actor string
			err = tx.QueryRow(ctx, `SELECT actor_id FROM game_chat_message WHERE game_id=$1 AND message_id=$2`, *in.game, *in.message).Scan(&actor)
			if errors.Is(err, pgx.ErrNoRows) {
				bad(404, "Chat message not found in this game.")
				return
			}
			if err != nil {
				fail()
				return
			}
			in.target = &actor
		}
	}
	targetID := *in.target
	actor, target, err := adminLockPrincipals(ctx, tx, c.ID, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "Reported user not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	if in.source == "game_player" {
		var member bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM room_player WHERE room_id=$1 AND user_id=$2)`, roomID, targetID).Scan(&member); err != nil {
			fail()
			return
		}
		if !member {
			bad(400, "Reported user is not an active participant in this game.")
			return
		}
	}
	if !actor.canSubmitAgainst(target) {
		bad(400, "This user cannot be reported.")
		return
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_report WHERE reporter_id=$1 AND reported_user_id=$2 AND status IN ('collecting_evidence','pending_review'))`, c.ID, targetID).Scan(&exists); err != nil {
		fail()
		return
	}
	if exists {
		bad(409, "You already have an open report for this user.")
		return
	}
	if in.category == "other_problem" && in.comment == nil {
		bad(400, "A comment is required for this report category.")
		return
	}
	var reporterName, targetName string
	if err = tx.QueryRow(ctx, `SELECT a.display_name,b.display_name FROM app_user a,app_user b WHERE a.id=$1 AND b.id=$2`, c.ID, targetID).Scan(&reporterName, &targetName); err != nil {
		fail()
		return
	}
	id, err := deckUUID()
	if err != nil {
		fail()
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, err = tx.Exec(ctx, `INSERT INTO user_report(id,reporter_id,reported_user_id,reporter_display_name,reported_user_display_name,source,category,comment,status,game_id,original_game_id,message_id,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,'collecting_evidence',$9,$9,$10,$11,$11)`, id, c.ID, targetID, reporterName, targetName, in.source, in.category, in.comment, in.game, in.message, now)
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			bad(409, "You already have an open report for this user.")
			return
		}
		fail()
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE app_user SET reports_made_count=reports_made_count+1,updated_at=$2 WHERE id=$1`, c.ID, now); err != nil {
		fail()
		return
	}
	if _, err = tx.Exec(ctx, `UPDATE app_user SET reports_received_count=reports_received_count+1,updated_at=$2 WHERE id=$1`, targetID, now); err != nil {
		fail()
		return
	}
	if in.game != nil {
		_, err = tx.Exec(ctx, `UPDATE game SET requires_moderation_review=true,updated_at=$2 WHERE id=$1 AND NOT requires_moderation_review`, *in.game, now)
	} else {
		_, err = tx.Exec(ctx, `INSERT INTO report_profile_evidence_queue(report_id,queued_at,available_at,attempts) VALUES($1,$2,$2,0) ON CONFLICT(report_id) DO NOTHING`, id, now)
	}
	if err != nil {
		fail()
		return
	}
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	s.invalidateModerationSummary(ctx)
	writeJSON(w, 201, map[string]any{"report": map[string]any{"id": id, "source": in.source, "category": in.category, "status": "collecting_evidence", "createdAt": atom(now)}})
}

const reportListColumns = `id,reporter_id,reported_user_id,reporter_display_name,reported_user_display_name,source,category,status,comment,created_at`
const reportVisibleSQL = `r.status='pending_review' AND r.reported_user_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM app_user_role ar WHERE ar.user_id=r.reported_user_id AND (ar.role_code='ROLE_OWNER' OR (ar.role_code='ROLE_ADMIN' AND NOT $1)))`

func reportUserSummary(id, name any) map[string]any {
	return map[string]any{"id": id, "displayName": name}
}
func reportListView(row map[string]any) map[string]any {
	result := project(row, "id source category status comment")
	result["reporter"] = reportUserSummary(row["reporter_id"], row["reporter_display_name"])
	result["reportedUser"] = reportUserSummary(row["reported_user_id"], row["reported_user_display_name"])
	result["createdAt"] = date(row["created_at"])
	return result
}
func reportGameEvidence(ctx context.Context, q queryer, id string) (map[string]any, error) {
	row, err := readObject(ctx, q, `SELECT to_jsonb(s) FROM (SELECT captured_at FROM game_moderation_evidence_snapshot WHERE id=$1) s`, id)
	if err != nil {
		return nil, err
	}
	chat, err := readObjects(ctx, q, `SELECT jsonb_build_object('time',to_char(created_at,'HH24:MI'),'actorDisplayName',actor_display_name,'body',body) FROM game_moderation_evidence_chat_message WHERE snapshot_id=$1 ORDER BY created_at,source_message_id`, id)
	if err != nil {
		return nil, err
	}
	logs, err := readObjects(ctx, q, `SELECT jsonb_build_object('time',to_char(created_at,'HH24:MI:SS'),'actorDisplayName',actor_display_name,'action',text) FROM game_moderation_evidence_log_entry WHERE snapshot_id=$1 ORDER BY version,created_at,source_log_entry_id`, id)
	if err != nil {
		return nil, err
	}
	if chat == nil {
		chat = []map[string]any{}
	}
	if logs == nil {
		logs = []map[string]any{}
	}
	return map[string]any{"capturedAt": date(row["captured_at"]), "chat": chat, "gameLog": logs}, nil
}

// Doctrine decodes an empty JSON object into a PHP array. Preserve that
// representation for historical reports without a populated profile snapshot.
func reportProfileEvidence(v any) any {
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return []any{}
	}
	return v
}
func reportDetailView(ctx context.Context, q queryer, row map[string]any) (map[string]any, error) {
	result := reportListView(row)
	result["resolution"] = nil
	if row["resolution_outcome"] != nil {
		name := row["resolved_by_display_name"]
		if name == nil {
			name = "Unknown moderator"
		}
		result["resolution"] = map[string]any{"outcome": row["resolution_outcome"], "note": row["resolution_note"], "reviewer": reportUserSummary(row["resolved_by_id"], name), "reviewedAt": date(row["resolved_at"])}
	}
	evidence := map[string]any{"reportedUserSnapshot": reportProfileEvidence(row["reported_user_snapshot"]), "game": nil}
	if id, ok := row["game_evidence_snapshot_id"].(string); ok {
		game, err := reportGameEvidence(ctx, q, id)
		if err != nil {
			return nil, err
		}
		evidence["game"] = game
	}
	result["evidence"] = evidence
	result["updatedAt"] = date(row["updated_at"])
	return result, nil
}
func (s service) adminReadReports(w http.ResponseWriter, r *http.Request, principal adminPrincipal) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	bad := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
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
	path := r.URL.Path
	if path == "/admin/reports" || path == "/admin/reports/summary" {
		var total int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM user_report r WHERE "+reportVisibleSQL, principal.role == roleOwner).Scan(&total); err != nil {
			fail()
			return
		}
		if path == "/admin/reports/summary" {
			if tx.Commit(ctx) != nil {
				fail()
				return
			}
			writeJSON(w, 200, map[string]int{"pendingReviewCount": total})
			return
		}
		positive := func(key string, fallback int) int {
			n, e := strconv.Atoi(r.URL.Query().Get(key))
			if e != nil || n < 1 {
				return fallback
			}
			return n
		}
		limit := min(100, positive("limit", 30))
		pages := max(1, (total+limit-1)/limit)
		page := min(pages, positive("page", 1))
		rows, err := readObjects(ctx, tx, "SELECT to_jsonb(t) FROM (SELECT "+reportListColumns+" FROM user_report r WHERE "+reportVisibleSQL+" ORDER BY created_at,id LIMIT $2 OFFSET $3) t", principal.role == roleOwner, limit, (page-1)*limit)
		if err != nil {
			fail()
			return
		}
		views := []map[string]any{}
		for _, row := range rows {
			views = append(views, reportListView(row))
		}
		if tx.Commit(ctx) != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"reports": views, "page": page, "limit": limit, "total": total, "totalPages": pages})
		return
	}
	id := strings.TrimPrefix(path, "/admin/reports/")
	row, err := readObject(ctx, tx, `SELECT to_jsonb(r) FROM user_report r WHERE id=$1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "Report not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	var target *adminPrincipal
	if targetID, ok := row["reported_user_id"].(string); ok {
		p, err := loadAdminPrincipal(ctx, tx, targetID)
		if err != nil {
			fail()
			return
		}
		target = &p
	}
	if !principal.canAccessReport(target, deckString(row["status"])) {
		bad(403, "You cannot access this report.")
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
	writeJSON(w, 200, map[string]any{"report": result})
}
