package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var roomLimitPattern = regexp.MustCompile(`^[1-9][0-9]{0,2}$`)
var roomCursorIDPattern = regexp.MustCompile(`^[0-9a-f-]{36}$`)

func roomReadPath(path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return len(p) == 1 && p[0] == "rooms" || len(p) == 2 && p[0] == "rooms" && p[1] != "invites"
}
func roomPresencePath(method, path string) bool {
	p := strings.Split(strings.Trim(path, "/"), "/")
	return method == "POST" && len(p) == 3 && p[0] == "rooms" && p[2] == "presence"
}
func maskedRoomUser(id string) map[string]any {
	return map[string]any{"id": id, "email": "", "displayName": "XXXX", "roles": []string{"ROLE_USER"}, "displayNameStyle": map[string]any{"type": "plain", "presetId": "plain"}, "avatar": map[string]any{"type": "initial", "imageUrl": nil}}
}
func roomListUser(row map[string]any) map[string]any {
	u, _ := userFromRow(row)
	v := u.public(false)
	v["email"] = ""
	v["roles"] = []string{"ROLE_USER"}
	v["publicHandle"] = u.Handle
	v["publicPath"] = nil
	if u.Handle != nil {
		v["publicPath"] = "/community/users/" + escapePath(*u.Handle)
	}
	return v
}
func (s service) listRooms(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) bool {
	query := r.URL.Query()
	limitRaw := query.Get("limit")
	if !query.Has("limit") {
		limitRaw = "50"
	}
	status := query.Get("status")
	if !query.Has("status") {
		status = "active"
	}
	limit, _ := strconv.Atoi(limitRaw)
	fail := func(message string) bool { writeJSON(w, 400, map[string]string{"error": message}); return true }
	if !roomLimitPattern.MatchString(limitRaw) {
		return fail("Invalid room limit (1-100).")
	}
	if limit > 100 || status != "active" && status != "all" {
		return fail("Unsupported room status filter or limit (1-100).")
	}
	args := []any{limit + 1}
	after := ""
	if query.Has("cursor") {
		raw := query.Get("cursor")
		decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(raw, "="))
		var key []any
		if len(raw) > 1024 || err != nil || json.Unmarshal(decoded, &key) != nil || len(key) != 6 || key[0] != float64(1) || key[1] != viewer || key[2] != status {
			return fail("Invalid room cursor.")
		}
		rank, ok := key[3].(float64)
		name, nok := key[4].(string)
		id, iok := key[5].(string)
		if !ok || !nok || !iok || len(name) > 120 || !roomCursorIDPattern.MatchString(id) || (rank != 0 && rank != 10 && rank != 20 && rank != 100 && rank != 110 && rank != 120) {
			return fail("Invalid room cursor.")
		}
		args = append(args, int(rank), name, id)
		after = `WHERE (list_rank,name COLLATE "C",id)>($2,$3 COLLATE "C",$4)`
	}
	rows, err := readObjects(ctx, s.db, `WITH eligible AS MATERIALIZED(SELECT r.* FROM room r WHERE r.status='waiting' AND r.game_id IS NULL UNION ALL SELECT r.* FROM room r WHERE r.status='started' AND EXISTS(SELECT 1 FROM game g WHERE g.id=r.game_id AND g.status='active')), ranked AS(SELECT e.*,(CASE WHEN visibility='public' THEN 0 ELSE 100 END+CASE WHEN status='waiting' AND (SELECT count(*) FROM room_player p WHERE p.room_id=e.id)<max_players THEN 0 WHEN status='waiting' THEN 10 ELSE 20 END) list_rank FROM eligible e) SELECT to_jsonb(ranked) FROM ranked `+after+` ORDER BY list_rank,name COLLATE "C",id LIMIT $1`, args...)
	if err != nil {
		return false
	}
	if len(rows) == 0 {
		writeJSON(w, 200, map[string]any{"data": []any{}, "nextCursor": nil})
		return true
	}
	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		raw, _ := json.Marshal([]any{1, viewer, status, last["list_rank"], last["name"], last["id"]})
		next = base64.RawURLEncoding.EncodeToString(raw)
	}
	ids := []string{}
	visible := map[string]bool{}
	usersNeeded := map[string]bool{viewer: true}
	for _, row := range rows {
		id := deckString(row["id"])
		ids = append(ids, id)
		visible[id] = row["visibility"] == "public" || row["owner_id"] == viewer
		if visible[id] {
			usersNeeded[deckString(row["owner_id"])] = true
		}
	}
	players, err := readObjects(ctx, s.db, `SELECT to_jsonb(p) FROM room_player p WHERE room_id=ANY($1::varchar[]) ORDER BY joined_at,id`, ids)
	if err != nil {
		return false
	}
	for _, p := range players {
		if visible[deckString(p["room_id"])] {
			usersNeeded[deckString(p["user_id"])] = true
		}
	}
	userIDs := []string{}
	for id := range usersNeeded {
		userIDs = append(userIDs, id)
	}
	userRows, err := readObjects(ctx, s.db, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+` FROM app_user WHERE id=ANY($1::varchar[])) u`, userIDs)
	if err != nil {
		return false
	}
	users := map[string]map[string]any{}
	for _, u := range userRows {
		users[deckString(u["id"])] = roomListUser(u)
	}
	byRoom := map[string][]any{}
	for _, p := range players {
		id := deckString(p["room_id"])
		v := project(p, "id deck_id:deckId turn_roll:turnRoll turn_rolls:turnRolls")
		if visible[id] || p["user_id"] == viewer {
			v["user"] = users[deckString(p["user_id"])]
		} else {
			v["user"] = maskedRoomUser("private-player-" + deckString(p["id"]))
			v["deckId"], v["turnRoll"], v["turnRolls"] = nil, nil, []any{}
		}
		byRoom[id] = append(byRoom[id], v)
	}
	data := []any{}
	for _, row := range rows {
		id := deckString(row["id"])
		v := project(row, "id name status visibility format max_players:maxPlayers starting_life:startingLife timer_mode:timerMode timer_duration_seconds:timerDurationSeconds mulligan_rule:mulliganRule first_mulligan_free:firstMulliganFree game_id:gameId")
		v["owner"] = maskedRoomUser("private-host-" + id)
		if visible[id] {
			v["owner"] = users[deckString(row["owner_id"])]
		}
		v["players"] = byRoom[id]
		if byRoom[id] == nil {
			v["players"] = []any{}
		}
		data = append(data, v)
	}
	writeJSON(w, 200, map[string]any{"data": data, "nextCursor": next})
	return true
}
func (s service) roomPresence(ctx context.Context, w http.ResponseWriter, r *http.Request, user string) bool {
	id := strings.Split(r.URL.Path, "/")[2]
	var seen *time.Time
	err := s.db.QueryRow(ctx, `WITH eligible AS (SELECT u.id,u.last_seen_at FROM app_user u WHERE u.id=$2 AND EXISTS(SELECT 1 FROM room_player p JOIN room r ON r.id=p.room_id WHERE p.room_id=$1 AND p.user_id=$2 AND r.status='waiting' AND r.game_id IS NULL AND NOT EXISTS(SELECT 1 FROM table_assistant_room a WHERE a.room_id=r.id))) UPDATE app_user u SET last_seen_at=CURRENT_TIMESTAMP,updated_at=CURRENT_TIMESTAMP FROM eligible WHERE u.id=eligible.id RETURNING eligible.last_seen_at`, id, user).Scan(&seen)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Room not found."})
		return true
	}
	if err != nil {
		return false
	}
	if seen == nil || seen.Before(time.Now().Add(-5*time.Minute)) {
		if err = s.publishPresence(ctx, user, "online"); err != nil {
			writeJSON(w, 500, map[string]string{"error": "Internal server error."})
			return true
		}
	}
	w.Header().Set("X-CZ-Backend", "go")
	w.WriteHeader(204)
	return true
}

