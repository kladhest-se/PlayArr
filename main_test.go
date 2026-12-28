package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSources(t *testing.T) {
	for _, s := range []string{"https://youtube.com.evil.org/@user", "https://youtube.com/watch?v=123", "file:///tmp", "@../../test", "--exec"} {
		if _, err := source(s); err == nil {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"@NASA", "https://www.youtube.com/@NASA/videos", "https://youtube.com/channel/UCLA_DiR1FfKNvjuUpBHmylQ"} {
		if _, err := source(s); err != nil {
			t.Fatal(s)
		}
	}
}
func TestLibrary(t *testing.T) {
	config, media := t.TempDir(), t.TempDir()
	a := open(config, media)
	if a.storage.Ready {
		t.Fatal("setup skipped")
	}
	if err := a.configure(a.storage); err != nil {
		t.Fatal(err)
	}
	a.password = "not-for-production"
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/api/library", nil))
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	req := httptest.NewRequest("POST", "/api/delete", nil)
	req.SetBasicAuth("admin", a.password)
	w = httptest.NewRecorder()
	a.ServeHTTP(w, req)
	if w.Code != 400 {
		t.Fatal("missing header accepted")
	}
	c := Channel{ID: "UCLA_DiR1FfKNvjuUpBHmylQ", Title: "Test", Folder: "../escape", Videos: []Video{{ID: "abcdefghijk", Status: "Available"}}}
	if a.change("add", c, "", true) == nil {
		t.Fatal("unsafe folder")
	}
	c.Folder = "Test"
	run := func(op, id string) {
		t.Helper()
		if err := a.change(op, c, id, true); err != nil {
			t.Fatal(err)
		}
	}
	run("add", "")
	if a.channels[0].Videos[0].Status != "Available" {
		t.Fatal("queued back catalogue")
	}
	old := filepath.Join(media, "Test", "First [abcdefghijk].mp4")
	if e := os.WriteFile(old, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	c.Videos = []Video{{ID: "12345678901", Status: "Available"}}
	run("refresh", "")
	run("refresh", "")
	vs := a.channels[0].Videos
	if len(vs) != 2 || vs[0].Status != "Queued" || vs[1].Status != "Downloaded" {
		t.Fatal(vs)
	}
	if a.change("delete", c, "", false) == nil {
		t.Fatal("deleted active channel")
	}
	vs[0].Status = "Downloading"
	a.save()
	a.db.Close()
	a.root.Close()
	a = open(config, media)
	defer a.db.Close()
	defer a.root.Close()
	if a.channels[0].Videos[0].Status != "Queued" {
		t.Fatal("lost job")
	}
	run("cancel", "12345678901")
	run("queue", "12345678901")
	tool := filepath.Join(config, "yt-dlp")
	if e := os.WriteFile(tool, []byte("#!/bin/sh\necho '47.3%'\necho test > 'Test [12345678901].mkv'\n"), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("PATH", config+":"+os.Getenv("PATH"))
	if !a.job() || a.channels[0].Videos[0].Progress != 100 {
		t.Fatal(a.channels)
	}
	run("delete", "")
	if _, e := os.Stat(old); e != nil || len(a.channels) != 0 {
		t.Fatal("delete did not preserve file")
	}
}

func TestStorage(t *testing.T) {
	config, old, newDir, tmp := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	a := open(config, old)
	if a.configure(Storage{Media: newDir, Temp: newDir}) == nil {
		t.Fatal("same path")
	}
	blocked := filepath.Join(tmp, "file")
	if err := os.WriteFile(blocked, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if a.configure(Storage{Media: newDir, Temp: blocked}) == nil || a.storage.Ready {
		t.Fatal("invalid path accepted")
	}
	if err := a.configure(Storage{Media: old, Temp: tmp}); err != nil {
		t.Fatal(err)
	}
	if err := a.change("add", Channel{ID: "first", Folder: "First"}, "", false); err != nil {
		t.Fatal(err)
	}
	if err := a.configure(Storage{Media: newDir, Temp: tmp}); err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	a.root.Close()
	a = open(config, old)
	defer a.db.Close()
	defer a.root.Close()
	if !a.storage.Ready || a.storage.Temp != tmp || a.storage.Media != newDir {
		t.Fatal(a.storage)
	}
	if err := a.change("add", Channel{ID: "next", Folder: "Next"}, "", false); err != nil {
		t.Fatal(err)
	}
	if len(a.channels) != 1 || a.channels[0].ID != "next" || a.channels[0].Base != newDir {
		t.Fatal("old entry survived root change")
	}
}

func TestDSMSetup(t *testing.T) {
	dir := t.TempDir()
	media, tmp, yt, tv := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	for k, v := range map[string]string{"PLAYARR_DSM": "1", "SYNOPKG_PKG_STATUS": "INSTALL", "wizard_user": "viewer", "wizard_pass": "test123test", "wizard_confirm": "test123test", "wizard_media": media, "wizard_temp": tmp, "wizard_youtube": yt, "wizard_tv": tv} {
		t.Setenv(k, v)
	}
	if e := install(dir); e != nil {
		t.Fatal(e)
	}
	a := open(dir, t.TempDir())
	a.initDSM()
	if a.storage.Ready {
		t.Fatal("installer bypassed first launch")
	}
	if err := a.configure(Storage{Media: media, Temp: tmp, YouTube: yt, TV: tv}); err != nil {
		t.Fatal(err)
	}
	if !a.storage.Ready || a.storage.Media != media || a.storage.Temp != tmp || a.storage.YouTube != yt || a.storage.TV != tv {
		t.Fatal(a.storage)
	}
	if a.authenticate("viewer", "wrong") || !a.authenticate("viewer", "test123test") || a.authenticate("viewer", "wrong") {
		t.Fatal("login")
	}
	if e := a.change("add", Channel{ID: "first", Folder: "First"}, "", false); e != nil {
		t.Fatal(e)
	}
	a.db.Close()
	a.root.Close()
	t.Setenv("SYNOPKG_PKG_STATUS", "UPGRADE")
	for _, key := range []string{"wizard_user", "wizard_pass", "wizard_confirm"} {
		t.Setenv(key, "")
	}
	if e := install(dir); e != nil {
		t.Fatal(e)
	}
	a = open(dir, t.TempDir())
	a.initDSM()
	defer a.db.Close()
	defer a.root.Close()
	if !a.authenticate("viewer", "test123test") || a.channels[0].Base != yt || a.storage.TV != tv {
		t.Fatal("upgrade")
	}
}

func TestRootScope(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	defer a.root.Close()
	s := Storage{Media: t.TempDir(), Temp: t.TempDir(), YouTube: t.TempDir(), TV: t.TempDir(), SVTMovies: t.TempDir()}
	if err := a.configure(s); err != nil {
		t.Fatal(err)
	}
	a.channels = []Channel{{ID: "creator", Kind: "Creators", Videos: []Video{{ID: "v", Status: "Downloading"}}}, {ID: "movie", Kind: "Movies"}, {ID: "tv", Kind: "TV Shows"}}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	s.Temp = t.TempDir()
	if err := a.configure(s); err != nil || len(a.channels) != 3 {
		t.Fatal("temp reset", err)
	}
	old := s.YouTube
	s.YouTube = t.TempDir()
	for _, dir := range []string{old, s.YouTube} {
		if err := os.WriteFile(filepath.Join(dir, "test.mp4"), []byte("media"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if a.configure(s) == nil || a.storage.YouTube != old || len(a.channels) != 3 {
		t.Fatal("active reset")
	}
	a.channels[0].Videos[0].Status = "Queued"
	if err := a.configure(s); err != nil {
		t.Fatal(err)
	}
	if len(a.channels) != 2 || a.channels[0].ID != "movie" || a.channels[1].ID != "tv" {
		t.Fatal("wrong reset scope")
	}
	for _, dir := range []string{old, s.YouTube} {
		if data, err := os.ReadFile(filepath.Join(dir, "test.mp4")); err != nil || string(data) != "media" {
			t.Fatal("file changed")
		}
	}
}
