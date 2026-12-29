package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestYoutubeGap(t *testing.T) {
	if youtubeDelay(nil) != 2*time.Minute {
		t.Fatal("missing default")
	}
	for s, n := range map[int]int{-1: 120, 3601: 120, 0: 0, 30: 30, 3600: 3600} {
		if youtubeDelay(&s) != time.Duration(n)*time.Second {
			t.Fatal(s)
		}
	}
	now := time.Now()
	if youtubeWait(now, now) != "" || youtubeWait(now.Add(119*time.Second+1), now) != "YouTube cooldown · 2:00" {
		t.Fatal("countdown")
	}
}
func TestYoutubeScheduler(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	a.storage.Ready = true
	a.sys.Pref.Sources = map[string]SourceRule{"YouTube": {Parallel: 3}}
	a.channels = []Channel{{ID: "creator", Videos: []Video{{ID: "a", Status: "Queued"}, {ID: "b", Status: "Queued"}, {ID: "c", URL: svt + "/video/c", Status: "Queued"}}}}
	a.youtubeLast = time.Now().Add(-time.Second)
	a.channels[0].Videos[1].Rank = 2
	jobs := a.liveJobs()
	if jobs[0].Waiting != "Waiting in line" || !strings.HasPrefix(jobs[1].Waiting, "YouTube cooldown ·") {
		t.Fatal(jobs)
	}
	a.channels[0].Videos[1].Hold = true
	if !strings.HasPrefix(a.liveJobs()[0].Waiting, "YouTube cooldown ·") {
		t.Fatal("paused item kept cooldown")
	}
	a.channels[0].Videos[1].Hold = false
	if a.claimDownload() == nil || a.channels[0].Videos[2].Status != "Downloading" || a.claimDownload() != nil {
		t.Fatal("cooldown must only block YouTube")
	}
	a.youtubeLast = time.Now().Add(-3 * time.Minute)
	if a.claimDownload() == nil || a.claimDownload() != nil {
		t.Fatal("expected one YouTube download after cooldown")
	}
}
func TestDelayPersistence(t *testing.T) {
	defer activePolicy.Store(activePolicy.Load())
	gap := 7
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	for _, n := range []int{45, 0} {
		p := defaults()
		p.Sources = map[string]SourceRule{"YouTube": {YouTubeDelay: &n, YouTubeCache: &n, PreviewCache: &n, YouTubeLookupGap: &gap}}
		raw, _ := json.Marshal(p)
		if _, err := a.db.Exec("INSERT OR REPLACE INTO prefs VALUES(1,?)", raw); err != nil {
			t.Fatal(err)
		}
		a.initSystem()
		if currentPolicy().search != time.Duration(n)*time.Minute || currentPolicy().preview != time.Duration(n)*time.Minute || limits["YouTube"].spacing() != 7*time.Second {
			t.Fatal(currentPolicy())
		}
		if youtubeDelay(a.sys.Pref.Sources["YouTube"].YouTubeDelay) != time.Duration(n)*time.Second {
			t.Fatal(n)
		}
	}
}
