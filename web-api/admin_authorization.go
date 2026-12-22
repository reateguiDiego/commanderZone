package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type authorizationRole string

const (
	roleUser    authorizationRole = "ROLE_USER"
	roleSupport authorizationRole = "ROLE_SUPPORT"
	roleAdmin   authorizationRole = "ROLE_ADMIN"
	roleOwner   authorizationRole = "ROLE_OWNER"
)

func (role authorizationRole) rank() int {
	switch role {
	case roleOwner:
		return 4
	case roleAdmin:
		return 3
	case roleSupport:
		return 2
	case roleUser:
		return 1
	default:
		return 0
	}
}

type adminPrincipal struct {
	id   string
	role authorizationRole
}

func (p adminPrincipal) canAccessAdmin() bool        { return p.role.rank() >= roleSupport.rank() }
func (p adminPrincipal) canManageAdminActions() bool { return p.role.rank() >= roleAdmin.rank() }
func (p adminPrincipal) canChangeRoles() bool        { return p.role == roleOwner }
func (p adminPrincipal) canAccessModeration() bool   { return p.canManageAdminActions() }
func (p adminPrincipal) canSubmitAgainst(target adminPrincipal) bool {
	return p.id != target.id && target.role != roleOwner
}
func (p adminPrincipal) canReviewTarget(target adminPrincipal) bool {
	return target.role != roleOwner && p.canAccessModeration() && (target.role != roleAdmin || p.role == roleOwner)
}
func (p adminPrincipal) canAccessReport(target *adminPrincipal, status string) bool {
	if target == nil {
		return status == "resolved" && p.role == roleOwner
	}
	return p.canReviewTarget(*target)
}

type adminPermissionError struct {
	status  int
	message string
}

func (p adminPrincipal) manageLower(target adminPrincipal) *adminPermissionError {
	if !p.canManageAdminActions() {
		return &adminPermissionError{403, "Admin or owner access is required for this action."}
	}
	if p.id == target.id {
		return &adminPermissionError{400, "You cannot manage your own user from the admin panel."}
	}
	if target.role.rank() >= p.role.rank() {
		return &adminPermissionError{403, "You can only manage users with a lower authorization role."}
	}
	return nil
}
func (p adminPrincipal) managePremiumAndPresence(target adminPrincipal) *adminPermissionError {
	if p.role == roleOwner && target.role == roleOwner {
		return nil
	}
	return p.manageLower(target)
}
func (p adminPrincipal) impersonate(target adminPrincipal) *adminPermissionError {
	if !p.canAccessAdmin() {
		return &adminPermissionError{403, "Support, admin or owner access is required to impersonate users."}
	}
	if p.id == target.id {
		return &adminPermissionError{400, "You cannot impersonate your own user."}
	}
	if p.role == roleOwner || target.role.rank() < p.role.rank() {
		return nil
	}
	return &adminPermissionError{403, "You cannot impersonate a user with that authorization role."}
}

// Always resolve the role from the database, including for previously issued
// JWTs. The same query can be reused inside the administrative transaction.
func loadAdminPrincipal(ctx context.Context, q queryer, id string) (adminPrincipal, error) {
	p := adminPrincipal{id: id}
	err := q.QueryRow(ctx, `SELECT CASE
 WHEN EXISTS(SELECT 1 FROM app_user_role WHERE user_id=u.id AND role_code='ROLE_OWNER') THEN 'ROLE_OWNER'
 WHEN EXISTS(SELECT 1 FROM app_user_role WHERE user_id=u.id AND role_code='ROLE_ADMIN') THEN 'ROLE_ADMIN'
 WHEN EXISTS(SELECT 1 FROM app_user_role WHERE user_id=u.id AND role_code='ROLE_SUPPORT') THEN 'ROLE_SUPPORT'
 ELSE 'ROLE_USER' END FROM app_user u WHERE u.id=$1`, id).Scan(&p.role)
	return p, err
}

type adminRoutePermission int

const (
	adminReadUsers adminRoutePermission = iota + 1
	adminManageUsers
	adminImpersonation
	adminModeration
	adminSendMessage
)

