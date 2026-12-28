package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteLibrary(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" && strings.Contains(r.URL.RawQuery, "secret") {
			t.Error("credential in URL")
		}
		switch r.URL.Path {
		case "/library/sections":
			fmt.Fprint(w, `{"MediaContainer":{"Directory":[{"key":"1","title":"TV","type":"show","Location":[{"path":"/tv"}]}]}}`)
		case "/identity":
			fmt.Fprint(w, `{"MediaContainer":{"machineIdentifier":"machine","version":"1.42"}}`)
		case "/library/sections/1/all":
			if r.Header.Get("X-Plex-Token") != "secret" || r.URL.Query().Get("type") != "4" {
				t.Error("invalid Plex request")
			}
			fmt.Fprint(w, `{"MediaContainer":{"totalSize":2,"Metadata":[{"ratingKey":"9","viewOffset":23000,"viewCount":1,"Media":[{"Part":[{"file":"/tv/episode.mp4"}]}]}]}}`)
		case "/Library/VirtualFolders":
			fmt.Fprint(w, `[{"Name":"TV","ItemId":"1","Locations":["/tv"]}]`)
		case "/System/Info/Public":
			fmt.Fprint(w, `{"Version":"10.11"}`)
		case "/Users":
			fmt.Fprint(w, `[{"Name":"Alex","Id":"123"}]`)
		case "/Users/123/Items":
			if r.Header.Get("X-Emby-Token") != "secret" || r.URL.Query().Get("ParentId") != "1" {
				t.Error("invalid Jellyfin request")
			}
			fmt.Fprint(w, `{"TotalRecordCount":2,"Items":[{"Id":"9","Path":"/tv/episode.mp4","UserData":{"Played":true,"PlaybackPositionTicks":230000000}}]}`)
		default:
			t.Error(r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, name := range []string{"Plex", "Jellyfin"} {
		q := libraryQuery{Server: name}
		url, key := server.URL, "secret"
		if name == "Jellyfin" {
			url += "?api_key=secret"
			key = ""
		}
		index, e := q.lookup(t.Context(), url, key)
		if e != nil || index.Version == "" || len(index.Libraries) != 1 || index.Libraries[0].Paths[0] != "/tv" {
			t.Fatal(index, e)
		}
		raw, _ := json.Marshal(index)
		if strings.Contains(string(raw), "secret") {
			t.Fatal("leaked credential")
		}
		q.Library = index.Libraries[0].ID
		q.Kind = index.Libraries[0].Kind
		if name == "Jellyfin" {
			q.User = index.Users[0].ID
		}
		page, e := q.lookup(t.Context(), url, key)
		if e != nil || page.Next != 1 || len(page.Items) != 1 || !page.Items[0].Played || page.Items[0].Seconds != 23 {
			t.Fatal(page, e)
		}
		q.Library = "../bad"
		if _, e = q.lookup(t.Context(), url, key); e == nil {
			t.Fatal("invalid ID accepted")
		}
	}
}
func TestPeakSchedule(t *testing.T) {
	if peakLimit(0, 500, 22, 6, 0) != 500 || peakLimit(0, 500, 22, 6, 6) != 0 || peakLimit(100, 500, 8, 18, 8) != 100 || peakLimit(0, 500, 8, 8, 8) != 0 || validPeak(1, 24, 1) {
		t.Fatal("scheduled cap")
	}
}

func TestSeriesPunctuation(t *testing.T) {
	if !sameSeriesName("Svensson, Svensson", "svensson svensson") || sameSeriesName("Svensson, Svensson", "Svensson, Svensson - The Movie") || sameSeriesName("Ö", "O") {
		t.Fatal("series identity")
	}
}
func TestScheduledRecycle(t *testing.T) {
	a := featureApp(t)
	a.sys.Pref.RecycleDays = 2
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "Test"), 0755); err != nil {
		t.Fatal(err)
	}
	name := "Video [abcdefghijk].mp4"
	path := filepath.Join(base, "Test", name)
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	stat, _ := os.Stat(path)
	c := Channel{Base: base, ID: "test", Title: "Test", Folder: "Test", Videos: []Video{{ID: "abcdefghijk", Title: "A & B", Status: "Downloaded", LocalPath: name, LocalRevision: revision(stat), Finished: 123}}}
	a.channels = []Channel{c}

	if err := a.scheduleRecycle(c.ID, c.Videos[0].ID, revision(stat), 1); err != nil {
		t.Fatal(err)
	}
	when := c.Videos[0].RecycleAfter
	a.recycleDue(when - 1)
	a.sys.Pref.RecycleDays = 0
	a.recycleDue(when)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	a.sys.Pref.RecycleDays = 2
	a.recycleDue(when)
	if len(a.channels[0].Bin) != 1 {
		t.Fatal("expected recoverable file")
	}
}
