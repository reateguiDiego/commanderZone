package main

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var importBan = regexp.MustCompile(`\b(sticker|attraction)\b`)
var importAnte = regexp.MustCompile(`\bante\b`)
var importCopyLimit = regexp.MustCompile(`a deck can have up to ([a-z0-9]+) cards named`)
var namedPartner = regexp.MustCompile(`^partner\s+with\s+(.+?)(?:\s*\([^)]*\))?$`)
var partnerAbility = regexp.MustCompile(`^(partner|friends forever|choose a background|doctor's companion)(?:\s*\([^)]*\)|\s*[-–—]\s*.+)?$`)

func importPairAbility(c map[string]any) (string, string) {
	for _, raw := range decklistBreak.Split(deckString(c["oracle_text"]), -1) {
		line := strings.ToLower(strings.Join(strings.Fields(raw), " "))
		if m := namedPartner.FindStringSubmatch(line); m != nil {
			return "named", m[1]
		}
		line = strings.NewReplacer("‘", "'", "’", "'").Replace(line)
		if m := partnerAbility.FindStringSubmatch(line); m != nil {
			return m[1], ""
		}
	}
	return "", ""
}
func importPair(a, b map[string]any) bool {
	aa, an := importPairAbility(a)
	ba, bn := importPairAbility(b)
	at, bt := strings.ToLower(deckString(a["type_line"])), strings.ToLower(deckString(b["type_line"]))
	legend := func(t string) bool { return strings.Contains(t, "legendary") && strings.Contains(t, "creature") }
	doctor := func(t string) bool {
		return legend(t) && strings.Contains(t, "time lord") && strings.Contains(t, "doctor")
	}
	if commanderCandidate(a) && commanderCandidate(b) {
		if aa == ba && (aa == "partner" || aa == "friends forever" || aa == "named" && an == deckString(b["normalized_name"]) && bn == deckString(a["normalized_name"])) {
			return true
		}
	}
	return aa == "choose a background" && commanderCandidate(a) && strings.Contains(bt, "background") || ba == "choose a background" && commanderCandidate(b) && strings.Contains(at, "background") || aa == "doctor's companion" && legend(at) && doctor(bt) || ba == "doctor's companion" && legend(bt) && doctor(at)
}

func commanderCopyLimit(c map[string]any) int {
	oracle := strings.ToLower(deckString(c["oracle_text"]))
	if strings.Contains(deckString(c["type_line"]), "Basic") || strings.Contains(oracle, "a deck can have any number of cards named") {
		return -1
	}
	if m := importCopyLimit.FindStringSubmatch(oracle); m != nil {
		if n, e := strconv.Atoi(m[1]); e == nil {
			return n
		}
		for i, w := range strings.Fields("one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen seventeen eighteen nineteen twenty") {
			if w == m[1] {
				return i + 1
			}
		}
	}
	return 1
}

type commanderIssue struct {
	Code        string   `json:"code"`
	Title       string   `json:"title"`
	Detail      string   `json:"detail"`
	Cards       []string `json:"cards"`
	DeckCardIDs []string `json:"deckCardIds,omitempty"`
}

type validationCardReference struct {
	ID      string
	Name    string
	Section string
}

func attachValidationCardIDs(issues []commanderIssue, cards []validationCardReference) {
	for i := range issues {
		issue := &issues[i]
		seen := map[string]bool{}
		for _, name := range issue.Cards {
			for _, card := range cards {
				if card.Name != name || seen[card.ID] {
					continue
				}
				if strings.HasPrefix(issue.Code, "commander.") && card.Section != "commander" {
					continue
				}
				if (issue.Code == "card.singleton_violation" || issue.Code == "card.color_identity_violation") && card.Section != "main" {
					continue
				}
				seen[card.ID] = true
				issue.DeckCardIDs = append(issue.DeckCardIDs, card.ID)
			}
		}
	}
}

type commanderValidation struct {
	Valid     bool             `json:"valid"`
	Format    string           `json:"format"`
	Counts    map[string]int   `json:"counts"`
	Commander map[string]any   `json:"commander"`
	Errors    []commanderIssue `json:"errors"`
	Warnings  []commanderIssue `json:"warnings"`
}

