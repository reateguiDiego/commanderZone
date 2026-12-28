package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func adminLockPrincipals(ctx context.Context, tx pgx.Tx, actorID, targetID string) (adminPrincipal, adminPrincipal, error) {
	_, err := tx.Exec(ctx, `SELECT id FROM app_user WHERE id=ANY($1) ORDER BY id FOR UPDATE`, []string{actorID, targetID})
	if err != nil {
		return adminPrincipal{}, adminPrincipal{}, err
	}
	actor, err := loadAdminPrincipal(ctx, tx, actorID)
	if err != nil {
		return actor, adminPrincipal{}, err
	}
	target, err := loadAdminPrincipal(ctx, tx, targetID)
	return actor, target, err
}

func (s service) adminUpdateUser(w http.ResponseWriter, r *http.Request, principal adminPrincipal, targetID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		bad(400, "Invalid request.")
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	actor, target, err := adminLockPrincipals(ctx, tx, principal.id, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		bad(404, "User not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	if denied := adminManageUsers.check(actor); denied != nil {
		bad(denied.status, denied.message)
		return
	}
	roleValue, hasRole := payload["authorizationRole"]
	premiumValue, hasPremium := payload["premiumTier"]
	if !hasRole && !hasPremium {
		bad(400, "No supported admin user fields were provided.")
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	if hasRole {
		if !actor.canChangeRoles() {
			bad(403, "Only the owner can modify authorization roles.")
			return
		}
		if denied := actor.manageLower(target); denied != nil {
			bad(denied.status, denied.message)
			return
		}
		requested := authorizationRole(deckString(roleValue))
		if requested.rank() == 0 {
			bad(400, "Unsupported authorization role.")
			return
		}
		if requested == roleOwner {
			var existing bool
			if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user_role WHERE role_code='ROLE_OWNER' AND user_id<>$1)`, targetID).Scan(&existing); err != nil {
				fail()
				return
			}
			if existing {
				bad(409, "Only one owner user is allowed.")
				return
			}
		}
		if _, err = tx.Exec(ctx, `DELETE FROM app_user_role WHERE user_id=$1 AND role_code IN ('ROLE_SUPPORT','ROLE_ADMIN','ROLE_OWNER')`, targetID); err != nil {
			fail()
			return
		}
		if _, err = tx.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_USER') ON CONFLICT DO NOTHING`, targetID); err != nil {
			fail()
			return
		}
		if requested != roleUser {
			if _, err = tx.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,$2)`, targetID, requested); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23505" {
					bad(409, "Only one owner user is allowed.")
					return
				}
				fail()
				return
			}
		}
		if target.role != roleUser || requested != roleUser {
			if _, err = tx.Exec(ctx, `UPDATE app_user SET updated_at=$2 WHERE id=$1`, targetID, now); err != nil {
				fail()
				return
			}
		}
		target.role = requested
	}
	if hasPremium {
		if denied := actor.managePremiumAndPresence(target); denied != nil {
			bad(denied.status, denied.message)
			return
		}
		premium := deckString(premiumValue)
		if !profileMember(premium, "none|tier1|tier2|tier3") {
			bad(400, "Unsupported premium tier.")
			return
		}
		if _, err = tx.Exec(ctx, `UPDATE app_user SET premium_tier=$2,updated_at=$3 WHERE id=$1 AND premium_tier<>$2`, targetID, premium, now); err != nil {
			fail()
			return
		}
	}
	rows, err := readAdminUserRows(ctx, tx, now, targetID)
	if err != nil || len(rows) != 1 {
		fail()
		return
	}
	details, err := readAdminUserDetails(ctx, tx, []string{targetID}, now)
	if err != nil {
		fail()
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"user": rows[0].view(details.providers[targetID], details.sessions[targetID], true)})
}

func (s service) adminImpersonateUser(w http.ResponseWriter, r *http.Request, principal adminPrincipal, targetID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	bad := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	actor, target, err := adminLockPrincipals(ctx, tx, principal.id, targetID)
	audit := func(event, reason string) {
		var email string
		if tx.QueryRow(ctx, `SELECT email FROM app_user WHERE id=$1`, principal.id).Scan(&email) != nil {
			return
		}
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		log.Printf("security.audit event=%s emailHash=%s userId=%s ip=%s reason=%s targetUserId=%q targetRole=%s", event, loginHash(s.loginConfig.appSecret, email), principal.id, ip, reason, targetID, target.role)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		audit("admin.impersonation.blocked", "target_not_found")
		bad(404, "User not found.")
		return
	}
	if err != nil {
		fail()
		return
	}
	if denied := actor.impersonate(target); denied != nil {
		reason := "target_role_not_allowed"
		if actor.id == target.id {
			reason = "self_target"
		} else if !actor.canAccessAdmin() {
			reason = "impersonation_role_required"
		}
		audit("admin.impersonation.blocked", reason)
		bad(denied.status, denied.message)
		return
	}
	roles, err := loginRoles(ctx, tx, targetID)
	if err != nil {
		fail()
		return
	}
	user, err := s.fullUser(ctx, tx, targetID)
	if err != nil {
		fail()
		return
	}
	now := time.Now().UTC()
	token := signedLoginJWT(s.secret, map[string]any{"id": targetID, "roles": roles, "iat": now.Unix(), "exp": now.Add(15 * time.Minute).Unix(), "impersonated": true, "impersonatorId": actor.id, "targetUserId": targetID})
	// This is an access-only token. The original actor refresh cookie remains intact.
	audit("admin.impersonation.started", "")
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	s.activity.invalidate(actor.id)
	s.activity.invalidate(targetID)
	writeJSON(w, 200, map[string]any{"token": token, "user": user, "impersonation": map[string]any{"active": true, "impersonatorId": actor.id, "targetUserId": targetID}})
}
