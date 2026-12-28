package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicPages(t *testing.T) {
	for link, name := range map[string]string{
		"https://tv.nrk.no/serie/blank":                    "NRK TV",
		"https://dr.dk/drtv/serie/test_123":                "DRTV",
		"https://areena.yle.fi/1-4371942":                  "Yle Areena",
		"https://vimeo.com/channels/staffpicks":            "Vimeo",
		"https://www.twitch.tv/channel":                    "Twitch",
		"https://clips.twitch.tv/FaintLightGullWholeWheat": "Twitch",
	} {
		s, page := publicPage(link)
		if s.name != name || serviceName(Channel{Source: page}) != name || videoLimit(Video{URL: page}) != limits[name] || limits[name] == nil {
			t.Error(link)
		}
		args := strings.Join(publicArgs(page), " ")
		if !strings.Contains(args, "--no-geo-bypass") || !strings.Contains(args, "!has_drm") || strings.Contains(args, "cookies") {
			t.Error(args)
		}
	}
	for _, raw := range []string{"https://radio.nrk.no/program/ABCD12345678", "https://urplay.se/program/1", "https://areena.yle.fi/podcastit/1-2", "https://twitch.tv.evil.org/videos/1", "https://user@vimeo.com/1", "https://tv.nrk.no/serie/../foo", "https://www.dr.dk/drtv/live/one", "https://vimeo.com:443/1", "http://vimeo.com/1"} {
		if _, page := publicPage(raw); page != "" {
			t.Error(raw)
		}
	}
}
func TestPublicCatalogueAndDownload(t *testing.T) {
	a := featureApp(t)
	a.storage.Temp = t.TempDir()
	a.sys.Pref.Reserve = 0
	dir := t.TempDir()
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	for name, script := range map[string]string{
		"yt-dlp": `case "$*" in
 *--cookies*) exit 42;;
 *--simulate*) echo '{"title":"Test","entries":[
 {"url":"https://www.twitch.tv/videos/12","title":"Test 12","id":"v12"},
 {"url":"https://www.twitch.tv/videos/13","vcodec":"none"},
 {"url":"https://www.twitch.tv/videos/14","has_drm":true},
 {"url":"https://www.twitch.tv/videos/15","is_live":true},
 {"url":"https://www.twitch.tv/videos/16","availability":"subscriber_only"},
 {"url":"https://www.twitch.tv/videos/12"},
 {"url":"https://vimeo.com/33"},
 {"url":"http://localhost/test"}]}' ;;
 *--match-filter*) printf video > '2026-03-01 Test [v12].mkv';;
 *) exit 5;;
 esac`,
		"ffprobe": `echo '{"streams":[{"codec_type":"video","height":720}]}'`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	c, e := provider(context.Background(), "https://twitch.tv/example?x=3", "Creators", false)
	if e != nil || len(c.Videos) != 1 || c.Source != "https://www.twitch.tv/example/videos" || c.Videos[0].ID != "v12" {
		t.Fatal(c, e)
	}
	c.Base = t.TempDir()
	if err := os.Mkdir(filepath.Join(c.Base, c.Folder), 0755); err != nil {
		t.Fatal(err)
	}
	c.Videos[0].Status = "Queued"
	a.channels = []Channel{c}
	a.job()
	v := a.channels[0].Videos[0]
	if v.Status != "Downloaded" || v.Height != 720 || !strings.Contains(v.LocalPath, "[v12]") {
		t.Fatal(v)
	}
}
func TestNRKStreamingOnly(t *testing.T) {
	var n nrkNode
	if err := json.Unmarshal([]byte(`{"_embedded":{"seasons":[{"sequenceNumber":1,"_embedded":{"episodes":[{"prfId":"ID","sequenceNumber":3,"titles":{"title":"Episode title"},"usageRights":{"offline":false}}]}}]}}`), &n); err != nil {
		t.Fatal(err)
	}
	v := Video{ID: "ID", Status: "Available", URL: "https://tv.nrk.no/program/ID"}
	n.apply(map[string]*Video{"ID": &v}, 0)
	if v.Title != "Episode title" || v.Season != 1 || v.Episode != 3 || v.Status != "Streaming only" {
		t.Fatal(v)
	}
	if _, e := (&App{}).playback(context.Background(), v); e == nil {
		t.Fatal("streaming only")
	}
}
func TestPublicSourceMigration(t *testing.T) {
	a := featureApp(t)
	p := defaults()
	p.Name = "Retain settings"
	for _, s := range publicSources {
		delete(p.Minutes, s.name)
	}
	b, _ := json.Marshal(p)
	if _, e := a.db.Exec("INSERT OR REPLACE INTO prefs(id,data) VALUES(1,?)", b); e != nil {
		t.Fatal(e)
	}
	a.initSystem()
	if a.sys.Pref.Name != p.Name || a.sys.Pref.Minutes["Twitch"] != 60 {
		t.Fatal("previous preferences lost")
	}
}
