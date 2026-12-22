package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

func project(row map[string]any, pairs string) map[string]any {
	out := map[string]any{}
	for _, pair := range strings.Fields(pairs) {
		keys := strings.SplitN(pair, ":", 2)
		key := keys[0]
		if len(keys) == 2 {
			key = keys[1]
		}
		out[key] = row[keys[0]]
	}
	return out
}
func readObject(ctx context.Context, q queryer, sql string, args ...any) (map[string]any, error) {
	var raw []byte
	if err := q.QueryRow(ctx, sql, args...).Scan(&raw); err != nil {
		return nil, err
	}
	var obj map[string]any
	err := json.Unmarshal(raw, &obj)
	return obj, err
}
func readObjects(ctx context.Context, q queryer, sql string, args ...any) ([]map[string]any, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var raw []byte
		var obj map[string]any
		if err = rows.Scan(&raw); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(raw, &obj); err != nil {
			return nil, err
		}
		out = append(out, obj)
	}
	return out, rows.Err()
}
func date(v any) any {
	if v == nil {
		return nil
	}
	s, ok := v.(string)
	if !ok {
		return nil
	}
	t, err := time.Parse("2006-01-02T15:04:05", s)
	if err != nil {
		t, err = time.Parse("2006-01-02T15:04:05.999999", s)
	}
	if err != nil {
		return s
	}
	return atom(t)
}
func userFromRow(row map[string]any) (userView, error) {
	var u userView
	raw, err := json.Marshal(row)
	if err == nil {
		err = json.Unmarshal(raw, &u)
	}
	return u, err
}
func (s service) fullUser(ctx context.Context, q queryer, id string) (map[string]any, error) {
	// Select exactly the fields required by User::toArray; never load credentials.
	row, err := readObject(ctx, q, `SELECT to_jsonb(u) FROM (SELECT `+userColumns+`,email,email_verified_at,pending_email,card_language,app_language,theme_id,default_battlefield_layout,show_card_alignment_helper,show_mana_helper_on_startup,enable_mana_row,auto_apply_commander_damage_to_life,game_animations,chat_notification_sounds,combine_chat_and_game_log,premium_tier,created_at,updated_at FROM app_user WHERE id=$1) u`, id)
	if err != nil {
		return nil, err
	}
	u, err := userFromRow(row)
	if err != nil {
		return nil, err
	}
	result := u.public(false)
	for k, v := range project(row, "email pending_email:pendingEmail public_handle:publicHandle premium_tier:premiumTier") {
		result[k] = v
	}
	result["emailVerified"] = row["email_verified_at"] != nil
	result["publicPath"] = "/community/users/" + escapePath(username(u.Name))
	result["createdAt"] = date(row["created_at"])
	result["updatedAt"] = date(row["updated_at"])
	prefs := project(row, "card_language:cardLanguage app_language:appLanguage theme_id:themeId")
	prefs["game"] = project(row, "default_battlefield_layout:defaultBattlefieldLayout show_card_alignment_helper:showCardAlignmentHelper show_mana_helper_on_startup:showManaHelperOnStartup enable_mana_row:enableManaRow auto_apply_commander_damage_to_life:autoApplyCommanderDamageToLife game_animations:gameAnimations chat_notification_sounds:chatNotificationSounds combine_chat_and_game_log:combineChatAndGameLog")
	result["preferences"] = prefs
	roles := []string{"ROLE_USER"}
	rows, err := q.Query(ctx, `SELECT role_code FROM app_user_role WHERE user_id=$1 AND role_code<>'ROLE_USER' ORDER BY role_code`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var role string
		if err = rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	result["roles"] = roles
	return result, rows.Err()
}
func phpArray(v any) any {
	if v == nil {
		return []any{}
	}
	if m, ok := v.(map[string]any); ok && len(m) == 0 {
		return []any{}
	}
	return v
}
func scalar(v any) any {
	switch x := v.(type) {
	case string:
		if x != "" {
			return x
		}
	case float64:
		return fmt.Sprint(x)
	case bool:
		if x {
			return "1"
		}
	}
	return nil
}
func stats(v any) map[string]any {
	m, _ := v.(map[string]any)
	out := map[string]any{}
	for _, k := range strings.Fields("power toughness loyalty defense handModifier lifeModifier") {
		out[k] = scalar(m[k])
	}
	return out
}
func cardView(row map[string]any) map[string]any {
	out := project(row, "id scryfall_id:scryfallId oracle_id:oracleId name mana_cost:manaCost type_line:typeLine oracle_text:oracleText power toughness loyalty colors color_identity:colorIdentity legalities image_uris:imageUris has_rulings:hasRulings all_parts:allParts mana_value:manaValue is_game_changer:isGameChanger produced_mana:producedMana prices layout commander_legal:commanderLegal set_code:set set_name:setName rarity collector_number:collectorNumber lang printed_name:printedName flavor_name:flavorName")
	if name, ok := row["printed_name"].(string); ok && strings.TrimSpace(name) != "" {
		out["name"] = strings.TrimSpace(name)
	}
	legal, _ := row["legalities"].(map[string]any)
	if legal["future"] == "legal" {
		community := map[string]bool{"duel": true, "gladiator": true, "penny": true, "tlr": true, "paupercommander": true, "predh": true, "premodern": true, "oldschool": true}
		has, only := false, true
		for format, status := range legal {
			if status != "legal" || format == "future" {
				continue
			}
			if community[format] {
				has = true
			} else {
				only = false
			}
		}
		if has && only {
			legal["commander"] = "legal"
			out["commanderLegal"] = true
		}
	}
	for _, k := range strings.Fields("colors colorIdentity legalities imageUris allParts producedMana prices") {
		out[k] = phpArray(out[k])
	}
	rawStats, _ := row["face_stats"].(map[string]any)
	faces := []any{}
	if list, ok := rawStats["faces"].([]any); ok {
		for _, face := range list {
			m, _ := face.(map[string]any)
			v := stats(m)
			v["name"] = scalar(m["name"])
			faces = append(faces, v)
		}
	}
	out["faceStats"] = map[string]any{"root": stats(rawStats["root"]), "faces": faces}
	cardFaces := []any{}
	if list, ok := row["card_faces"].([]any); ok {
		for _, face := range list {
			m, _ := face.(map[string]any)
			v := project(m, "name mana_cost:manaCost type_line:typeLine oracle_text:oracleText power toughness loyalty defense hand_modifier:handModifier life_modifier:lifeModifier")
			for k, x := range v {
				v[k] = scalar(x)
			}
			v["colors"] = phpArray(m["colors"])
			v["imageUris"] = phpArray(m["image_uris"])
			cardFaces = append(cardFaces, v)
		}
	}
	out["cardFaces"] = cardFaces
	return out
}
func (s service) deckView(ctx context.Context, q queryer, id string) (map[string]any, error) {
	row, err := readObject(ctx, q, `SELECT to_jsonb(d) FROM deck d WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	out := project(row, "id name format is_valid:valid visibility slug public_slug:publicSlug creator_user_id:creatorUserId likes copies background_name:backgroundName sleeves_name:sleevesName folder_id:folderId")
	out["canonicalPath"] = nil
	if slug, ok := row["public_slug"].(string); ok {
		out["canonicalPath"] = "/community/decks/" + slug + "/"
	}
	cards, err := readObjects(ctx, q, `SELECT to_jsonb(c) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 AND dc.section='commander' ORDER BY dc.id`, id)
	if err != nil {
		return nil, err
	}
	commanders := []any{}
	for _, card := range cards {
		commanders = append(commanders, cardView(card))
	}
	out["commanders"] = commanders
	return out, nil
}
func (s service) roomView(ctx context.Context, q queryer, id string) (map[string]any, error) {
	row, err := readObject(ctx, q, `SELECT to_jsonb(r) FROM room r WHERE id=$1`, id)
	if err != nil {
		return nil, err
	}
	out := project(row, "id name status visibility format max_players:maxPlayers starting_life:startingLife timer_mode:timerMode timer_duration_seconds:timerDurationSeconds mulligan_rule:mulliganRule first_mulligan_free:firstMulliganFree game_id:gameId")
	out["createdAt"] = date(row["created_at"])
	out["updatedAt"] = date(row["updated_at"])
	out["owner"], err = s.fullUser(ctx, q, row["owner_id"].(string))
	if err != nil {
		return nil, err
	}
	players, err := readObjects(ctx, q, `SELECT to_jsonb(p) FROM room_player p WHERE room_id=$1 ORDER BY joined_at,id`, id)
	if err != nil {
		return nil, err
	}
	type player struct {
		view   map[string]any
		rolls  []int
		joined string
	}
	items := []player{}
	allRolled := len(players) > 0
	for _, p := range players {
		v := project(p, "id deck_id:deckId turn_roll:turnRoll")
		v["user"], err = s.fullUser(ctx, q, p["user_id"].(string))
		if err != nil {
			return nil, err
		}
		v["deck"] = nil
		if did, ok := p["deck_id"].(string); ok {
			v["deck"], err = s.deckView(ctx, q, did)
			if err != nil {
				return nil, err
			}
		}
		rolls := roomPlayerRolls(p)
		v["turnRolls"] = rolls
		allRolled = allRolled && len(rolls) > 0
		items = append(items, player{v, rolls, fmt.Sprint(p["joined_at"])})
	}
	if allRolled {
		sort.SliceStable(items, func(i, j int) bool {
			a, b := items[i], items[j]
			for k := 0; k < len(a.rolls) || k < len(b.rolls); k++ {
				x, y := -1, -1
				if k < len(a.rolls) {
					x = a.rolls[k]
				}
				if k < len(b.rolls) {
					y = b.rolls[k]
				}
				if x != y {
					return x > y
				}
			}
			return a.joined < b.joined
		})
	}
	views := []any{}
	for _, p := range items {
		views = append(views, p.view)
	}
	out["players"] = views
	logs, err := readObjects(ctx, q, `SELECT to_jsonb(l) FROM room_waiting_log_entry l WHERE room_id=$1 ORDER BY created_at,id`, id)
	if err != nil {
		return nil, err
	}
	waiting := []any{}
	for _, l := range logs {
		v := project(l, "id label tone")
		v["createdAt"] = date(l["created_at"])
		waiting = append(waiting, v)
	}
	out["waitingLog"] = waiting
	return out, nil
}
