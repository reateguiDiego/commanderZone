package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	runtimesvc "commanderzone/game-runtime/internal/runtime"
)

func TestDebugRegistryIsolatedAndBounded(t *testing.T) {
	s := NewWebSocketServer(nil, runtimesvc.NewServiceWithStore(nil, 8, nil))
	if !s.debug.observe("a") || !s.debug.observe("b") {
		t.Fatal("observe failed")
	}
	for i := 0; i < 150; i++ {
		s.debug.action("a", "life.changed", "p", time.Millisecond)
	}
	s.debug.action("a", "secret payload", "p", time.Millisecond)
	s.debug.traffic("a", "patch.v2", 42, false)
	s.debug.outbound("a", ServerMessage{Kind: "command_ack", Status: "rejected", Error: &ServerErrorPayload{Code: "COMMAND_FAILED", Message: "secret text"}})
	body, _ := json.Marshal(s.DebugReport("a"))
	if strings.Contains(string(body), "secret") {
		t.Fatal("private payload leaked")
	}
	report := s.DebugReport("a")
	actions := report["health"].(map[string]any)["actions"].(map[string]any)
	if actions["total"] != float64(151) || len(actions["recent"].([]any)) != 120 {
		t.Fatal(actions)
	}
	other := s.DebugReport("b")["health"].(map[string]any)["actions"].(map[string]any)
	if other["total"] != float64(0) {
		t.Fatal("cross-game data leaked")
	}
	s.debug.release("a")
	if s.DebugReport("a")["enabled"] != false {
		t.Fatal("capture survived last observer")
	}
}

func TestDebugHTTPRejectsUnsignedRequest(t *testing.T) {
	s := NewWebSocketServer(nil, runtimesvc.NewServiceWithStore(nil, 8, nil))
	w := httptest.NewRecorder()
	s.DebugHTTP("test-secret").ServeHTTP(w, httptest.NewRequest("GET", "/internal/debug/a", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
