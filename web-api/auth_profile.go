package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

const profileAppLanguages = "en|fr|de|it|es|ja|zhs|pt|ru|nl|ca"
const profileThemes = "sunrise|arcade-neon-clash|candy-summoners|treasure-tavern|cyber-duel-arena|mystic-grove"
const profileStyles = "plain|basic-colorless|basic-silver|basic-green|basic-blue|basic-black|basic-plains|basic-mountain|copper-adventurer|emerald-warden|arcane-apprentice|crimson-vanguard|moonstone-initiate|obsidian-crown|astral-veil|ember-forge|jade-serpent|frost-runeblade|sanguine-royal|storm-vault|solar-edict|void-amethyst|iron-warden|oceanic-oracle|gilded-thorn|lunar-sentinel|crimson-engine|arcane-prism|necrosteel-relic|sapphire-comet|radiant-halo|umbral-rose|chronomancer"
const profileAvatars = "arcane-duelist|storm-seer|verdant-warden|rune-knight|ember-marshal|moonlit-necromancer|black-clad-mage|friendly-robot|ironroot-boar|elderwood-ent|shadow-necromancer|serpent-assassin|wandering-blade|abyssal-overlord|radiant-paladin|porcelain-priestess|chaos-court-mage|rootbound-dryad|leonine-champion|spectral-dragon-sage|emerald-prophet|temporal-scholar|mind-illusionist|dragonblood-shaman|wild-beastmaster|tidecaller-oracle|nightblade-agent|elder-dragon-tyrant|moonlit-vampire|crimson-patriarch|golden-lawkeeper|sky-law-artificer|sunlit-archon|living-metal-sage|volcanic-forger|nightmare-oracle|hawk-wildwarden|infernal-noble|moonstone-seer|obsidian-geomancer"

var profileHex = regexp.MustCompile("^#[0-9a-fA-F]{6}$")
var profileImage = regexp.MustCompile(`^data:(image/(?:png|jpeg|webp));base64,([A-Za-z0-9+/=]+)$`)
var profileGameFields = map[string]string{
	"showManaHelperOnStartup": "show_mana_helper_on_startup", "enableManaRow": "enable_mana_row", "autoApplyCommanderDamageToLife": "auto_apply_commander_damage_to_life", "gameAnimations": "game_animations", "chatNotificationSounds": "chat_notification_sounds", "combineChatAndGameLog": "combine_chat_and_game_log", "defaultBattlefieldLayout": "default_battlefield_layout", "showCardAlignmentHelper": "show_card_alignment_helper",
}

