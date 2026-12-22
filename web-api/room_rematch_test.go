package main

import "testing"

func TestRematchOutcome(t *testing.T) {
	members := []map[string]any{{"user_id": "a"}, {"user_id": "b"}}
	game := map[string]any{"status": "active", "rematch_state": map[string]any{"votes": map[string]any{}}}
	votes := rematchVotes(game)
	assert := func(want string, count int) {
		t.Helper()
		got, eligible := rematchOutcome(game, members)
		if got != want || len(eligible) != count {
			t.Fatalf("got %s %v, want %s %d", got, eligible, want, count)
		}
	}
	assert("waiting_for_game_end", 0)
	game["status"] = "finished"
	assert("waiting_for_votes", 0)
	votes["a"] = map[string]any{"vote": "play_again"}
	assert("waiting_for_votes", 0)
	votes["b"] = map[string]any{"vote": "leave_room"}
	assert("room_deleted", 0)
	votes["b"] = map[string]any{"vote": "play_again"}
	assert("room_ready", 2)
	game["requires_moderation_review"] = true
	assert("room_deleted", 0)
	members = nil
	assert("room_deleted", 0)
}
