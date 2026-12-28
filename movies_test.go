package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestMovieNamesAndMove(t *testing.T) {
	base, extra, config := t.TempDir(), t.TempDir(), t.TempDir()
	a := open(config, base)
	s := Storage{Media: base, Temp: t.TempDir(), Extra: &map[string][]string{"Movies": {extra}}}
	if err := a.configure(s); err != nil {
		t.Fatal(err)
	}
	c := Channel{ID: "test", Title: "Ensam hemma", Kind: "Movies", Folder: "Ensam hemma", Base: base, Source: svt + "/video/abc", Videos: []Video{{ID: "abc", Height: 1080, Status: "Downloaded"}}}
	var hits imdbSuggestions
	if e := json.Unmarshal([]byte(`{"d":[{"id":"tt0099785","qid":"movie","y":1990,"l":"Home Alone","s":"Macaulay Culkin, Joe Pesci"}]}`), &hits); e != nil {
		t.Fatal(e)
	}
	hits.matchMovie(&c, "Home Alone", "", "")
	if c.Details != nil {
		t.Fatal("unverified title match")
	}
	c.Overview = "Joe Pesci (Home Alone)"
	hits.matchMovie(&c, "Home Alone", "", "")
	folder := movieName(c, nil)
	if folder != "Home.Alone.1990.tt0099785" {
		t.Fatal(folder)
	}
	if err := os.Mkdir(filepath.Join(base, c.Folder), 0755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"old.mkv", "old.sv.srt"} {
		if e := os.WriteFile(filepath.Join(base, c.Folder, name), []byte("test media"), 0644); e != nil {
			t.Fatal(e)
		}
	}
	a.channels = []Channel{c}
	a.save()
	item := &a.channels[0]
	if e := os.Mkdir(filepath.Join(extra, "occupied"), 0755); e != nil {
		t.Fatal(e)
	}
	if a.moveItem(item, c, extra, "occupied") == nil || a.moveItem(item, c, extra, "../escape") == nil || a.moveItem(item, c, t.TempDir(), folder) == nil {
		t.Fatal("unsafe move")
	}
	item.Videos[0].Status = "Downloading"
	if a.moveItem(item, c, extra, folder) == nil {
		t.Fatal("active move")
	}
	item.Videos[0].Status = "Downloaded"
	if e := a.moveItem(item, c, extra, folder); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(base, c.Folder)); !os.IsNotExist(e) {
		t.Fatal("old directory remains")
	}
	files, e := a.renamePreview(c.ID)
	if e != nil || len(files) != 2 {
		t.Fatal(files, e)
	}
	if e = a.applyNames(c.ID, files); e != nil {
		t.Fatal(e)
	}
	for _, suffix := range []string{".mkv", ".sv.srt"} {
		data, e := os.ReadFile(filepath.Join(extra, folder, "Home.Alone.1990.1080p.tt0099785-svtplay"+suffix))
		if e != nil || string(data) != "test media" {
			t.Fatal(e)
		}
	}
	a.db.Close()
	a.root.Close()
	a = open(config, base)
	defer a.db.Close()
	defer a.root.Close()
	if a.channels[0].Base != extra || !a.storage.acceptRoot(c, extra) || a.channels[0].Videos[0].LocalPath == "" {
		t.Fatal("lost move on restart")
	}
}

func TestSourceChoices(t *testing.T) {
	c := Channel{Source: svt + "/show", Monitor: true, Mode: "All", Tags: "family,News", Videos: []Video{{Status: "Available", AirDate: "2001-01-01"}}}
	p := defaults()
	p.Sources = map[string]SourceRule{"SVT Play": {Priority: 4, MaxAge: 2, Tags: "news"}}
	c.queueMissing(nil, p)
	if c.Videos[0].Status != "Available" || p.priority(c, c.Videos[0]) != 4 {
		t.Fatal("age or priority")
	}
	c.Videos[0].AirDate = ""
	for _, rule := range []SourceRule{{NoAuto: true}, {Tags: "sport"}} {
		p.Sources["SVT Play"] = rule
		c.queueMissing(nil, p)
		if c.Videos[0].Status != "Available" {
			t.Fatal("unexpected automatic job")
		}
	}
	p.Sources["SVT Play"] = SourceRule{Tags: "news"}
	c.queueMissing(nil, p)
	if c.Videos[0].Status != "Queued" {
		t.Fatal("tag match")
	}
	p.Disabled = map[string]bool{"SVT Play": true}
	if p.automatic(c, c.Videos[0]) {
		t.Fatal("disabled source")
	}
}
