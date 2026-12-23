package main

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const adminUserBaseSQL = `WITH roles AS (
 SELECT user_id,array_agg(role_code ORDER BY role_code) FILTER(WHERE role_code<>'ROLE_USER') AS elevated,
 max(CASE role_code WHEN 'ROLE_OWNER' THEN 4 WHEN 'ROLE_ADMIN' THEN 3 WHEN 'ROLE_SUPPORT' THEN 2 ELSE 1 END) AS rank
 FROM app_user_role GROUP BY user_id
), decks AS (
 SELECT owner_id,count(*) FILTER(WHERE visibility='private') AS private_count,count(*) FILTER(WHERE visibility='public') AS public_count FROM deck GROUP BY owner_id
), in_game AS (
 SELECT DISTINCT p.user_id FROM room_player p JOIN room r ON r.id=p.room_id WHERE r.status='started'
), latest_country AS (
 SELECT DISTINCT ON(v.user_id) v.user_id,btrim(v.country_name) AS country_name
 FROM user_daily_visit v JOIN app_user u ON u.id=v.user_id AND u.last_seen_country_code=v.country_code
 WHERE v.country_name IS NOT NULL AND btrim(v.country_name)<>'' ORDER BY v.user_id,v.first_seen_at DESC,v.id DESC
)
SELECT u.id,u.display_name,u.email,u.premium_tier,u.last_seen_at,u.created_at,
 coalesce(roles.elevated,ARRAY[]::varchar[]) AS elevated,coalesce(roles.rank,1) AS rank,
 coalesce(decks.private_count,0),coalesce(decks.public_count,0),u.last_seen_country_code,latest_country.country_name,u.app_language,
 CASE WHEN u.last_seen_at IS NULL OR u.last_seen_at<$1::timestamp-interval '5 minutes' THEN 'offline' WHEN in_game.user_id IS NOT NULL THEN 'in_game' ELSE 'online' END,
 u.reports_made_count,u.reports_received_count,u.strikes_count
 FROM app_user u LEFT JOIN roles ON roles.user_id=u.id LEFT JOIN decks ON decks.owner_id=u.id
 LEFT JOIN in_game ON in_game.user_id=u.id LEFT JOIN latest_country ON latest_country.user_id=u.id`

type adminUserRow struct {
	id, name, email, premium, presence, language string
	lastSeen                                     *time.Time
	created                                      time.Time
	roles                                        []string
	rank                                         int
	privateDecks, publicDecks                    int
	countryCode, countryName                     *string
	reportsMade, reportsReceived, strikes        int
}

func (u adminUserRow) role() authorizationRole {
	switch u.rank {
	case 4:
		return roleOwner
	case 3:
		return roleAdmin
	case 2:
		return roleSupport
	default:
		return roleUser
	}
}
func (u adminUserRow) decks() int   { return u.privateDecks + u.publicDecks }
func (u adminUserRow) active() bool { return u.presence != "offline" }
func (u adminUserRow) view(providers []string, sessions int, moderation bool) map[string]any {
	if providers == nil {
		providers = []string{}
	}
	var last any
	if u.lastSeen != nil {
		last = atom(*u.lastSeen)
	}
	result := map[string]any{"id": u.id, "displayName": u.name, "email": u.email, "publicProfilePath": "/community/users/" + escapePath(username(u.name)), "authProviders": providers, "roles": append([]string{"ROLE_USER"}, u.roles...), "authorizationRole": u.role(), "premiumTier": u.premium, "lastConnectedAt": last, "presenceStatus": u.presence, "isOnline": u.active(), "activeSessionsCount": sessions, "deckCounts": map[string]int{"total": u.decks(), "privateCount": u.privateDecks, "publicCount": u.publicDecks}, "localization": map[string]any{"countryCode": u.countryCode, "countryName": u.countryName, "appLanguage": u.language}, "createdAt": atom(u.created)}
	if moderation {
		result["moderationCounters"] = map[string]int{"reportsMadeCount": u.reportsMade, "reportsReceivedCount": u.reportsReceived, "strikesCount": u.strikes}
	}
	return result
}
func adminCountryName(code *string) *string {
	if code == nil {
		return nil
	}
	region, err := language.ParseRegion(strings.ToUpper(strings.TrimSpace(*code)))
	if err != nil {
		return nil
	}
	name := display.English.Regions().Name(region)
	if name == "" || name == *code || name == "Unknown Region" {
		return nil
	}
	return &name
}
func readAdminUserRows(ctx context.Context, q queryer, now time.Time, id string) ([]adminUserRow, error) {
	sql := adminUserBaseSQL
	args := []any{now.UTC()}
	if id != "" {
		sql += " WHERE u.id=$2"
		args = append(args, id)
	}
	sql += " ORDER BY u.created_at DESC,u.id"
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []adminUserRow{}
	for rows.Next() {
		var u adminUserRow
		if err = rows.Scan(&u.id, &u.name, &u.email, &u.premium, &u.lastSeen, &u.created, &u.roles, &u.rank, &u.privateDecks, &u.publicDecks, &u.countryCode, &u.countryName, &u.language, &u.presence, &u.reportsMade, &u.reportsReceived, &u.strikes); err != nil {
			return nil, err
		}
		if u.countryName == nil {
			u.countryName = adminCountryName(u.countryCode)
		}
		result = append(result, u)
	}
	return result, rows.Err()
}

