package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

func TestAutomaticPlex(t *testing.T) {
	var mu sync.Mutex
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Plex-Token") != "secret" || r.URL.Query().Get("X-Plex-Token") != "" {
			w.WriteHeader(401)
			return
		}
		if r.URL.Path == "/library/sections" {
			fmt.Fprint(w, `{"MediaContainer":{"Directory":[{"key":"1","type":"show","Location":[{"path":"/tv/"}]},{"key":"2","type":"movie","Location":[{"path":"/movies"}]},{"key":"3","type":"show","Location":[{"path":"/other"}]},{"key":"4","type":"artist","Location":[{"path":"/music"}]}]}}`)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		got = append(got, r.URL.Path+" "+r.URL.Query().Get("path"))
	}))
	defer server.Close()
	c := Connections{Plex: server.URL, Token: "secret"}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	if e := c.deliver("Plex", Event{EventType: "Test"}); e != nil {
		t.Fatal(e)
	}
	for _, item := range []Channel{{Base: "/tv", Folder: "A & B", Kind: "TV Shows"}, {Base: "/nas/movies", Folder: "Ensam hemma", Kind: "Movies"}} {
		if e := c.scanPlex(item); e != nil {
			t.Fatal(e)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(got, []string{"/library/sections/1/refresh /tv/A & B", "/library/sections/2/refresh /movies/Ensam hemma"}) {
		t.Fatal(got)
	}
}
func TestPlexTriggers(t *testing.T) {
	r := ConnectionRule{}
	if !r.wantsPlex("Import") || !r.wantsPlex("Upgrade") || !r.wantsPlex("Delete") || !r.wantsPlex("Rename") || !r.wantsPlex("FileDelete") || !r.wantsPlex("UpgradeDelete") {
		t.Fatal("defaults")
	}
	for _, event := range []string{"Import", "Upgrade", "Complete", "Add", "Delete", "FileDelete", "Rename", "UpgradeDelete"} {
		r := ConnectionRule{Triggers: []string{event}}
		if !r.wantsPlex("other", event) || r.wantsPlex("Failed") {
			t.Fatal(event)
		}
		r.Disabled = true
		if r.wantsPlex(event) {
			t.Fatal("disabled", event)
		}
	}
}

func TestConfiguredPlexSection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/proxy/library/sections/12/refresh" || r.Header.Get("X-Plex-Token") != "sample" {
			t.Error("wrong target")
		}
	}))
	defer srv.Close()
	c := Connections{Plex: srv.URL + "/proxy", Token: "sample", Section: "12"}
	if e := c.scanPlex(Channel{}); e != nil {
		t.Fatal(e)
	}
}
