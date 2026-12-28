package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCalendarUpgrade(t *testing.T) {
	base, config := t.TempDir(), t.TempDir()
	a := open(config, base)
	title := "Kurt Olssons julkalender"
	c := Channel{ID: "calendar", Title: title, Base: base, Kind: "TV Shows", Folder: title, Source: svt + "/kurt-olssons-julkalender", Videos: []Video{{ID: "86gWm2Y", Season: 1, Episode: 24, Height: 1080, Status: "Downloaded"}}}
	if err := os.Mkdir(filepath.Join(base, title), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, title, "kurt.olssons.julkalender.s01e24.avsnitt.24-svtplay.mkv")
	if err := os.WriteFile(file, []byte("episode"), 0600); err != nil {
		t.Fatal(err)
	}
	a.channels = []Channel{c}
	a.save()
	a.root.Close()
	a.db.Close()
	a = open(config, base)
	defer a.root.Close()
	defer a.db.Close()
	a.sys.Pref.Template = "{dotted}"
	rows, err := a.renamePreview(c.ID)
	if err != nil || len(rows) != 1 || rows[0].Proposed != "Kurt Olssons julkalender (1990) - s1990e24 (1080p-svtplay) (tvdb-128831).mkv" {
		t.Fatal(rows, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
func TestNamingOverrides(t *testing.T) {
	for _, kind := range []string{"Movies", "TV Shows"} {
		c := Channel{Kind: kind}
		imdb, tvdb, tmdb := "tt1234567", "123", "456"
		if err := editIDs(&c, &imdb, &tvdb, &tmdb, "2024"); err != nil {
			t.Fatal(err)
		}
		c.Details = refreshedDetails(c.Details, &ShowDetails{})
		p := defaults()
		p.Template = "{code} {tmdb} {imdb} {tvdb}"
		p.MovieTemplate = "{tmdb}.{imdb}.{tvdb}"
		want := "S01E02 456 tt1234567 123.mkv"
		if kind == "Movies" {
			want = "456.tt1234567.123.mkv"
		}
		if got := p.filename(c, Video{Season: 1, Episode: 2}, ".mkv"); got != want {
			t.Fatal(got)
		}
		bad := "-3"
		if editIDs(&c, nil, &bad, nil, "") == nil {
			t.Fatal("invalid ID accepted")
		}
	}
}

func TestSubtitleDownloadSwitch(t *testing.T) {
	bin := t.TempDir()
	script := `#!/bin/sh
printf video > "episode [vid].mp4"
case "$*" in
 *"-S --all-subtitles"*) printf text > "episode [vid].sv.srt";;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "svtplay-dl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, enabled := range []bool{false, true} {
		base := t.TempDir()
		a := open(t.TempDir(), base)
		defer a.db.Close()
		defer a.root.Close()
		a.sys.Pref.Reserve = 0
		a.sys.Pref.DownloadSubtitles = &enabled
		c := Channel{Kind: "TV Shows", Title: "Test Show", Source: svt + "/show", Folder: "Test", Base: base}
		if err := os.Mkdir(filepath.Join(base, c.Folder), 0755); err != nil {
			t.Fatal(err)
		}
		v := Video{ID: "vid", URL: svt + "/video/vid", Season: 1, Episode: 2}
		if err := a.download(t.TempDir(), c, &v, func(float64) {}); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(base, c.Folder, strings.TrimSuffix(v.LocalPath, ".mp4")+".sv.srt")
		data, err := os.ReadFile(file)
		if enabled && string(data) != "text" || !enabled && !os.IsNotExist(err) {
			t.Fatal(file, err)
		}
	}
}
