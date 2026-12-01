package gateway

import (
	"encoding/json"
	"net/http"
	"strings"

	runtimesvc "commanderzone/game-runtime/internal/runtime"
)

// Internal, read-only presence probe used by the lifecycle worker.
func NewPresenceHTTPServer(service *runtimesvc.Service) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		defer r.Body.Close()
		var request struct {
			GameIDs []string `json:"gameIds"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil || len(request.GameIDs) == 0 || len(request.GameIDs) > 100 {
			http.Error(w, "gameIds must contain 1 to 100 ids", http.StatusBadRequest)
			return
		}
		for _, id := range request.GameIDs {
			if strings.TrimSpace(id) == "" || len(id) > 120 {
				http.Error(w, "invalid game id", http.StatusBadRequest)
				return
			}
		}
		presence, err := service.ConnectionPresence(request.GameIDs)
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": presence})
	})
}
