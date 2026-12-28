package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccessAndAPI(t *testing.T) {
	dir := t.TempDir()
	a := open(dir, t.TempDir())
	defer a.db.Close()
	defer a.root.Close()
	a.password = "test123test"
	if e := a.loadConnections(); e != nil {
		t.Fatal(e)
	}
	call := func(path, body, auth string, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-PlayArr", "1")
		if auth == "admin" {
			r.SetBasicAuth("admin", a.password)
		} else if auth != "" {
			r.Header.Set("X-Api-Key", auth)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	call("/", "", "", 401)
	call("/api/connect", `{"Action":"access","Open":true}`, "admin", 200)
	call("/", "", "", 200)
	if !strings.Contains(call("/", "", "", 200), `data-access-mode="open"`) {
		t.Fatal("expected open UI")
	}
	call("/api/connect", "", "", 200)
	call("/api/system", `{"Action":"get"}`, "", 200)
	call("/api/storage", "{}", "", 400)
	call("/api/folders", "", "", 200)
	call("/api/v1/queue", "", "", 401)
	old := a.links.Key
	for _, path := range []string{"library", "history", "queue", "system/status"} {
		call("/api/v1/"+path, "", old, 200)
	}
	call("/api/connect", `{"Action":"rotate"}`, "admin", 200)
	call("/api/v1/library", "", old, 401)
	if e := a.configure(a.storage); e != nil {
		t.Fatal(e)
	}
	a.channels = []Channel{{ID: "test", Videos: []Video{{ID: "x", Status: "Available"}}}}
	call("/api/v1/queue", `{"Channel":"test","Video":"x"}`, a.links.Key, 200)
	if !strings.Contains(call("/api/v1/queue", "", a.links.Key, 200), "Queued") {
		t.Fatal("missing job")
	}
	call("/api/connect", `{"Action":"save","Plex":"http://localhost:32400","Token":"PRIVATE","Section":"3"}`, "admin", 200)
	if strings.Contains(call("/api/connect", "", "admin", 200), "PRIVATE") {
		t.Fatal("token exposed")
	}
	call("/api/connect", `{"Action":"save","Plex":"http://other"}`, "admin", 400)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/library/sections/5" {
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	call("/api/connect", `{"Action":"test","Agent":"Plex","Plex":"`+server.URL+`","Section":"5","Token":"draft"}`, "admin", 200)
	if a.links.Token != "PRIVATE" || a.links.Section != "3" {
		t.Fatal("test changed saved settings")
	}
	legacy := a.links
	legacy.FullAccess = false
	if err := writePrivate(filepath.Join(dir, "connections.json"), legacy); err != nil {
		t.Fatal(err)
	}
	if err := a.loadConnections(); err != nil {
		t.Fatal(err)
	}
	call("/api/system", `{"Action":"get"}`, "", 200)
	call("/api/connect", "", "", 200)
	call("/api/v1/queue", "", "", 401)
	b := &App{config: dir}
	if e := b.loadConnections(); e != nil || !b.links.Open || b.links.Key != a.links.Key {
		t.Fatal("lost settings")
	}
	fi, _ := os.Stat(filepath.Join(dir, "connections.json"))
	if fi.Mode().Perm()&077 != 0 {
		t.Fatal(fi.Mode())
	}
	call("/api/connect", `{"Action":"access","Open":false}`, "admin", 200)
	call("/", "", "", 401)
}
func TestConnections(t *testing.T) {
	got := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" && r.Header.Get("X-Plex-Token") == "test" {
			got <- r.URL.Path
			return
		}
		var p map[string]any
		if json.NewDecoder(r.Body).Decode(&p) != nil {
			w.WriteHeader(400)
			return
		}
		for _, key := range []string{"content", "text", "EventType"} {
			if p[key] != nil {
				got <- key
				return
			}
		}
		w.WriteHeader(400)
	}))
	defer srv.Close()
	c := Connections{Plex: srv.URL, Section: "7", Token: "test", Discord: srv.URL, Slack: srv.URL, Webhook: srv.URL}
	c.notify(Event{EventType: "Download"})
	c.notify(Event{EventType: "Failed"})
	if e := c.deliver("Plex", Event{EventType: "Test"}); e != nil {
		t.Fatal(e)
	}
	c.Rules = map[string]ConnectionRule{"Plex": {Disabled: true}, "Webhook": {SkipFailed: true}, "Discord": {SkipDownload: true}, "Slack": {Disabled: true}}
	c.notify(Event{EventType: "Download"})
	c.notify(Event{EventType: "Failed"})
	close(got)
	found := map[string]int{}
	for k := range got {
		found[k]++
	}
	if found["/library/sections/7/refresh"] != 1 || found["/library/sections/7"] != 1 || found["text"] != 2 || found["content"] != 3 || found["EventType"] != 3 {
		t.Fatal(found)
	}
}

func TestJellyfinLibraryUpdate(t *testing.T) {
	calls := make(chan string, 5)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Emby-Token") != "a+b" || r.URL.RawQuery != "" {
			t.Error("unexpected request credentials")
		}
		calls <- r.Method + " " + r.URL.Path
	}))
	defer server.Close()
	c := Connections{Jellyfin: server.URL + "/jf/?api_key=a%2Bb"}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	if err := c.deliver("Jellyfin", Event{EventType: "Test"}); err != nil {
		t.Fatal(err)
	}
	c.notify(Event{EventType: "Failed"})
	c.notify(Event{EventType: "Download"})
	if len(calls) != 2 || <-calls != "GET /jf/System/Info" || <-calls != "POST /jf/Library/Refresh" {
		t.Fatal("unexpected server requests")
	}
}

func TestExtraWebhook(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	defer a.root.Close()
	if e := a.loadConnections(); e != nil {
		t.Fatal(e)
	}
	save := func(agent, url string) {
		body, _ := json.Marshal(map[string]any{"Agent": agent, "Action": "save", "Webhook": url, "Rule": ConnectionRule{Name: "Events"}})
		req := httptest.NewRequest("POST", "/api/connect", strings.NewReader(string(body)))
		req.Header.Set("X-PlayArr", "1")
		w := httptest.NewRecorder()
		a.manage(w, req)
		if w.Code != 200 || strings.Contains(w.Body.String(), "private") {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	save("Webhook", "https://example.com/private")
	save("Webhook-new", "https://example.org/private")
	if e := a.loadConnections(); e != nil {
		t.Fatal(e)
	}
	if len(a.links.Webhooks) != 1 {
		t.Fatal("missing second hook")
	}
	for id := range a.links.Webhooks {
		save(id, "")
	}
	if len(a.links.Webhooks) != 0 || a.links.Webhook != "https://example.com/private" {
		t.Fatal("wrong hook removed")
	}
}
