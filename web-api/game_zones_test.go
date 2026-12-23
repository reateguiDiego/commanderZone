package main

import (
	"net/http/httptest"
	"testing"
)

func TestZoneFiltersAndPagination(t *testing.T) {
	cards := []map[string]any{{"name": "Ángel", "typeLine": "Creature", "instanceId": "1"}, {"name": "Hidden card", "hidden": true, "instanceId": "2"}, {"name": "ÁNGEL of Light", "typeLine": "Creature — Angel", "instanceId": "3"}}
	page, total := filterZoneCards(cards, httptest.NewRequest("GET", "/?type=CREATURE&search=%C3%A1ngel&limit=1&offset=1", nil))
	if total != 2 || len(page) != 1 || page[0]["instanceId"] != "3" {
		t.Fatalf("unexpected page: %v %d", page, total)
	}
	page, total = filterZoneCards(cards, httptest.NewRequest("GET", "/?offset=9999", nil))
	if total != 3 || len(page) != 0 {
		t.Fatal(page, total)
	}
	page, total = filterZoneCards(cards, httptest.NewRequest("GET", "/?limit=0&offset=-1", nil))
	if total != 3 || len(page) != 1 {
		t.Fatal(page, total)
	}
}

func TestZoneHiddenIdentityAndGeneratedCard(t *testing.T) {
	hidden := zoneCardView(map[string]any{"hidden": true, "name": "Hidden card", "cardKey": "secret", "instanceId": "placeholder"}, map[string]any{"name": "secret", "scryfallId": "secret"}, "hand", "b", "a")
	if hidden["name"] != "Hidden card" || hidden["cardKey"] != nil || hidden["scryfallId"] != nil {
		t.Fatal(hidden)
	}
	visible := zoneCardView(map[string]any{"instanceId": "token", "isToken": true, "mutableStats": map[string]any{"power": 3}}, map[string]any{"name": "Token", "baseStats": map[string]any{"power": 1}}, "battlefield", "b", "a")
	if visible["power"] != 3 || visible["defaultPower"] != 1 || visible["name"] != "Token" {
		t.Fatal(visible)
	}
}
