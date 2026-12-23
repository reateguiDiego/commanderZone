package main

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
)

func communityUserPath(path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) == 3 && p[0] == "community" && p[1] == "users" && p[2] != ""
}

func communityPublicUser(u userView) map[string]any {
	handle := username(u.Name)
	result := u.public(false)
	result["username"] = handle
	result["canonicalPath"] = "/community/users/" + escapePath(handle)
	return result
}

func (s service) communityUser(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	fail := func(status int, message string) { writeJSON(w, status, map[string]string{"error": message}) }
	q := r.URL.Query()
	lang := strings.ToLower(strings.TrimSpace(q.Get("lang")))
	if q.Has("lang") {
		if _, ok := languageLabels[lang]; !ok {
			fail(400, "lang filter is invalid.")
			return
		}
	}
	raw := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/community/users/"), "/"))
	decoded, err := url.PathUnescape(raw)
	if err != nil {
		decoded = raw
	}
	handle := strings.ToLower(decoded)
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadWrite})
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	defer tx.Rollback(context.Background())
	row, err := readObject(ctx, tx, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+` FROM app_user WHERE lower(public_handle)=$1 OR lower(display_name) IN ($1,$2) LIMIT 1) u`, handle, strings.ReplaceAll(handle, "-", " "))
	if err == pgx.ErrNoRows {
		fail(404, "User not found.")
		return
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	user, err := userFromRow(row)
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	// The existing profile endpoint deliberately does not accept a bracket filter.
	q.Del("bracket")
	result, err := s.communityDeckPage(ctx, tx, q, lang, user.ID)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		fail(500, "Internal server error.")
		return
	}
	result["user"] = communityPublicUser(user)
	writeJSON(w, 200, result)
}
