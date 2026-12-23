package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func cardImagePath(path string) bool {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	return len(parts) == 3 && parts[0] == "cards" && parts[1] != "" && parts[2] == "image"
}
func allowedImageURI(u *url.URL) bool {
	if u == nil || u.User != nil || u.Scheme != "https" || (u.Port() != "" && u.Port() != "443") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "scryfall.io" || strings.HasSuffix(host, ".scryfall.io")
}

var imageClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !allowedImageURI(req.URL) {
		return errors.New("image redirect not allowed")
	}
	return nil
}}

func (s service) cardImage(ctx context.Context, w http.ResponseWriter, r *http.Request) bool {
	id := strings.Split(r.URL.Path, "/")[2]
	var exists string
	err := s.db.QueryRow(ctx, `SELECT scryfall_id FROM card WHERE scryfall_id=$1`, id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, 404, map[string]string{"error": "Card not found."})
		return true
	}
	if err != nil {
		return false
	}
	format, mode := "normal", "uri"
	if r.URL.Query().Has("format") {
		format = r.URL.Query().Get("format")
	}
	if r.URL.Query().Has("mode") {
		mode = r.URL.Query().Get("mode")
	}
	if !member(format, "small|normal|large|png|art_crop|border_crop") {
		writeJSON(w, 400, map[string]string{"error": "Image format is invalid."})
		return true
	}
	if !member(mode, "uri|redirect|binary") {
		writeJSON(w, 400, map[string]string{"error": "Image mode is invalid."})
		return true
	}
	var uri *string
	err = s.db.QueryRow(ctx, `SELECT image_uris::jsonb->>$2 FROM card WHERE scryfall_id=$1`, id, format).Scan(&uri)
	if err != nil {
		return false
	}
	if uri == nil || *uri == "" {
		writeJSON(w, 404, map[string]string{"error": "Image format not found for card."})
		return true
	}
	if mode == "uri" {
		writeJSON(w, 200, map[string]string{"scryfallId": id, "format": format, "uri": *uri})
		return true
	}
	if mode == "redirect" {
		w.Header().Set("X-CZ-Backend", "go")
		http.Redirect(w, r, *uri, http.StatusFound)
		return true
	}
	u, err := url.Parse(*uri)
	if err != nil || !allowedImageURI(u) {
		writeJSON(w, 502, map[string]string{"error": "Image URI host is not allowed."})
		return true
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return false
	}
	req.Header.Set("Accept", "image/*")
	res, err := imageClient.Do(req)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "Image retrieval failed."})
		return true
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		writeJSON(w, 502, map[string]string{"error": "Image retrieval failed."})
		return true
	}
	contentType := res.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	if !strings.HasPrefix(strings.ToLower(contentType), "image/") && contentType != "application/octet-stream" {
		writeJSON(w, 502, map[string]string{"error": "Image retrieval failed."})
		return true
	}
	const maxImageBytes = 20 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err != nil || len(data) > maxImageBytes {
		writeJSON(w, 502, map[string]string{"error": "Image retrieval failed."})
		return true
	}
	w.Header().Set("X-CZ-Backend", "go")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.WriteHeader(200)
	w.Write(data)
	return true
}
