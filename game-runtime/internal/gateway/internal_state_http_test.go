package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"commanderzone/game-runtime/internal/persistence"
	runtimesvc "commanderzone/game-runtime/internal/runtime"
)

func TestInternalStateRequiresSignatureAndDoesNotStartActor(t *testing.T) {
	ctx := context.Background()
	id := "game-state-test"
	store := persistence.NewInMemoryEventStore()
	state := runtimesvc.EmptyInitialState(id)
	snapshot, err := persistence.NewCompactSnapshot(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SaveSnapshot(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	runtime := runtimesvc.NewServiceWithStore(store, 8, nil)
	defer runtime.Shutdown(ctx)
	handler := NewInternalStateHTTPServer(runtime, "test-secret")
	req := httptest.NewRequest("GET", "/internal/state/"+id, nil)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write([]byte("GET\n" + req.URL.EscapedPath()))
	req.Header.Set("X-CommanderZone-Signature", hex.EncodeToString(mac.Sum(nil)))
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var response struct {
		GameID  string
		Version int64
	}
	if err = json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.GameID != id || response.Version != state.Version {
		t.Fatal(response, err)
	}
	if _, ok := runtime.Actor(id); ok {
		t.Fatal("read created actor")
	}
}