// roomDetail preserves direct-link access for waiting rooms and restricts
// started rooms to their owner and participants.
func (s service) roomDetail(ctx context.Context, w http.ResponseWriter, r *http.Request, viewer string) bool {
	if r.URL.Path == "/rooms/current" {
		return s.currentRoom(ctx, w, viewer)
	}
	id := strings.Split(r.URL.Path, "/")[2]
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false
	}
	defer tx.Rollback(context.Background())
	var status, owner string
	var member bool
	err = tx.QueryRow(ctx, `SELECT r.status,r.owner_id,EXISTS(SELECT 1 FROM room_player p WHERE p.room_id=r.id AND p.user_id=$2) FROM room r WHERE r.id=$1`, id, viewer).Scan(&status, &owner, &member)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Room not found."})
		return true
	}
	if err != nil {
		return false
	}
	if status == "archived" || (status != "waiting" && owner != viewer && !member) {
		writeJSON(w, 403, map[string]string{"error": "Room access denied."})
		return true
	}
	room, err := s.roomView(ctx, tx, id)
	if err != nil {
		return false
	}
	if err = s.enrichRoomBrackets(ctx, tx, room); err != nil {
		return false
	}
	if err = tx.Commit(ctx); err != nil {
		return false
	}
	if err = s.localizeRoomCommanders(ctx, room, viewer); err != nil {
		return false
	}
	writeJSON(w, 200, map[string]any{"room": room})
	return true
}

