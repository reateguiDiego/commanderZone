package main

import (
	"net"
	"os"
	"strings"

	"github.com/oschwald/maxminddb-golang"
)

func locateVisit(ip, source string) (code, name, continent any, resolvedSource string) {
	if source != "unconfigured" {
		return nil, nil, nil, source
	}
	path := strings.TrimSpace(os.Getenv("USER_VISIT_GEOIP_COUNTRY_DATABASE"))
	if path == "" {
		return nil, nil, nil, source
	}
	db, err := maxminddb.Open(path)
	if err != nil {
		return nil, nil, nil, source
	}
	defer db.Close()
	var record struct {
		Country struct {
			ISOCode string            `maxminddb:"iso_code"`
			Names   map[string]string `maxminddb:"names"`
		} `maxminddb:"country"`
		Continent struct {
			Code string `maxminddb:"code"`
		} `maxminddb:"continent"`
	}
	if err := db.Lookup(net.ParseIP(ip), &record); err != nil {
		return nil, nil, nil, "geoip-error"
	}
	if record.Country.ISOCode == "" {
		return nil, nil, nil, "unresolved"
	}
	return record.Country.ISOCode, record.Country.Names["en"], record.Continent.Code, "geoip2-country"
}