func adminPermissionForRoute(method, path string) adminRoutePermission {
	parts := strings.Split(path, "/")
	if len(parts) < 3 || parts[0] != "" || parts[1] != "admin" {
		return 0
	}
	switch parts[2] {
	case "users":
		if len(parts) == 3 && method == "GET" {
			return adminReadUsers
		}
		if len(parts) < 4 || parts[3] == "" {
			return 0
		}
		if len(parts) == 4 && (method == "PATCH" || method == "DELETE") {
			return adminManageUsers
		}
		if len(parts) == 5 && parts[4] == "impersonate" && method == "POST" {
			return adminImpersonation
		}
		if len(parts) == 6 && parts[4] == "sessions" && parts[5] == "revoke" && method == "POST" {
			return adminManageUsers
		}
		if len(parts) == 5 && parts[4] == "moderation" && method == "GET" {
			return adminModeration
		}
		if len(parts) == 6 && parts[4] == "moderation" && parts[5] == "messages" && method == "GET" {
			return adminModeration
		}
		if len(parts) == 5 && parts[4] == "strikes" && method == "POST" {
			return adminModeration
		}
		if len(parts) == 6 && parts[4] == "strikes" && parts[5] != "" && method == "DELETE" {
			return adminModeration
		}
	case "reports":
		if len(parts) == 3 && method == "GET" {
			return adminModeration
		}
		if len(parts) == 4 && parts[3] != "" && (method == "GET" || method == "DELETE") {
			return adminModeration
		}
		if len(parts) == 5 && parts[3] != "" && parts[4] == "resolution" && method == "PATCH" {
			return adminModeration
		}
	case "messages":
		if len(parts) == 3 && method == "POST" {
			return adminSendMessage
		}
	}
	return 0
}

func (permission adminRoutePermission) check(p adminPrincipal) *adminPermissionError {
	switch permission {
	case adminReadUsers:
		if p.canAccessAdmin() {
			return nil
		}
	case adminManageUsers:
		if p.canManageAdminActions() {
			return nil
		}
		if p.canAccessAdmin() {
			return &adminPermissionError{403, "Admin or owner access is required for this action."}
		}
	case adminImpersonation:
		if p.canAccessAdmin() {
			return nil
		}
		return &adminPermissionError{403, "Support, admin or owner access is required to impersonate users."}
	case adminModeration, adminSendMessage:
		if p.canAccessModeration() {
			return nil
		}
	}
	return &adminPermissionError{403, "Admin access is required."}
}

// The Go gateway enforces endpoint-level authorization now. Operations still
// owned by Symfony independently recheck actor and target permissions.
func (s service) authorizeAdmin(w http.ResponseWriter, r *http.Request, permission adminRoutePermission) (adminPrincipal, bool) {
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if !ok {
		rejectAuthentication(w, c, false)
		return adminPrincipal{}, false
	}
	if c.Impersonated {
		writeJSON(w, 403, map[string]string{"error": "Impersonated sessions cannot access administration."})
		return adminPrincipal{}, false
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	principal, err := loadAdminPrincipal(ctx, s.db, c.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return adminPrincipal{}, false
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return adminPrincipal{}, false
	}
	if denied := permission.check(principal); denied != nil {
		if permission == adminImpersonation {
			var email string
			if s.db.QueryRow(ctx, `SELECT email FROM app_user WHERE id=$1`, principal.id).Scan(&email) == nil && s.loginConfig != nil {
				ip, _, _ := net.SplitHostPort(r.RemoteAddr)
				parts := strings.Split(r.URL.Path, "/")
				log.Printf("security.audit event=admin.impersonation.blocked emailHash=%s userId=%s ip=%s reason=impersonation_role_required targetUserId=%q", loginHash(s.loginConfig.appSecret, email), principal.id, ip, parts[3])
			}
		}
		writeJSON(w, denied.status, map[string]string{"error": denied.message})
		return adminPrincipal{}, false
	}
	return principal, true
}