func validateCommanderDeck(ctx context.Context, q queryer, id, format string) (commanderValidation, error) {
	rows, err := readObjects(ctx, q, `SELECT jsonb_build_object('entryId',dc.id,'quantity',dc.quantity,'section',dc.section,'card',to_jsonb(c)) FROM deck_card dc JOIN card c ON c.id=dc.card_id WHERE dc.deck_id=$1 ORDER BY dc.id`, id)
	if err != nil {
		return commanderValidation{}, err
	}
	return validateCommanderRows(rows, format)
}

func validateCommanderRows(rows []map[string]any, format string) (commanderValidation, error) {
	result := commanderValidation{Format: format, Counts: map[string]int{"total": 0, "main": 0, "commander": 0, "sideboard": 0, "maybeboard": 0}, Commander: map[string]any{"mode": "invalid", "names": []string{}, "colorIdentity": []string{}}, Errors: []commanderIssue{}, Warnings: []commanderIssue{}}
	seen := map[string]bool{}
	issue := func(code, title, detail string, cards ...string) {
		if cards == nil {
			cards = []string{}
		}
		key := code + "|" + title + "|" + detail + "|" + strings.Join(cards, ",")
		if !seen[key] {
			seen[key] = true
			result.Errors = append(result.Errors, commanderIssue{Code: code, Title: title, Detail: detail, Cards: cards})
		}
	}
	if strings.ToLower(strings.TrimSpace(format)) != "commander" {
		issue("deck.format.unsupported", "Unsupported deck format", format+" is not supported by the deck validator.")
		return result, nil
	}
	result.Format = "commander"
	commanders := []map[string]any{}
	main := []map[string]any{}
	copies := map[string]int{}
	colors := map[string]bool{}
	allowed := []string{}
	names := []string{}
	references := []validationCardReference{}
	for _, r := range rows {
		quantity := max(1, int(r["quantity"].(float64)))
		section := deckString(r["section"])
		if _, ok := result.Counts[section]; ok {
			result.Counts[section] += quantity
		}
		if section != "main" && section != "commander" {
			continue
		}
		result.Counts["total"] += quantity
		c := r["card"].(map[string]any)
		name := deckString(c["name"])
		references = append(references, validationCardReference{ID: deckString(r["entryId"]), Name: name, Section: section})
		view := cardView(c)
		legal, _ := view["legalities"].(map[string]any)
		legality := strings.TrimSpace(deckString(legal["commander"]))
		typ := strings.ToLower(deckString(c["type_line"]))
		oracle := strings.ToLower(deckString(c["oracle_text"]))
		if legality == "" {
			issue("card.data_insufficient", "Card data is insufficient", name+" does not provide enough Commander legality metadata.", name)
		}
		reason := ""
		switch {
		case strings.Contains(typ, "conspiracy"):
			reason = name + " is banned in Commander because Conspiracy cards are banned."
		case importAnte.MatchString(oracle):
			reason = name + " is banned in Commander because it references ante."
		case importBan.MatchString(typ + "\n" + oracle):
			reason = name + " is banned in Commander because it brings sticker or Attraction mechanics into the game."
		}
		if legality == "banned" || reason != "" {
			if reason == "" {
				reason = name + " is banned in Commander."
			}
			issue("card.commander_banned", "Card is banned in Commander", reason, name)
		} else if legality != "" && legality != "legal" || view["commanderLegal"] != true {
			status := legality
			if status == "" {
				status = "not legal"
			}
			issue("card.commander_not_legal", "Card is not legal in Commander", fmt.Sprintf("%s is marked as %s in Commander.", name, status), name)
		}
		if section == "commander" {
			commanders = append(commanders, c)
			names = append(names, name)
			if list, ok := c["color_identity"].([]any); ok {
				for _, v := range list {
					color := deckString(v)
					if !colors[color] {
						colors[color] = true
						allowed = append(allowed, color)
					}
				}
			}
			continue
		}
		main = append(main, c)
		key := deckString(c["normalized_name"])
		if key == "" {
			key = strings.ToLower(strings.TrimSpace(deckHandleSpace.ReplaceAllString(name, " ")))
		}
		copies[key] += quantity
		limit := commanderCopyLimit(c)
		if limit >= 0 && copies[key] > limit {
			issue("card.singleton_violation", "Singleton violation", fmt.Sprintf("%s appears %d times in the main deck; Commander allows up to %d.", name, copies[key], limit), name)
		}
	}
	if result.Counts["total"] != 100 {
		issue("deck.size.invalid", "Invalid deck size", fmt.Sprintf("Commander decks must contain exactly 100 playable cards; current total is %d.", result.Counts["total"]))
	}
	mode := "invalid"
	switch len(commanders) {
	case 0:
		issue("commander.missing", "Missing commander", "A Commander deck needs at least one commander card.")
	case 1:
		if commanderCandidate(commanders[0]) {
			mode = "single"
		} else {
			issue("commander.invalid", "Commander card is invalid", names[0]+" must be a legendary creature, legendary Vehicle, legendary Spacecraft with power/toughness, or explicitly say it can be your commander.", names[0])
		}
	case 2:
		if importPair(commanders[0], commanders[1]) {
			mode = "pair"
		} else {
			issue("commander.pair_unsupported", "Commander pair is not supported", "The two selected commanders do not match a supported pairing rule.", names...)
		}
	default:
		issue("commander.too_many", "Too many commanders", "Commander decks can use one commander, or a legal two-card pairing.", names...)
	}
	if len(commanders) > 0 {
		for _, c := range main {
			if list, ok := c["color_identity"].([]any); ok {
				for _, v := range list {
					if !colors[deckString(v)] {
						name := deckString(c["name"])
						issue("card.color_identity_violation", "Color identity issue", name+" includes colors outside the command zone identity.", name)
						break
					}
				}
			}
		}
	}
	result.Commander = map[string]any{"mode": mode, "names": names, "colorIdentity": allowed}
	attachValidationCardIDs(result.Errors, references)
	attachValidationCardIDs(result.Warnings, references)
	result.Valid = len(result.Errors) == 0
	return result, nil
}
func importDeckValid(ctx context.Context, q queryer, id string) (bool, error) {
	result, err := validateCommanderDeck(ctx, q, id, "commander")
	return result.Valid, err
}
func deckValidationRoute(method, path string) bool {
	p := strings.Split(strings.TrimPrefix(path, "/"), "/")
	return method == "POST" && len(p) == 3 && p[0] == "decks" && p[2] == "validate-commander"
}
func (s service) validateDeck(ctx context.Context, w http.ResponseWriter, r *http.Request, owner string) {
	id := strings.Split(r.URL.Path, "/")[2]
	internal := func() { writeJSON(w, 500, map[string]string{"error": "Internal server error."}) }
	tx, err := s.db.Begin(ctx)
	if err != nil {
		internal()
		return
	}
	defer tx.Rollback(context.Background())
	var format string
	err = tx.QueryRow(ctx, `SELECT format FROM deck WHERE id=$1 AND owner_id=$2 FOR UPDATE`, id, owner).Scan(&format)
	if err == pgx.ErrNoRows {
		writeJSON(w, 404, map[string]string{"error": "Deck not found."})
		return
	}
	if err != nil {
		internal()
		return
	}
	result, err := validateCommanderDeck(ctx, tx, id, format)
	if err != nil {
		internal()
		return
	}
	if err = persistDeckValidity(ctx, tx, id, result.Valid); err != nil {
		internal()
		return
	}
	if err = tx.Commit(ctx); err != nil {
		internal()
		return
	}
	s.communityCache.invalidateRevision()
	writeJSON(w, 200, result)
}
func persistDeckValidity(ctx context.Context, tx pgx.Tx, id string, valid bool) error {
	_, err := tx.Exec(ctx, `UPDATE deck SET is_valid=$2,updated_at=now() AT TIME ZONE 'UTC' WHERE id=$1 AND is_valid IS DISTINCT FROM $2`, id, valid)
	return err
}
