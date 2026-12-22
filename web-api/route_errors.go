package main

import "net/http"

// Authentication failures are authoritative in Go and must never be retried
// against a different backend.
func rejectAuthentication(w http.ResponseWriter, c claims, authenticated bool) {
	if authenticated && c.Impersonated {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Impersonated sessions cannot perform this operation."})
		return
	}
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "Authentication required."})
}

func (s service) nativeRouteFailure(w http.ResponseWriter, r *http.Request) {
	if s.fallback != nil {
		s.fallback.ServeHTTP(w, r)
		return
	}
	writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Service temporarily unavailable."})
}
