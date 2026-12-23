package main

import (
	"regexp"
	"strconv"
	"strings"
)

type decklistEntry struct {
	Quantity        int     `json:"quantity"`
	Name            string  `json:"name"`
	Section         string  `json:"section"`
	SetCode         *string `json:"setCode"`
	CollectorNumber *string `json:"collectorNumber"`
	RawLine         string  `json:"rawLine"`
}

var decklistBreak = regexp.MustCompile(`\r\n|[\n\r\v\f\x{0085}\x{2028}\x{2029}]`)
var decklistHeaderCount = regexp.MustCompile(`\s*\(\d+\)$`)
var decklistQuantity = regexp.MustCompile(`(?i)^(?:(\d+)x?|x\s*(\d+))\s+(.+)$`)
var decklistCommander = regexp.MustCompile(`(?i)(?:#\s*!commander\b|\[\s*commander(?:\{[^]]+\}|\([^]]+\)|:[^]]+)?\s*\])`)
var decklistPrint = regexp.MustCompile(`(?i)\(([a-z0-9]{2,8})\)\s+(\S+)`)
var decklistPrintSuffix = regexp.MustCompile(`(?i)\s+\([a-z0-9]{2,8}\)\s+.+$`)
var decklistCollectorNoise = regexp.MustCompile(`[^A-Za-z0-9_.-]+$`)
var decklistNoise = []*regexp.Regexp{regexp.MustCompile(`\s+\^[^^]+\^\s*$`), regexp.MustCompile(`(?i)\s+\*[a-z]\*\s*$`), regexp.MustCompile(`\s*[★☆]\s*$`), regexp.MustCompile(`\s*\[[^]]+\]\s*$`), regexp.MustCompile(`(?i)\s*#\s*!commander\s*$`)}
var decklistSlash = regexp.MustCompile(`\s+/\s+`)
var decklistNumberSuffix = regexp.MustCompile(`\s+#\d+\s*$`)
var decklistMetadata = regexp.MustCompile(`(?i)^name\s+.+$`)
var decklistArchHeader = regexp.MustCompile(`(?i)^(commanders?|command zone|deck|main|mainboard|sideboard|side|maybeboard|maybe|considering|creatures|artifacts|instants|sorceries|enchantments|planeswalkers|lands)\s*\(\d+\)\s*:?\s*$`)
var decklistTagged = regexp.MustCompile(`\s\[[^]]+\](?:\s+\^[^^]+\^)?\s*$`)
var decklistX = regexp.MustCompile(`(?i)^(?:\d+x|x\s*\d+)\s+.+`)
var decklistNumberPrint = regexp.MustCompile(`(?i)^\d+\s+.+\([a-z0-9]{2,8}\)\s+\S+`)

func decklistLine(raw string) string { return strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff")) }
func decklistIgnore(line string, hasEntries bool) bool {
	return line == "" || strings.HasPrefix(line, "//") || !hasEntries && (strings.EqualFold(line, "about") || decklistMetadata.MatchString(line))
}
func decklistFormat(value any, list string, detect bool) (string, error) {
	format := strings.ToLower(strings.TrimSpace(deckString(value)))
	if format == "" {
		if !detect {
			return "plain", nil
		}
		headers, tags, prints, quantities := 0, 0, 0, 0
		for _, raw := range decklistBreak.Split(list, -1) {
			line := decklistLine(raw)
			if decklistIgnore(line, false) {
				continue
			}
			if decklistArchHeader.MatchString(line) {
				headers++
				continue
			}
			if decklistX.MatchString(line) {
				quantities++
				if decklistTagged.MatchString(line) || decklistCommander.MatchString(line) {
					tags++
				}
				if decklistPrint.MatchString(line) {
					prints++
				}
			} else if decklistNumberPrint.MatchString(line) {
				quantities++
				prints++
			}
		}
		if headers > 0 || tags >= 2 {
			return "archidekt", nil
		}
		if prints > 0 || quantities >= 2 {
			return "moxfield", nil
		}
		return "plain", nil
	}
	switch format {
	case "plain", "moxfield", "archidekt":
		return format, nil
	}
	return "", cardFailure(400, "Decklist format is invalid.")
}
func parseDecklist(list string) []decklistEntry {
	entries := []decklistEntry{}
	section := "main"
	for _, raw := range decklistBreak.Split(list, -1) {
		line := decklistLine(raw)
		if decklistIgnore(line, len(entries) > 0) {
			continue
		}
		header := strings.TrimSpace(decklistHeaderCount.ReplaceAllString(strings.ToLower(strings.Trim(line, ":")), ""))
		switch header {
		case "commander", "commanders", "command zone":
			section = "commander"
			continue
		case "sideboard", "side":
			section = "sideboard"
			continue
		case "maybeboard", "maybe", "considering":
			section = "maybeboard"
			continue
		case "deck", "main", "maindeck", "mainboard", "creatures", "artifacts", "instants", "sorceries", "enchantments", "planeswalkers", "lands":
			section = "main"
			continue
		}
		name := line
		quantity := 1
		if m := decklistQuantity.FindStringSubmatch(line); m != nil {
			q := m[1]
			if q == "" {
				q = m[2]
			}
			quantity, _ = strconv.Atoi(q)
			name = m[3]
		}
		entry := decklistEntry{Quantity: quantity, Section: section, RawLine: line}
		if decklistCommander.MatchString(name) {
			entry.Section = "commander"
		}
		if m := decklistPrint.FindStringSubmatch(name); m != nil {
			set := strings.ToLower(m[1])
			entry.SetCode = &set
			collector := decklistCollectorNoise.ReplaceAllString(m[2], "")
			if collector != "" {
				entry.CollectorNumber = &collector
			}
		}
		for {
			previous := name
			for _, pattern := range decklistNoise {
				name = pattern.ReplaceAllString(name, "")
			}
			if name == previous {
				break
			}
		}
		name = decklistPrintSuffix.ReplaceAllString(name, "")
		name = decklistSlash.ReplaceAllString(name, " // ")
		name = decklistNumberSuffix.ReplaceAllString(name, "")
		entry.Name = strings.TrimSpace(name)
		if quantity > 0 && entry.Name != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}