type adminUserDetails struct {
	providers map[string][]string
	sessions  map[string]int
}

func readAdminUserDetails(ctx context.Context, q queryer, ids []string, now time.Time) (adminUserDetails, error) {
	out := adminUserDetails{map[string][]string{}, map[string]int{}}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT DISTINCT user_id,provider FROM auth_identity WHERE user_id=ANY($1) ORDER BY user_id,provider`, ids)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var id, p string
		if err = rows.Scan(&id, &p); err != nil {
			rows.Close()
			return out, err
		}
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			p = strings.ToUpper(p[:1]) + p[1:]
			out.providers[id] = append(out.providers[id], p)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows, err = q.Query(ctx, `SELECT user_id,count(*) FROM refresh_session WHERE user_id=ANY($1) AND revoked_at IS NULL AND rotated_at IS NULL AND expires_at>$2 GROUP BY user_id`, ids, now)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var count int
		if err = rows.Scan(&id, &count); err != nil {
			return out, err
		}
		out.sessions[id] = count
	}
	return out, rows.Err()
}

type adminListCriteria struct {
	query, role, premium, presence, sort, direction string
	fallback, paginate                              bool
	page, limit                                     int
}

func parseAdminCriteria(q url.Values) adminListCriteria {
	value := func(key, def string) string {
		if !q.Has(key) {
			return def
		}
		return strings.TrimSpace(q.Get(key))
	}
	positive := func(key string, def int) int {
		n, e := strconv.Atoi(value(key, ""))
		if e != nil || n < 1 {
			return def
		}
		return n
	}
	c := adminListCriteria{query: strings.ToLower(value("q", "")), role: value("role", ""), premium: value("premiumTier", ""), presence: value("status", "all"), sort: value("sort", "createdAt"), direction: value("direction", "desc"), page: positive("page", 1), limit: min(100, positive("limit", 30)), paginate: q.Has("page") || q.Has("limit")}
	c.fallback = profileMember(strings.ToLower(value("fallbackWhenNoOtherActive", "")), "1|true|on|yes")
	if authorizationRole(c.role).rank() == 0 {
		c.role = ""
	}
	if !profileMember(c.premium, "none|tier1|tier2|tier3") {
		c.premium = ""
	}
	if !profileMember(c.presence, "all|active|online|in_game|offline|recently_connected|recently_created|never_connected") {
		c.presence = "active"
	}
	if !profileMember(c.sort, "name|email|lastConnectedAt|createdAt|role|premium|totalDecks") {
		c.sort = "createdAt"
	}
	if c.direction != "asc" {
		c.direction = "desc"
	}
	return c
}
func adminRecent(t *time.Time, now time.Time) bool {
	return t != nil && !t.Before(now.AddDate(0, 0, -7)) && !t.After(now)
}
func (c adminListCriteria) matches(u adminUserRow, now time.Time) bool {
	if c.role != "" && c.role != string(u.role()) || c.premium != "" && c.premium != u.premium {
		return false
	}
	if c.query != "" && !strings.Contains(strings.ToLower(u.name), c.query) && !strings.Contains(strings.ToLower(u.email), c.query) {
		return false
	}
	switch c.presence {
	case "all":
		return true
	case "active":
		return u.active()
	case "recently_connected":
		return adminRecent(u.lastSeen, now)
	case "recently_created":
		return adminRecent(&u.created, now)
	case "never_connected":
		return u.lastSeen == nil
	default:
		return u.presence == c.presence
	}
}
func adminPremiumRank(s string) int {
	switch s {
	case "tier1":
		return 1
	case "tier2":
		return 2
	case "tier3":
		return 3
	}
	return 0
}
func compareAdminUsers(a, b adminUserRow, key string) int {
	switch key {
	case "name":
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	case "email":
		return strings.Compare(strings.ToLower(a.email), strings.ToLower(b.email))
	case "role":
		return a.rank - b.rank
	case "premium":
		return adminPremiumRank(a.premium) - adminPremiumRank(b.premium)
	case "totalDecks":
		return a.decks() - b.decks()
	case "lastConnectedAt":
		if a.lastSeen == nil {
			if b.lastSeen == nil {
				return 0
			}
			return -1
		}
		if b.lastSeen == nil {
			return 1
		}
		return a.lastSeen.Compare(*b.lastSeen)
	default:
		return a.created.Compare(b.created)
	}
}
func adminUserSummary(users []adminUserRow, now time.Time) map[string]int {
	result := map[string]int{"total": len(users), "online": 0, "recentlyConnected": 0, "recentlyCreated": 0, "neverConnected": 0, "totalDecks": 0, "tier0": 0, "tier1": 0, "tier2": 0, "tier3": 0}
	for _, u := range users {
		if u.active() {
			result["online"]++
		}
		if adminRecent(u.lastSeen, now) {
			result["recentlyConnected"]++
		}
		if adminRecent(&u.created, now) {
			result["recentlyCreated"]++
		}
		if u.lastSeen == nil {
			result["neverConnected"]++
		}
		result["totalDecks"] += u.decks()
		result["tier"+strconv.Itoa(adminPremiumRank(u.premium))]++
	}
	return result
}

type adminGroup struct {
	Code  *string `json:"code"`
	Name  *string `json:"name"`
	Count int     `json:"userCount"`
	Share int     `json:"share"`
}

func adminNormalized(v *string, normalize func(string) string) *string {
	if v == nil {
		return nil
	}
	s := normalize(strings.TrimSpace(*v))
	if s == "" {
		return nil
	}
	return &s
}
func adminGroupAdd(groups map[string]*adminGroup, code, name *string) {
	key := "unknown"
	if code != nil {
		key = *code
	}
	if groups[key] == nil {
		groups[key] = &adminGroup{Code: code, Name: name}
	}
	group := groups[key]
	group.Count++
	if group.Name == nil {
		group.Name = name
	}
}
func adminGroups(groups map[string]*adminGroup, total int) []adminGroup {
	out := []adminGroup{}
	for _, g := range groups {
		if total > 0 {
			g.Share = int(math.Round(float64(g.Count) * 100 / float64(total)))
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		a, b := strings.ToLower(valueOr(out[i].Name, "")), strings.ToLower(valueOr(out[j].Name, ""))
		if a != b {
			return a < b
		}
		return valueOr(out[i].Code, "") < valueOr(out[j].Code, "")
	})
	return out
}
func adminLocalization(users []adminUserRow) (map[string]any, []map[string]any) {
	breakdown := func(active bool) map[string]any {
		countries, continents, languages := map[string]*adminGroup{}, map[string]*adminGroup{}, map[string]*adminGroup{}
		total := 0
		for _, u := range users {
			if active && !u.active() {
				continue
			}
			total++
			code := adminNormalized(u.countryCode, strings.ToUpper)
			name := adminNormalized(u.countryName, func(s string) string { return s })
			adminGroupAdd(countries, code, name)
			cc, cn := adminContinent(code)
			adminGroupAdd(continents, cc, cn)
			lang := adminNormalized(&u.language, strings.ToLower)
			adminGroupAdd(languages, lang, lang)
		}
		return map[string]any{"totalUsers": total, "countries": adminGroups(countries, total), "continents": adminGroups(continents, total), "languages": adminGroups(languages, total)}
	}
	all := breakdown(false)
	countries := []map[string]any{}
	for _, g := range all["countries"].([]adminGroup) {
		countries = append(countries, map[string]any{"countryCode": g.Code, "countryName": g.Name, "userCount": g.Count, "share": g.Share})
	}
	return map[string]any{"all": all, "active": breakdown(true)}, countries
}
func (s service) adminUsers(w http.ResponseWriter, r *http.Request, principal adminPrincipal) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	eligible, err := s.recordActivity(ctx, r, principal.id)
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	tx, err := s.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	principal, err = loadAdminPrincipal(ctx, tx, principal.id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, 401, map[string]string{"error": "Authentication required."})
			return
		}
		fail()
		return
	}
	if !principal.canAccessAdmin() {
		writeJSON(w, 403, map[string]string{"error": "Admin access is required."})
		return
	}
	users, err := readAdminUserRows(ctx, tx, now, "")
	if err != nil {
		fail()
		return
	}
	c := parseAdminCriteria(r.URL.Query())
	if c.presence == "active" && c.fallback {
		other := false
		for _, u := range users {
			if u.id != principal.id && u.active() {
				other = true
				break
			}
		}
		if !other {
			c.presence = "recently_created"
		}
	}
	result := []adminUserRow{}
	for _, u := range users {
		if c.matches(u, now) {
			result = append(result, u)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		cmp := compareAdminUsers(result[i], result[j], c.sort)
		if cmp == 0 {
			return result[i].id < result[j].id
		}
		if c.direction == "asc" {
			return cmp < 0
		}
		return cmp > 0
	})
	total := len(result)
	if !c.paginate {
		c.limit = max(1, total)
	}
	pages := max(1, (total+c.limit-1)/c.limit)
	c.page = min(c.page, pages)
	start := (c.page - 1) * c.limit
	result = result[start:min(total, start+c.limit)]
	ids := []string{}
	for _, u := range result {
		ids = append(ids, u.id)
	}
	details, err := readAdminUserDetails(ctx, tx, ids, now)
	if err != nil {
		fail()
		return
	}
	views := []map[string]any{}
	for _, u := range result {
		views = append(views, u.view(details.providers[u.id], details.sessions[u.id], principal.canAccessModeration()))
	}
	localization, countries := adminLocalization(users)
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"users": views, "page": c.page, "limit": c.limit, "total": total, "totalPages": pages, "appliedStatus": c.presence, "summary": adminUserSummary(users, now), "countries": countries, "localizationSummary": localization})
}
func (s service) adminRevokeSessions(w http.ResponseWriter, r *http.Request, p adminPrincipal, targetID string) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	eligible, err := s.recordActivity(ctx, r, p.id)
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
	// Lock accounts in deterministic order before checking current permissions.
	if _, err = tx.Exec(ctx, `SELECT id FROM app_user WHERE id=ANY($1) ORDER BY id FOR UPDATE`, []string{p.id, targetID}); err != nil {
		fail()
		return
	}
	p, err = loadAdminPrincipal(ctx, tx, p.id)
	if err != nil {
		fail()
		return
	}
	if denied := adminManageUsers.check(p); denied != nil {
		writeJSON(w, denied.status, map[string]string{"error": denied.message})
		return
	}
	target, err := loadAdminPrincipal(ctx, tx, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "User not found."})
		return
	}
	if err != nil {
		fail()
		return
	}
	if denied := p.managePremiumAndPresence(target); denied != nil {
		writeJSON(w, denied.status, map[string]string{"error": denied.message})
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	if err = revokePasswordSessions(ctx, tx, targetID, now); err != nil {
		fail()
		return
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
	if tx.Commit(ctx) != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"user": rows[0].view(details.providers[targetID], details.sessions[targetID], true)})
}
