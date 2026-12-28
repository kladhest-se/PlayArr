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
	if args[1] != "bv*+ba/b" {
		t.Fatal(args)
	}
	p.Profiles[0] = old
	p.upgradeVideoDefaults()
	if p.Profiles[0] != old {
		t.Fatal("overrode user preference")
	}
}

func TestResolutionDefaults(t *testing.T) {
	p := defaults()
	p.ResolutionDefaults = false
	for i, x := range p.Profiles {
		if x.Container != "audio" {
			p.Profiles[i].Codec = "h264"
		}
	}
	custom := Profile{Name: "Apple", Container: "mp4", Codec: "h264"}
	p.Profiles = append(p.Profiles, custom)
	p.upgradeVideoDefaults()
	for _, x := range defaults().Profiles {
		got := p.downloadProfile(x.Name)
		if got != x || got.Codec != "" {
			t.Fatal(got)
		}
		if x.Container == "audio" {
			continue
		}
		args := strings.Join(got.args(), " ")
		if !strings.Contains(args, "--format-sort-force -S res") || strings.Contains(args, "vcodec^=avc") {
			t.Fatal(args)
		}
		if x.Max == 2160 && !strings.Contains(args, "height<=2160") {
			t.Fatal(args)
		}
	}
	if !strings.Contains(p.profile("Apple").args()[1], "vcodec^=avc") {
		t.Fatal("custom AVC preference lost")
	}
	p.Profiles[0].Codec = "h264"
	p.upgradeVideoDefaults()
	if p.Profiles[0].Codec != "h264" {
		t.Fatal("explicit preference lost")
	}
}