// currentRoom projects membership, room settings and turn information without
// serializing the game snapshot or room player decks.
func (s service) currentRoom(ctx context.Context, w http.ResponseWriter, viewer string) bool {
	row, err := readObject(ctx, s.db, `SELECT jsonb_build_object(
		'id',r.id,'name',r.name,'status',r.status,'visibility',r.visibility,'format',r.format,
		'maxPlayers',r.max_players,'startingLife',r.starting_life,'timerMode',r.timer_mode,
		'timerDurationSeconds',r.timer_duration_seconds,'mulliganRule',r.mulligan_rule,
		'firstMulliganFree',r.first_mulligan_free,'playerCount',(SELECT count(*) FROM room_player WHERE room_id=r.id),
		'gameId',r.game_id,'ownerId',r.owner_id,'playerId',p.id,'deckId',p.deck_id,'deckName',d.name,
		'turnNumber',g.snapshot::jsonb->'turn'->'number','language',u.card_language
	) FROM room_player p JOIN room r ON r.id=p.room_id JOIN app_user u ON u.id=p.user_id
	LEFT JOIN deck d ON d.id=p.deck_id LEFT JOIN game g ON g.id=r.game_id
	WHERE p.user_id=$1 AND r.status<>'archived' ORDER BY r.created_at DESC,r.id DESC LIMIT 1`, viewer)
	if err == pgx.ErrNoRows {
		writeJSON(w, 200, map[string]any{"room": nil, "player": nil, "turn": nil, "viewerRole": nil})
		return true
	}
	if err != nil {
		return false
	}
	summary := project(row, "id name status visibility format maxPlayers startingLife timerMode timerDurationSeconds mulliganRule firstMulliganFree playerCount gameId ownerId")
	player := project(row, "playerId deckId deckName")
	player["deckImageUrl"] = nil
	if id := deckString(row["deckId"]); id != "" {
		cards, e := readObjects(ctx, s.db, `SELECT to_jsonb(c) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander' ORDER BY dc.id`, id)
		if e != nil {
			return false
		}
		ids := []string{}
		for _, c := range cards {
			ids = append(ids, deckString(c["scryfall_id"]))
		}
		views, e := s.loadCardViews(ctx, ids, deckString(row["language"]), true)
		if e != nil {
			return false
		}
		for _, c := range cards {
			images := analysisMap(c["image_uris"])
			if v := views[deckString(c["scryfall_id"])]; v != nil {
				if m := analysisMap(v["imageUris"]); m != nil {
					images = m
				}
			}
			for _, key := range []string{"art_crop", "border_crop", "normal"} {
				if url := deckString(images[key]); url != "" {
					player["deckImageUrl"] = url
					break
				}
			}
			if player["deckImageUrl"] != nil {
				break
			}
		}
	}
	var turn any
	if v, ok := row["turnNumber"].(float64); ok {
		turn = int(v)
	} else if v, ok := row["turnNumber"].(string); ok {
		if n, e := strconv.ParseFloat(v, 64); e == nil {
			turn = int(n)
		}
	}
	role := "player"
	if row["ownerId"] == viewer {
		role = "owner_player"
	}
	writeJSON(w, 200, map[string]any{"room": summary, "player": player, "turn": map[string]any{"number": turn}, "viewerRole": role})
	return true
}
