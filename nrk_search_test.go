package main

import (
	"context"
	"os"
	"testing"
)

func TestNRKTitle(t *testing.T) {
	hits := nrkIndex([]byte(`<a href="/program/ABCD12345678">Vikings</a><a href="/serie/vikinger-vs-nazister">Vikinger vs. nazister</a><a href="/serie/vikinger-vs-nazister">Duplicate</a>`))
	for _, q := range []string{"Vikings vs. Nazis", "Vikinger vs nazister", "VIKINGS", "Viking"} {
		if got := nrkMatches(hits, nrkWords(q)); len(got) != 1 || got[0].URL != "https://tv.nrk.no/serie/vikinger-vs-nazister" {
			t.Fatal(q, got)
		}
	}
}
func TestLiveNRKTitle(t *testing.T) {
	if os.Getenv("PLAYARR_NRK_CHECK") != "yes" {
		t.Skip()
	}
	ctx := context.Background()
	hits, err := search(ctx, "NRK TV", "Vikings vs. Nazis")
	if err != nil || len(hits) == 0 {
		t.Fatal(err, hits)
	}
	c, e := provider(ctx, hits[0].URL, "TV Shows", false)
	if e != nil || len(c.Videos) == 0 {
		t.Fatal(e)
	}
	t.Log(c.Title, c.Source, len(c.Videos), c.Art)
	for _, v := range c.Videos {
		t.Log(v.Title, v.Season, v.Episode, v.Status)
	}
}
