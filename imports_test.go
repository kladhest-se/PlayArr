package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportPreview(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	a.storage.TV = base
	name := "Tunna blå linjen (2021) {tvdb-123}"
	season := filepath.Join(base, name, "Season 01")
	if err := os.MkdirAll(season, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(season, "old.S01E01.mkv")
	if err := os.WriteFile(file, []byte("existing"), 0444); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(file)
	if err := os.Symlink(season, filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	if f := a.availableRoots()[0].Folders; len(f) != 1 || f[0] != name {
		t.Fatal(f)
	}
	c := Channel{ID: "test", Source: svt + "/show", Kind: "TV Shows", Title: "Show", Base: base, Imported: true, Videos: []Video{{ID: "vid", Title: "Avsnitt 1", Season: 1, Episode: 1}}}
	for _, bad := range []string{"link", "../other", "missing"} {
		c.Folder = bad
		if a.change("add", c, "", true) == nil {
			t.Fatal(bad)
		}
	}
	if _, err := os.Stat(filepath.Join(base, "missing")); !os.IsNotExist(err) {
		t.Fatal("created missing folder")
	}
	c.Folder = name
	if err := a.change("add", c, "", true); err != nil {
		t.Fatal(err)
	}
	if a.channels[0].Monitor || a.channels[0].Videos[0].Status != "Downloaded" || len(a.availableRoots()[0].Folders) != 0 {
		t.Fatal(a.channels)
	}
	if err := a.change("refresh", c, "", false); err != nil {
		t.Fatal(err)
	}
	files, err := a.renamePreview(c.ID)
	if err != nil || len(files) != 1 || !strings.Contains(files[0].Proposed, "Show - s01e01 (svtplay).mkv") {
		t.Fatal(files, err)
	}
	after, err := os.Stat(file)
	entries, _ := os.ReadDir(season)
	if err != nil || !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) || len(entries) != 1 {
		t.Fatal("changed files")
	}
}

func TestEmptySeriesAndNaming(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	a.storage.TV = base
	d := &ShowDetails{Premiered: "2023-11-05"}
	d.Externals.TheTVDB = 441481
	c := Channel{ID: "history", Source: svt + "/historien-om-sverige", Title: "Historien om Sverige", Kind: "TV Shows"}
	c.Details = d
	c.Folder = seriesFolder(c.Title, d)
	if c.Folder != "Historien om Sverige (2023) {tvdb-441481}" {
		t.Fatal(c.Folder)
	}
	if err := a.change("add", c, "", true); err != nil {
		t.Fatal(err)
	}
	v := Video{ID: "vid", Title: "1. Stenåldern ca. 14 500-3700 år sedan", Season: 1, Episode: 1, Status: "Available"}
	c.Videos = []Video{v}
	if err := a.change("refresh", c, "", false); err != nil {
		t.Fatal(err)
	}
	if a.channels[0].Videos[0].Status != "Queued" {
		t.Fatal("future episode not queued")
	}
	name := defaults().filename(c, v, ".mkv")
	if name != "Historien om Sverige (2023) - s01e01 (svtplay) (tvdb-441481).mkv" {
		t.Fatal(name)
	}
	if err := os.WriteFile(filepath.Join(base, c.Folder, name), []byte("episode"), 0600); err != nil {
		t.Fatal(err)
	}
	c.Base = base
	if err := a.scan(&c, false); err != nil || c.Videos[0].LocalPath != name {
		t.Fatal(err, c.Videos)
	}
	if err := os.Remove(filepath.Join(base, c.Folder, name)); err != nil {
		t.Fatal(err)
	}
	if err := a.scan(&c, false); err != nil || !c.Videos[0].Missing || c.Videos[0].LocalPath != "" {
		t.Fatal(err, c.Videos)
	}
}

func TestDottedSubtitle(t *testing.T) {
	tmp, dest := t.TempDir(), t.TempDir()
	root, err := os.OpenRoot(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, lang := range []string{"sv", "en"} {
		if err := os.WriteFile(filepath.Join(tmp, "clip."+lang+".srt"), []byte(lang), 0600); err != nil {
			t.Fatal(err)
		}
		files, err := os.ReadDir(tmp)
		if err != nil {
			t.Fatal(err)
		}
		name := "show.s01e01.title-svtplay"
		if err := externalSubs(root, ".", name+".mkv", tmp, "clip.mkv", files); err != nil {
			t.Fatal(err)
		}
		suffix := "." + lang + ".srt"
		if data, err := os.ReadFile(filepath.Join(dest, name+suffix)); err != nil || string(data) != lang {
			t.Fatal(err, string(data))
		}
	}
}

func TestSeriesFolderRename(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	a.storage.TV = base
	c := Channel{ID: "test", Kind: "TV Shows", Folder: "Old", Title: "Kurt Olssons julkalender", Base: base, Details: &ShowDetails{Premiered: "1990-12-01"}}
	c.Details.Externals.TheTVDB = 128831
	a.channels = []Channel{c}
	if e := os.Mkdir(filepath.Join(base, "Old"), 0755); e != nil {
		t.Fatal(e)
	}
	want := "Kurt Olssons julkalender (1990) {tvdb-128831}"
	if a.sys.Pref.folderProposal(c) != want {
		t.Fatal(a.sys.Pref.folderProposal(c))
	}
	if a.applyNames(c.ID, nil, "wrong", c.Folder, base) == nil {
		t.Fatal("accepted changed folder")
	}
	if e := a.applyNames(c.ID, nil, want, c.Folder, base); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(base, want)); e != nil || a.channels[0].Folder != want {
		t.Fatal(e)
	}
}

func TestSelectedImportRoot(t *testing.T) {
	dir := t.TempDir()
	a := open(t.TempDir(), dir)
	defer a.db.Close()
	a.storage.SVTMovies = dir
	if rows := a.scanRoots("Movies", dir); len(rows) != 1 || rows[0].Kind != "Movies" {
		t.Fatal(rows)
	}
	if len(a.scanRoots("Movies", dir+"-stale")) != 0 {
		t.Fatal("wrong root")
	}
}
