package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreatorRemoval(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	defer a.root.Close()
	v := Video{ID: "aAbBcCdDeE1", Title: "Test", AirDate: "2026-11-02", Status: "Downloaded"}
	c := Channel{Base: base, ID: "show", Folder: "LGR", Title: "LGR", Kind: "Creators"}
	name := defaults().filename(c, v, ".mp4")
	if name != "2026-11-02 - Test [aAbBcCdDeE1].mp4" {
		t.Fatal(name)
	}
	path := filepath.Join(base, c.Folder, name)
	if e := os.Mkdir(filepath.Dir(path), 0755); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{path, path + ".srt"} {
		if e := os.WriteFile(p, []byte("dummy"), 0644); e != nil {
			t.Fatal(e)
		}
	}
	fi, _ := os.Stat(path)
	v.LocalRevision = revision(fi)
	v.LocalPath = name
	c.Videos = []Video{v}
	a.channels = []Channel{c}
	if a.removeVideo(c.ID, v.ID, name, "stale") == nil || a.removeVideo(c.ID, v.ID, "../"+name, v.LocalRevision) == nil {
		t.Fatal("unsafe removal")
	}
	if err := a.removeVideo(c.ID, v.ID, name, v.LocalRevision); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("file remains")
	}
	if _, err := os.Stat(path + ".srt"); err != nil {
		t.Fatal(err)
	}
	if !c.Videos[0].Skipped || c.Videos[0].Status != "Available" {
		t.Fatal(c.Videos)
	}
}
func TestPlexServerBinding(t *testing.T) {
	a := &App{config: t.TempDir(), plexSessions: map[string]plexLogin{"flow": {expires: time.Now().Add(time.Minute), servers: map[string]string{"https://nas.plex.direct": "server-secret"}}}}
	save := func(url string) int {
		req := httptest.NewRequest("POST", "/api/connect", strings.NewReader(`{"Action":"save","Agent":"Plex","Section":"3","Session":"flow","Plex":"`+url+`"}`))
		req.Header.Set("X-PlayArr", "1")
		w := httptest.NewRecorder()
		a.manage(w, req)
		if strings.Contains(w.Body.String(), "server-secret") {
			t.Fatal("secret exposed")
		}
		return w.Code
	}
	if save("https://other.invalid") != 400 || save("https://nas.plex.direct") != 200 || a.links.Token != "server-secret" || save("https://nas.plex.direct") != 400 {
		t.Fatal("server binding or replay")
	}
}
