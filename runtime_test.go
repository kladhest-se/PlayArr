package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSeriesRuntimeAndRenamePreview(t *testing.T) {
	var hits []struct{ Show ShowDetails }
	raw := `[{"show":{"name":"Svensson, Svensson","id":32874,"runtime":30,"premiered":"1994-10-07","externals":{"thetvdb":80454}}},{"show":{"runtime":null}},{"show":{"runtime":"91 min"}}]`
	if err := json.Unmarshal([]byte(raw), &hits); err != nil {
		t.Fatal(err)
	}
	d := hits[0].Show
	if d.Runtime != "30 min" || hits[1].Show.Runtime != "" || hits[2].Show.Runtime != "91 min" || d.Externals.TheTVDB != 80454 {
		t.Fatal(hits)
	}
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.root.Close()
	defer a.db.Close()
	folder := "Svensson- Svensson"
	old := "Svensson, Svensson - s01e01 (WEB-DL-1080p-svtplay).mkv"
	if err := os.Mkdir(filepath.Join(base, folder), 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, folder, old)
	if err := os.WriteFile(file, []byte("episode"), 0600); err != nil {
		t.Fatal(err)
	}
	c := Channel{ID: "test", Title: d.Name, Kind: "TV Shows", Base: base, Folder: folder, Source: svt + "/svensson-svensson", Videos: []Video{{ID: "one", Season: 1, Episode: 1, Status: "Downloaded", Height: 1080}}}
	a.channels = []Channel{c}
	c.Details = &d
	c.Guide = d.ID
	if err := a.change("metadata", c, "", false); err != nil {
		t.Fatal(err)
	}
	files, err := a.renamePreview(c.ID)
	if err != nil || len(files) != 1 || files[0].Proposed != "Svensson, Svensson (1994) - s01e01 (1080p-svtplay) (tvdb-80454).mkv" {
		t.Fatal(files, err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
