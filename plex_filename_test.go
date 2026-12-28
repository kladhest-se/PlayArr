package main

import (
	"strings"
	"testing"
)

func TestPlexYouTubeName(t *testing.T) {
	v := Video{ID: "AbCdEf12345", Title: "Pilot"}
	c := Channel{Kind: "Creators", Videos: []Video{{ID: "new"}, v}}
	got := (Preferences{}).filename(c, v, ".mp4")
	if !strings.Contains(got, "S01E01") || !strings.HasSuffix(got, "[AbCdEf12345].mp4") {
		t.Fatal(got)
	}
}