func profileMember(value, allowed string) bool {
	for _, item := range strings.Split(allowed, "|") {
		if value == item {
			return true
		}
	}
	return false
}
func profilePath(method, path string) bool {
	return (path == "/me" && (method == "GET" || method == "PATCH")) || (method == "PATCH" && (path == "/me/avatar" || path == "/me/display-name-style")) || (path == "/themes" && (method == "GET" || method == "PUT"))
}
func avatarImagePath(path string) (string, bool) {
	parts := strings.Split(path, "/")
	if len(parts) == 4 && parts[1] == "users" && parts[2] != "" && parts[3] == "avatar" {
		return parts[2], true
	}
	return "", false
}
func decodeProfileImage(value string) (string, []byte, bool) {
	m := profileImage.FindStringSubmatch(value)
	if m == nil {
		return "", nil, false
	}
	data, err := base64.StdEncoding.DecodeString(m[2])
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(m[2])
	}
	return m[1], data, err == nil
}
func (s service) profileAvatarImage(w http.ResponseWriter, r *http.Request, id string) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var image *string
	err := s.db.QueryRow(ctx, `SELECT avatar_image_data FROM app_user WHERE id=$1 AND avatar_type='upload'`, id).Scan(&image)
	w.Header().Set("X-CZ-Backend", "go")
	if errors.Is(err, pgx.ErrNoRows) || err == nil && image == nil {
		w.WriteHeader(404)
		return
	}
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "Internal server error."})
		return
	}
	mime, data, ok := decodeProfileImage(*image)
	if !ok {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write(data)
}
func profileColor(value, fallback string) string {
	if profileHex.MatchString(value) {
		return value
	}
	return fallback
}
func profileInitial(value, name string) string {
	chars := []rune(strings.TrimSpace(value))
	if len(chars) > 2 {
		chars = chars[:2]
	}
	if len(chars) == 0 {
		chars = []rune(strings.TrimSpace(name))
		if len(chars) > 1 {
			chars = chars[:1]
		}
	}
	if len(chars) == 0 {
		return "P"
	}
	upper := []rune(cases.Upper(language.Und).String(string(chars)))
	if len(upper) > 2 {
		upper = upper[:2]
	}
	return string(upper)
}
func profileGamePreferences(value any) (map[string]any, bool) {
	result := map[string]any{}
	if a, ok := value.([]any); ok && len(a) == 0 {
		return result, true
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, false
	}
	for key, value := range fields {
		col, ok := profileGameFields[key]
		if !ok {
			return nil, false
		}
		if key == "defaultBattlefieldLayout" {
			if value != "square" && value != "grid" {
				return nil, false
			}
		} else {
			if _, ok := value.(bool); !ok {
				return nil, false
			}
		}
		result[col] = value
	}
	return result, true
}
func profileAvatarUpdates(payload map[string]any, name string) (map[string]any, string) {
	kind := deckString(payload["type"])
	fields := map[string]any{"avatar_type": kind, "avatar_preset": nil, "avatar_image_data": nil}
	switch kind {
	case "initial":
		fields["avatar_initial_letter"] = profileInitial(deckString(payload["letter"]), name)
		fields["avatar_initial_background_color"] = profileColor(deckString(payload["backgroundColor"]), "#edcd83")
		fields["avatar_initial_text_color"] = profileColor(deckString(payload["textColor"]), "#16120a")
	case "preset":
		image := deckString(payload["imageUrl"])
		prefix := "assets/images/avatars/"
		if !strings.HasPrefix(image, prefix) || !strings.HasSuffix(image, ".png") || !profileMember(strings.TrimSuffix(strings.TrimPrefix(image, prefix), ".png"), profileAvatars) {
			return nil, "Selected avatar is not available."
		}
		fields["avatar_preset"] = image
	case "upload":
		image := deckString(payload["imageData"])
		_, data, ok := decodeProfileImage(image)
		if !ok || len(data) > 2097152 {
			return nil, "Avatar image must be a PNG, JPG or WEBP image up to 2MB."
		}
		fields["avatar_image_data"] = image
	default:
		return nil, "Avatar type must be initial, preset or upload."
	}
	return fields, ""
}
func (s service) profile(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	bad := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }
	c, ok := authenticate(r.Header.Get("Authorization"), s.secret, time.Now().Unix())
	if ok && c.Impersonated && r.Method != "GET" {
		bad(403, "Impersonated sessions cannot modify accounts.")
		return
	}
	if !ok {
		rejectAuthentication(w, c, false)
		return
	}
	eligible := true
	var err error
	if !c.Impersonated {
		eligible, err = s.recordActivity(ctx, r, c.ID)
	}
	if err != nil {
		fail()
		return
	}
	if !eligible {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
		return
	}
	path := r.URL.Path
	if r.Method == "GET" {
		if path == "/themes" {
			var theme string
			if err = s.db.QueryRow(ctx, `SELECT theme_id FROM app_user WHERE id=$1`, c.ID).Scan(&theme); err != nil {
				fail()
				return
			}
			writeJSON(w, 200, map[string]string{"themeId": theme})
			return
		}
		user, err := s.fullUser(ctx, s.db, c.ID)
		if err != nil {
			fail()
			return
		}
		writeJSON(w, 200, map[string]any{"user": user})
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<20))
	if err != nil {
		bad(400, "Invalid request.")
		return
	}
	var payload map[string]any
	if json.Unmarshal(raw, &payload) != nil {
		payload = nil
	}
	if _, ok := payload["email"]; path == "/me" && ok && s.registrationMail == nil {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		r.ContentLength = int64(len(raw))
		s.nativeRouteFailure(w, r)
		return
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(context.Background())
	// Registration and email verification use these same advisory keys.
	if path == "/me" {
		keys := []string{}
		if v, ok := payload["email"]; ok {
			email := strings.ToLower(strings.TrimSpace(deckString(v)))
			keys = append(keys, "auth.email:"+email)
		}
		if v, ok := payload["displayName"]; ok {
			name := strings.TrimSpace(deckString(v))
			keys = append(keys, "auth.name:"+strings.ToLower(name), "auth.handle:"+username(name))
		}
		for _, key := range keys {
			if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, key); err != nil {
				fail()
				return
			}
		}
	}
	var name, email string
	if err = tx.QueryRow(ctx, `SELECT display_name,email FROM app_user WHERE id=$1 FOR UPDATE`, c.ID).Scan(&name, &email); err != nil {
		fail()
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	fields := map[string]any{}
	changeEmail := ""
	switch path {
	case "/themes":
		theme := strings.TrimSpace(deckString(payload["themeId"]))
		if !profileMember(theme, profileThemes) || theme == "" {
			bad(400, "themeId is invalid.")
			return
		}
		fields["theme_id"] = theme
	case "/me/avatar":
		var message string
		fields, message = profileAvatarUpdates(payload, name)
		if message != "" {
			bad(400, message)
			return
		}
	case "/me/display-name-style":
		preset := strings.TrimSpace(deckString(payload["presetId"]))
		if preset == "" || !profileMember(preset, profileStyles) {
			bad(400, "Selected display name style is not available.")
			return
		}
		fields["display_name_style_preset"] = preset
		fields["display_name_style_text_color"] = nil
		if color := profileColor(deckString(payload["textColor"]), ""); color != "" {
			fields["display_name_style_text_color"] = color
		}
	case "/me":
		recognized := false
		if v, ok := payload["displayName"]; ok {
			recognized = true
			newName := strings.TrimSpace(deckString(v))
			if !validRegistrationName(newName) {
				bad(400, "User name must contain 2-20 chars.")
				return
			}
			var exists bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE id<>$1 AND (lower(display_name)=$2 OR public_handle=$3))`, c.ID, strings.ToLower(newName), username(newName)).Scan(&exists)
			if err != nil {
				fail()
				return
			}
			if exists {
				bad(409, "User name is already taken.")
				return
			}
			fields["display_name"] = newName
			fields["public_handle"] = username(newName)
		}
		for _, key := range []string{"cardLanguage", "appLanguage"} {
			if v, ok := payload[key]; ok {
				recognized = true
				lang := strings.ToLower(strings.TrimSpace(deckString(v)))
				allowed := profileAppLanguages
				col := "app_language"
				if key == "cardLanguage" {
					allowed += "|ko|zht"
					col = "card_language"
				}
				if lang == "" || !profileMember(lang, allowed) {
					bad(400, key+" is invalid.")
					return
				}
				fields[col] = lang
			}
		}
		if v, ok := payload["gamePreferences"]; ok {
			recognized = true
			updates, valid := profileGamePreferences(v)
			if !valid {
				bad(400, "gamePreferences is invalid.")
				return
			}
			for k, v := range updates {
				fields[k] = v
			}
		}
		if v, ok := payload["email"]; ok {
			recognized = true
			target := strings.ToLower(strings.TrimSpace(deckString(v)))
			if !validRegistrationEmail(target) {
				bad(400, "A valid email is required.")
				return
			}
			if target != strings.ToLower(email) {
				var exists bool
				err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM app_user WHERE id<>$1 AND lower(email)=$2)`, c.ID, target).Scan(&exists)
				if err != nil {
					fail()
					return
				}
				if exists {
					bad(409, "Email is already registered.")
					return
				}
				changeEmail = target
				fields["pending_email"] = target
			}
		}
		if !recognized {
			bad(400, "At least one profile field must be provided.")
			return
		}
	}
	if len(fields) > 0 {
		fields["updated_at"] = now
		cols := make([]string, 0, len(fields))
		for k := range fields {
			cols = append(cols, k)
		}
		sort.Strings(cols)
		args := []any{c.ID}
		assign := []string{}
		for _, col := range cols {
			args = append(args, fields[col])
			assign = append(assign, fmt.Sprintf("%s=$%d", col, len(args)))
		}
		_, err = tx.Exec(ctx, "UPDATE app_user SET "+strings.Join(assign, ",")+" WHERE id=$1", args...)
		if err != nil {
			var pe *pgconn.PgError
			if errors.As(err, &pe) && pe.Code == "23505" {
				bad(409, "User name is already taken.")
				return
			}
			fail()
			return
		}
	}
	result := map[string]any{}
	if path == "/themes" {
		result["themeId"] = fields["theme_id"]
	} else {
		user, err := s.fullUser(ctx, tx, c.ID)
		if err != nil {
			fail()
			return
		}
		result["user"] = user
	}
	var verification string
	if changeEmail != "" {
		verification, err = s.issueEmailVerification(ctx, tx, r, c.ID, changeEmail, "email_change", now)
		if err != nil {
			fail()
			return
		}
		result["emailChangeVerificationRequired"] = true
		if os.Getenv("APP_ENV") == "test" {
			result["emailVerificationToken"] = verification
		}
	}
	if err = tx.Commit(ctx); err != nil {
		fail()
		return
	}
	s.communityCache.invalidateRevision()
	if changeEmail != "" {
		s.registrationAudit("auth.email_change.requested", changeEmail, c.ID)
		s.sendVerification(changeEmail, c.ID, verification)
	}
	writeJSON(w, 200, result)
}
