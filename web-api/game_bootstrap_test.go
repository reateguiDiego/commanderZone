package main

import "testing"

func TestBootstrapStaticCatalogPrivacyAndIdentity(t *testing.T) {
	hidden := map[string]any{"instanceId": "p-hidden-hand-0", "hidden": true, "cardKey": "secret"}
	if bootstrapCardReference(hidden) != "instance:p-hidden-hand-0" {
		t.Fatal("hidden identity exposed")
	}
	visible := map[string]any{"instanceId": "a", "cardKey": "scryfall:example:hash"}
	bundle := map[string]any{"scryfallId": "example", "cardVersion": "hash", "name": "Island"}
	public := bootstrapStaticCard(visible, bundle, "en", "battlefield")
	private := bootstrapStaticCard(visible, bundle, "en", "hand")
	if bootstrapCatalogKey(public) == bootstrapCatalogKey(private) || public["cardRef"] != "scryfall:example:hash" {
		t.Fatal(public, private)
	}
}
