package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	runtimesvc "commanderzone/game-runtime/internal/runtime"
)

func TestPresenceHTTPServer(t *testing.T) {
	for _, test := range []struct {
		name, method, body string
		status             int
	}{
		{"cold game", http.MethodPost, `{"gameIds":["cold"]}`, 200},
		{"empty", http.MethodPost, `{"gameIds":[]}`, 400},
		{"blank id", http.MethodPost, `{"gameIds":[""]}`, 400},
		{"invalid", http.MethodPost, `{`, 400},
		{"too many", http.MethodPost, `{"gameIds":[` + strings.Repeat(`"g",`, 100) + `"g"]}`, 400},
		{"method", http.MethodGet, ``, 405},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := NewPresenceHTTPServer(runtimesvc.NewService())
			response := httptest.NewRecorder()
			server.ServeHTTP(response, httptest.NewRequest(test.method, "/lifecycle/presence", strings.NewReader(test.body)))
			if response.Code != test.status {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if test.status == 200 && strings.TrimSpace(response.Body.String()) != `{"connections":{"cold":false}}` {
				t.Fatal(response.Body.String())
			}
		})
	}
}
