package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

func capacityProbeHealthy(raw []byte, now time.Time, threshold int) bool {
	var sample struct {
		Timestamp json.Number `json:"timestamp"`
		Level     *int        `json:"level"`
	}
	if json.Unmarshal(raw, &sample) != nil || sample.Level == nil {
		return false
	}
	timestamp, err := sample.Timestamp.Float64()
	if err != nil {
		return false
	}
	age := float64(now.Unix()) - timestamp
	return age >= -150 && age <= 150 && *sample.Level >= 0 && *sample.Level < threshold
}

func (s service) healthProbe(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	switch r.URL.Path {
	case "/healthz":
		writeJSON(w, 200, map[string]string{"status": "ok"})
		return true
	case "/readyz":
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if s.db == nil || s.db.Ping(ctx) != nil {
			writeJSON(w, 503, map[string]string{"status": "unavailable"})
		} else {
			writeJSON(w, 200, map[string]string{"status": "ready"})
		}
		return true
	}
	threshold := map[string]int{"/capacity/preventive": 1, "/capacity/warning": 2, "/capacity/critical": 3}[r.URL.Path]
	if threshold == 0 {
		return false
	}
	path := os.Getenv("CZ_CAPACITY_STATUS")
	if path == "" {
		path = "/var/lib/commanderzone-capacity-public/status.json"
	}
	raw, err := os.ReadFile(path)
	w.Header().Set("Cache-Control", "no-store")
	if err == nil && capacityProbeHealthy(raw, time.Now(), threshold) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	} else {
		writeJSON(w, 503, map[string]string{"status": "unavailable"})
	}
	return true
}

func runWebAPIHealthcheck(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("unexpected healthcheck arguments")
	}
	client := &http.Client{Timeout: 3 * time.Second}
	response, err := client.Get("http://127.0.0.1:8092/readyz")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("readiness returned %d", response.StatusCode)
	}
	return nil
}
