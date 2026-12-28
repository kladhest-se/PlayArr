package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestMigrationAndRestart(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	db, e := sql.Open("sqlite", filepath.Join(dir, "library.db"))
	if e != nil {
		t.Fatal(e)
	}
	legacy := []Channel{{ID: "a", Title: "Test", Videos: []Video{{Season: 1, Episode: 2, ID: "v", Status: "Downloaded"}}}}
	b, _ := json.Marshal(legacy)
	if _, e = db.Exec("CREATE TABLE library(id INTEGER PRIMARY KEY,data BLOB);INSERT INTO library VALUES (1,?)", b); e != nil {
		t.Fatal(e)
	}
	db.Close()
	a := open(dir, base)
	if len(a.channels) != 1 || len(a.channels[0].Videos) != 1 {
		t.Fatal(a.channels)
	}
	a.channels[0].Files = []localFile{{Current: "local.mkv", id: "v", Height: 720}}
	a.channels[0].Mode = "All"
	a.save()
	a.db.Close()
	a = open(dir, base)
	if a.channels[0].Mode != "All" || a.channels[0].Files[0].Height != 720 || a.channels[0].Videos[0].Episode != 2 {
		t.Fatal(a.channels)
	}
	a.channels = nil
	a.save()
	a.db.Close()
	a = open(dir, base)
	defer a.db.Close()
	if len(a.channels) > 0 {
		t.Fatal("resurrected deleted data")
	}
}
func TestQueueModes(t *testing.T) {
	for mode, want := range map[string]string{"Future": "b", "All": "ab", "Missing": "a", "Latest season": "b"} {
		c := Channel{Monitor: true, Mode: mode, Videos: []Video{
			{Season: 1, Episode: 1, ID: "a", Status: "Available"}, {Season: 2, Episode: 1, ID: "b", Status: "Available"},
			{Season: 2, Episode: 2, ID: "c", Status: "Available", Skipped: true}, {Season: 2, Episode: 3, ID: "d", Status: "Downloaded"},
			{Season: 2, Episode: 3, ID: "e", Status: "Available"}, {Season: 2, Episode: 4, ID: "f", Status: "DRM"}}}
		c.queueMissing(map[string]bool{"b": true})
		got := ""
		for _, v := range c.Videos {
			if v.Status == "Queued" {
				got += v.ID
			}
		}
		if got != want {
			t.Errorf("%s %q != %q", mode, got, want)
		}
	}
}
func TestExpiryAndFolders(t *testing.T) {
	p := defaults()
	p.ExpiryDays = 3
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if !p.urgent(Video{Expires: "2026-01-04"}, now) || p.urgent(Video{Expires: "2026-01-05"}, now) || p.urgent(Video{}, now) {
		t.Fatal("expiry")
	}
	if folderTitle("100 Höjdare (2004) {tvdb-80026}") != "100 Höjdare" {
		t.Fatal("folder parse")
	}
}
func TestUpgradeBackup(t *testing.T) {
	d := t.TempDir()
	root, e := os.OpenRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	os.WriteFile(filepath.Join(d, "a.mkv"), []byte("original"), 0600)
	os.WriteFile(filepath.Join(d, ".part"), []byte("replacement"), 0600)
	fi, _ := root.Stat("a.mkv")
	v := Video{LocalPath: "a.mkv", LocalRevision: revision(fi), Height: 1080}
	p := Profile{AutoUpgrade: true, Improvement: 400}
	if replaceUpgrade(root, ".", ".part", ".mkv", v, 720, p) == nil {
		t.Fatal("minimum")
	}
	p.Improvement = 300
	if err := replaceUpgrade(root, ".", ".part", ".mkv", v, 720, p); err != nil {
		t.Fatal(err)
	}
	backups, _ := filepath.Glob(filepath.Join(d, ".playarr-backup-*"))
	if len(backups) != 1 {
		t.Fatal(backups)
	}
	b, _ := os.ReadFile(backups[0])
	if string(b) != "original" {
		t.Fatal("backup lost")
	}
	if replaceUpgrade(root, ".", ".part", ".mkv", v, 720, p) == nil {
		t.Fatal("changed original")
	}
}
func TestProbeLocal(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip()
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip()
	}
	path := filepath.Join(t.TempDir(), "example.mkv")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240", "-frames:v", "1", "-c:v", "mpeg4", path).Run(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if h, _ := probeFile("/dev/fd/3", f); h != 240 {
		t.Fatalf("height %d", h)
	}
}
func TestAlternateGuide(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	os.Mkdir(filepath.Join(base, "Show"), 0700)
	a.sys.Pref.CrossService = true
	c := Channel{ID: "first", Base: base, Folder: "Show", Guide: 10, Source: svt + "/show", Monitor: true, Mode: "All", Kind: "TV Shows", Videos: []Video{{Season: 1, Episode: 1, ID: "v1", Status: "Downloaded"}}}
	os.WriteFile(filepath.Join(base, "Show", "show.S01E01.mkv"), []byte("existing"), 0600)
	a.channels = []Channel{c}
	other := Channel{ID: "second", Source: tv4 + "/show", Kind: "TV Shows", Guide: 11, Videos: []Video{{ID: "a", Season: 1, Episode: 1, Status: "Available"}, {ID: "b", Season: 1, Episode: 2, Status: "Available"}, {ID: "c", Season: 1, Episode: 3, Status: "DRM"}}}
	a.addAlternate("first", other)
	if len(a.channels[0].Videos) != 1 {
		t.Fatal("mismatched guide")
	}
	other.Guide = 10
	if err := a.addAlternate("first", other); err != nil {
		t.Fatal(err)
	}
	v := a.channels[0].Videos
	if len(v) != 2 || v[0].Status != "Downloaded" || v[1].Status != "Queued" || v[1].ID != "b" {
		t.Fatal(v)
	}
}
func TestRetryDiscovery(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	a.storage.TV = base
	a.storage.SVTMovies = t.TempDir()
	for _, s := range []string{"SVT Play", "TV4 Play"} {
		old, ok := catalogue.Load(s)
		defer func() {
			if ok {
				catalogue.Store(s, old)
			} else {
				catalogue.Delete(s)
			}
		}()
		catalogue.Store(s, snapshot{at: time.Now()})
	}
	folder := "Test Show (2020) {tvdb-7}"
	os.Mkdir(filepath.Join(base, folder), 0700)
	if n, err := a.discover(); n != 0 || err != 0 {
		t.Fatal(n, err)
	}
	catalogue.Store("TV4 Play", snapshot{at: time.Now(), items: []Hit{{Title: "test show", URL: tv4 + "/test-show"}}, titles: []string{"test show"}})
	if n, err := a.discover(); n != 1 || err != 0 {
		t.Fatal(n, err)
	}
	var url string
	if err := a.db.QueryRow("SELECT url FROM availability WHERE folder=? AND service='TV4 Play'", folder).Scan(&url); err != nil || url != tv4+"/test-show" {
		t.Fatal(url, err)
	}
	if len(a.channels) > 0 {
		t.Fatal("unreviewed import")
	}
}
