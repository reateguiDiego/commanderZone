package main

import (
	"net/url"
	"testing"
)

func TestCommunityDiscoveryFilters(t *testing.T) {
	for _, raw := range []string{"type=invalid", "colors=CU", "colors=Z"} {
		q, _ := url.ParseQuery(raw)
		if _, ok := communityPreviewFilter(q, true); ok {
			t.Fatalf("accepted %s", raw)
		}
	}
	q, _ := url.ParseQuery("type=Artifact&colors=C")
	f, ok := communityPreviewFilter(q, false)
	if !ok || len(f.conditions) != 3 || len(f.args) != 1 {
		t.Fatalf("unexpected filter: %+v", f)
	}
}

func TestCommunityDiscoveryProjection(t *testing.T) {
	card := map[string]any{"cardFaces": []any{map[string]any{"type_line": "Legendary Creature", "image_uris": map[string]any{"art_crop": "face.jpg"}}}}
	if communityType(card) != "Legendary Creature" || communityTypeIcon(card) != "creature" || communityCrop(card) != "face.jpg" {
		t.Fatal("face fallback failed")
	}
	if slug := communityCardSlug("Éowyn, Shieldmaiden", "00000000-0000-0000-0000-123456789abc"); slug != "eowyn-shieldmaiden-56789abc" {
		t.Fatal(slug)
	}
}
