package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAdminPermissionMatrix(t *testing.T) {
	roles := []authorizationRole{roleUser, roleSupport, roleAdmin, roleOwner}
	for _, actor := range roles {
		p := adminPrincipal{"actor", actor}
		for _, target := range roles {
			q := adminPrincipal{"target", target}
			if got := p.canReviewTarget(q); got != (actor.rank() >= 3 && target != roleOwner && (target != roleAdmin || actor == roleOwner)) {
				t.Fatalf("moderation %s %s", actor, target)
			}
			if got := p.canSubmitAgainst(q); got != (target != roleOwner) {
				t.Fatalf("report submission %s %s", actor, target)
			}
			if got := p.impersonate(q) == nil; got != (actor.rank() >= 2 && (actor == roleOwner || target.rank() < actor.rank())) {
				t.Fatalf("impersonation %s %s", actor, target)
			}
			if got := p.manageLower(q) == nil; got != (actor.rank() >= 3 && target.rank() < actor.rank()) {
				t.Fatalf("manage %s %s", actor, target)
			}
		}
		if p.canChangeRoles() != (actor == roleOwner) || p.canAccessReport(nil, "resolved") != (actor == roleOwner) || p.canAccessReport(nil, "pending_review") {
			t.Fatal(actor)
		}
		if p.impersonate(p).status != 400 && actor.rank() >= 2 {
			t.Fatal("self impersonation")
		}
	}
	owner := adminPrincipal{"owner", roleOwner}
	if owner.managePremiumAndPresence(owner) != nil || owner.manageLower(owner).status != 400 {
		t.Fatal("owner exception")
	}
}

func TestAdminRoutePermissions(t *testing.T) {
	cases := []struct {
		method, path string
		permission   adminRoutePermission
	}{
		{"GET", "/admin/users", adminReadUsers}, {"PATCH", "/admin/users/id", adminManageUsers}, {"DELETE", "/admin/users/id", adminManageUsers}, {"POST", "/admin/users/id/sessions/revoke", adminManageUsers}, {"POST", "/admin/users/id/impersonate", adminImpersonation},
		{"GET", "/admin/users/id/moderation", adminModeration}, {"GET", "/admin/users/id/moderation/messages", adminModeration}, {"POST", "/admin/users/id/strikes", adminModeration}, {"DELETE", "/admin/users/id/strikes/strike", adminModeration},
		{"GET", "/admin/reports", adminModeration}, {"GET", "/admin/reports/summary", adminModeration}, {"GET", "/admin/reports/id", adminModeration}, {"PATCH", "/admin/reports/id/resolution", adminModeration}, {"DELETE", "/admin/reports/id", adminModeration}, {"POST", "/admin/messages", adminSendMessage}, {"GET", "/me", 0}, {"GET", "/admin/unknown", 0},
	}
	for _, c := range cases {
		if p := adminPermissionForRoute(c.method, c.path); p != c.permission {
			t.Fatal(c, p)
		}
	}
}

func TestAdminAuthorizationUsesCurrentDatabaseRole(t *testing.T) {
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
	id, err := deckUUID()
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO app_user(id,email,display_name,password,created_at,updated_at) VALUES($1,$2,$3,'test',now(),now())`, id, id+"@example.test", id[len(id)-20:])
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM app_user WHERE id=$1`, id)
	secret := []byte("test-secret")
	jwt := loginJWT(secret, id, []string{"ROLE_USER", "ROLE_OWNER"}, time.Now(), time.Hour)
	s := service{db: pool, secret: secret, fallback: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })}
	request := func(method, path string) int {
		r := httptest.NewRequest(method, path, nil)
		r.Header.Set("Authorization", "Bearer "+jwt)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	if request("GET", "/admin/users") != 403 {
		t.Fatal("JWT role trusted")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_SUPPORT')`, id); err != nil {
		t.Fatal(err)
	}
	if request("GET", "/admin/users") != 200 || request("POST", "/admin/messages") != 403 || request("GET", "/admin/reports") != 403 {
		t.Fatal("support authorization")
	}
	if _, err = pool.Exec(ctx, `INSERT INTO app_user_role(user_id,role_code) VALUES($1,'ROLE_ADMIN')`, id); err != nil {
		t.Fatal(err)
	}
	if request("GET", "/admin/reports/summary") != 200 {
		t.Fatal("admin authorization")
	}
	if _, err = pool.Exec(ctx, `DELETE FROM app_user_role WHERE user_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	if request("GET", "/admin/users") != 403 {
		t.Fatal("revoked role remained authorized")
	}
}
