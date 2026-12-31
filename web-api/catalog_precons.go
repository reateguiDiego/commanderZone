package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const mtgjsonDeckArchive = "https://mtgjson.com/api/v5/AllDeckFiles.tar.gz"

type preconCard struct {
	Name       string `json:"name"`
	ScryfallID string `json:"scryfallId"`
	OracleID   string `json:"oracleId"`
	Section    string `json:"section"`
	Quantity   int    `json:"quantity"`
}

type precon struct {
	ID, Name, Code, Release, Source string
	Cards                           []preconCard
}

type mtgjsonCard struct {
	Name        string
	Count       int
	Identifiers struct{ ScryfallID, ScryfallOracleID string }
}

type mtgjsonDeck struct {
	Type, Name, Code, ReleaseDate, Source string
	Commander, MainBoard, SideBoard       []mtgjsonCard
}

var preconID = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

// MTGJSON sometimes places the edition before a subtitle, e.g. (FINAL FANTASY X).
const collectorEditionPattern = `(?i)(^|[[:space:]])collector['’]?s[[:space:]]+edition($|[[:space:]])`

var collectorEdition = regexp.MustCompile(collectorEditionPattern)

func (d mtgjsonDeck) precon(id string) (precon, error) {
	p := precon{ID: id, Name: strings.TrimSpace(d.Name), Code: d.Code, Release: d.ReleaseDate, Source: d.Source}
	if !preconID.MatchString(id) || p.Name == "" || p.Code == "" || len(d.Commander) == 0 || len(d.Commander) > 2 {
		return p, fmt.Errorf("invalid Commander deck metadata: %s", id)
	}
	if _, err := time.Parse(time.DateOnly, d.ReleaseDate); err != nil {
		return p, err
	}
	if u, err := url.Parse(d.Source); err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return p, fmt.Errorf("invalid precon source: %s", id)
	}
	total := 0
	for _, group := range []struct {
		section string
		cards   []mtgjsonCard
	}{{"commander", d.Commander}, {"main", d.MainBoard}, {"sideboard", d.SideBoard}} {
		for _, c := range group.cards {
			if c.Name == "" || c.Count < 1 || c.Count > 100 || c.Identifiers.ScryfallID == "" || (group.section == "commander" && c.Count != 1) {
				return p, fmt.Errorf("invalid card in %s", id)
			}
			p.Cards = append(p.Cards, preconCard{c.Name, c.Identifiers.ScryfallID, c.Identifiers.ScryfallOracleID, group.section, c.Count})
			if group.section != "sideboard" {
				total += c.Count
			}
		}
	}
	if total != 100 {
		return p, fmt.Errorf("%s has %d playable cards", id, total)
	}
	return p, nil
}

func readPrecons(input io.Reader) ([]precon, error) {
	gz, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	archive := tar.NewReader(gz)
	decks := []precon{}
	seen := map[string]bool{}
	for {
		header, err := archive.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag != tar.TypeReg || path.Ext(header.Name) != ".json" {
			continue
		}
		if header.Size > 16<<20 {
			return nil, fmt.Errorf("oversized MTGJSON entry: %s", header.Name)
		}
		var file struct{ Data mtgjsonDeck }
		if err = json.NewDecoder(archive).Decode(&file); err != nil {
			return nil, err
		}
		if file.Data.Type != "Commander Deck" || collectorEdition.MatchString(file.Data.Name) {
			continue
		}
		id := strings.TrimSuffix(path.Base(header.Name), ".json")
		if seen[id] {
			return nil, fmt.Errorf("duplicate precon: %s", id)
		}
		seen[id] = true
		deck, err := file.Data.precon(id)
		if err != nil {
			return nil, err
		}
		decks = append(decks, deck)
	}
	// Read through the gzip trailer before committing any changes.
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return nil, err
	}
	if len(decks) == 0 {
		return nil, errors.New("empty Commander catalog")
	}
	return decks, nil
}

func syncPrecons(ctx context.Context, conn *pgxpool.Conn, file string) error {
	var input io.ReadCloser
	if file != "" {
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		input = f
	} else {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, mtgjsonDeckArchive, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "CommanderZone/1.0")
		client := &http.Client{Timeout: 5 * time.Minute}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("MTGJSON HTTP %d", resp.StatusCode)
		}
		input = resp.Body
	}
	defer input.Close()
	decks, err := readPrecons(input)
	if err != nil {
		return err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	raw, err := json.Marshal(decks)
	if err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `INSERT INTO commander_precon(id,name,set_code,released_on,source_url,cards)
		SELECT "ID","Name","Code","Release"::date,"Source","Cards"
		FROM jsonb_to_recordset($1::jsonb) d("ID" text,"Name" text,"Code" text,"Release" text,"Source" text,"Cards" jsonb)
		ON CONFLICT (id) DO UPDATE SET name=excluded.name,set_code=excluded.set_code,
			released_on=excluded.released_on,source_url=excluded.source_url,cards=excluded.cards,updated_at=now()
		WHERE (commander_precon.name,commander_precon.set_code,commander_precon.released_on,commander_precon.source_url,commander_precon.cards)
			IS DISTINCT FROM (excluded.name,excluded.set_code,excluded.released_on,excluded.source_url,excluded.cards)`, raw)
	if err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Commander precons: %d lists, %d changed\n", len(decks), result.RowsAffected())
	return nil
}
