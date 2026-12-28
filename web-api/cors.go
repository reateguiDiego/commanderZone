package main

import (
	"net/http"
	"os"
	"regexp"
	"strings"
)

func corsHandler(next http.Handler, pattern string) http.Handler {
	allowed, err := regexp.Compile(pattern)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Add("Vary", "Origin")
			valid := err == nil && pattern != "" && allowed.MatchString(origin)
			if valid {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				w.Header().Set("Access-Control-Expose-Headers", "Link, Retry-After")
			}
			if r.Method == "OPTIONS" && r.Header.Get("Access-Control-Request-Method") != "" {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				method := r.Header.Get("Access-Control-Request-Method")
				if !valid || !profileMember(method, "GET|OPTIONS|POST|PUT|PATCH|DELETE") {
					w.WriteHeader(403)
					return
				}
				for _, header := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
					if header = strings.ToLower(strings.TrimSpace(header)); header != "" && !profileMember(header, "content-type|authorization|x-auth-refresh-retry|x-deck-version|x-deck-revision") {
						w.WriteHeader(403)
						return
					}
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS, POST, PUT, PATCH, DELETE")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Auth-Refresh-Retry, X-Deck-Version, X-Deck-Revision")
				w.Header().Set("Access-Control-Max-Age", "3600")
				w.WriteHeader(204)
				return
			}
			// Cookie-authenticated and account-creation mutations must not accept
			// cross-origin browser submissions from an untrusted site.
			if !valid && r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && (strings.HasPrefix(r.URL.Path, "/auth/") || r.URL.Path == "/me" || strings.HasPrefix(r.URL.Path, "/me/") || r.URL.Path == "/themes") {
				writeJSON(w, 403, map[string]string{"error": "Origin is not allowed."})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}
func configuredCORS(next http.Handler) http.Handler {
	return corsHandler(next, os.Getenv("CORS_ALLOW_ORIGIN"))
}
