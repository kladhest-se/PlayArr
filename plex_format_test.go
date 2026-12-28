package main

import (
	"strings"
	"testing"
)

func TestPlexDefault(t *testing.T) {
	old := Profile{Name: "Best available", Container: "mkv"}
	custom := Profile{Name: "Up to 720p", Container: "mkv", Max: 720, Codec: "av1"}
	p := Preferences{Profiles: []Profile{old, custom}}
	p.upgradeVideoDefaults()
	if p.Profiles[1] != custom || p.Profiles[0].Container != "mp4" {
		t.Fatal(p.Profiles)
	}
	args := p.Profiles[0].args()
	if !strings.HasPrefix(args[1], "bv[ext=mp4][vcodec^=avc]+ba[ext=m4a][acodec^=mp4a]") {
		t.Fatal(args)
	}
	p.Profiles[0] = old
	p.upgradeVideoDefaults()
	if p.Profiles[0] != old {
		t.Fatal("overrode user preference")
	}
}
