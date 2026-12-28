package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestImportedDownloadPlacement(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "svtplay-dl"), []byte("#!/bin/sh\n[ \"$1 $2 $3 $4 $5\" = '--output-format mp4 -o episode [vid] https://www.svtplay.se/video/vid' ] || exit 1\nprintf test > 'episode [vid].mp4' \n"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for i, seasons := range []bool{false, true, false, true} {
		base := t.TempDir()
		a := open(t.TempDir(), base)
		defer a.db.Close()
		a.storage.TV = base
		a.storage.Temp = t.TempDir()
		a.storage.Ready = true
		a.sys.Pref.Reserve = 0
		a.sys.Pref.Seasons = seasons
		name := "Solsidan (2010) {tvdb-138531}"
		dir := filepath.Join(base, name)
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		c := Channel{ID: "test", Source: svt + "/show", Kind: "TV Shows", Title: "Show", Base: base, Folder: name, Imported: true, Videos: []Video{{ID: "vid", URL: svt + "/video/vid", Title: "Test", Season: 1, Episode: 2, Status: "Available"}}}
		if i >= 2 {
			a.sys.Pref.Seasons = !seasons
			c.SeasonFolders = &seasons
		}
		if err := a.change("add", c, "", false); err != nil {
			t.Fatal(err)
		}
		a.storage.TV = t.TempDir()
		if err := a.change("queue", Channel{ID: c.ID}, "vid", false); err != nil {
			t.Fatal(err)
		}
		if !a.job() {
			t.Fatal("No queued episode")
		}
		if seasons {
			dir = filepath.Join(dir, "Season 01")
		}
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 1 {
			t.Fatalf("Expected episode in %s, got %v, %v, %v", dir, files, err, a.channels[0].Videos)
		}
		data, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
		if err != nil || string(data) != "test" {
			t.Fatal(err, string(data))
		}
	}
}
