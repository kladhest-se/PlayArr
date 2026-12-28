package main

import (
	"strings"
	"testing"
)

func TestDownloaderRelease(t *testing.T) {
	if !newer("4.100", "4.99") || newer("4.100", "4.100") || newer("4.2", "4.30") || newer("bad", "4.2") {
		t.Fatal("version comparison")
	}
	if strings.Contains(diagnostic("ERROR https://example.org/secret\nToken: secret"), "secret") {
		t.Fatal("leaked credential")
	}
}
func TestProductionPeriod(t *testing.T) {
	c := Channel{Videos: []Video{{ID: "jkAA9v4"}}}
	svtDetails([]byte(`URQL_DATA = {"item":{"data":"{\"detailsPageByPath\":{\"modules\":[{\"id\":\"productionPeriod-e3BzbLN-hosten-2026-18\",\"defaultSelection\":{\"name\":\"Hösten 2026\",\"itemsAdult\":[{\"item\":{\"urls\":{\"svtplay\":\"/video/jkAA9v4/show/test\"}}}]}}]}}"}}`), &c)
	if c.Videos[0].Season != 18 || c.Videos[0].SeasonName != "Hösten 2026" {
		t.Fatal(c.Videos)
	}
}
func TestPeriodGuide(t *testing.T) {
	c := Channel{Videos: []Video{{Season: 18, AirDate: periodDate("Fre 13 nov 22:00", "Hösten 2026")}}}
	matchEpisodes(&c, []guideEpisode{{Season: 18, Number: 12, Airdate: "2026-11-13"}}, 1)
	if c.Videos[0].Episode != 12 {
		t.Fatal(c.Videos)
	}
}
