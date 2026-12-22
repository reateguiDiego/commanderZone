package main

import (
	"net/url"
	"os"
	"strings"
)

// Accept existing PostgreSQL connection strings from the former backend.
func databaseURL() string {
	raw := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return raw
	}
	query := parsed.Query()
	for key := range query {
		switch strings.ToLower(key) {
		case "serverversion", "charset":
			query.Del(key)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}
