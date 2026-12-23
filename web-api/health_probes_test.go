package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHealthProbesSupportHEAD(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	t.Setenv("CZ_CAPACITY_STATUS", path)
	s := service{}
	for _, level := range []int{0, 1, 2, 3} {
		if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"timestamp":%d,"level":%d}`, time.Now().Unix(), level)), 0600); err != nil {
			t.Fatal(err)
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for route, threshold := range map[string]int{"/healthz": 4, "/capacity/preventive": 1, "/capacity/warning": 2, "/capacity/critical": 3} {
				w := httptest.NewRecorder()
				want := http.StatusOK
				if level >= threshold {
					want = http.StatusServiceUnavailable
				}
				if !s.healthProbe(w, httptest.NewRequest(method, route, nil)) || w.Code != want {
					t.Fatalf("%s %s level %d: status %d, want %d", method, route, level, w.Code, want)
				}
			}
		}
	}
}
