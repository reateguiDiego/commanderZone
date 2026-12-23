package main

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestProfilePreferences(t *testing.T) {
	fields, ok := profileGamePreferences(map[string]any{"defaultBattlefieldLayout": "square", "enableManaRow": false})
	if !ok || fields["default_battlefield_layout"] != "square" || fields["enable_mana_row"] != false {
		t.Fatal(fields)
	}
	for _, value := range []any{nil, []any{true}, map[string]any{"unknown": true}, map[string]any{"gameAnimations": "false"}, map[string]any{"defaultBattlefieldLayout": "other"}} {
		if _, ok := profileGamePreferences(value); ok {
			t.Fatal("invalid preferences accepted")
		}
	}
	if profileMember("en|fr", profileAppLanguages) {
		t.Fatal("invalid language accepted")
	}
}
func TestProfileAvatar(t *testing.T) {
	fields, msg := profileAvatarUpdates(map[string]any{"type": "initial", "letter": " ál ", "backgroundColor": "bad", "textColor": "#FFFFFF"}, "Player")
	if msg != "" || fields["avatar_initial_letter"] != "ÁL" || fields["avatar_initial_background_color"] != "#edcd83" || fields["avatar_initial_text_color"] != "#FFFFFF" {
		t.Fatal(fields, msg)
	}
	_, msg = profileAvatarUpdates(map[string]any{"type": "preset", "imageUrl": "assets/images/avatars/obsidian-geomancer.png"}, "Player")
	if msg != "" {
		t.Fatal(msg)
	}
	_, msg = profileAvatarUpdates(map[string]any{"type": "preset", "imageUrl": "assets/images/avatars/not-ours.png"}, "Player")
	if msg == "" {
		t.Fatal("unknown preset accepted")
	}
	for _, size := range []int{2097152, 2097153} {
		image := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", size)))
		_, msg = profileAvatarUpdates(map[string]any{"type": "upload", "imageData": image}, "Player")
		if (msg == "") != (size == 2097152) {
			t.Fatal("incorrect avatar size validation")
		}
	}
}
