package main

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func featureApp(t *testing.T) *App {
	t.Helper()
	a := open(t.TempDir(), t.TempDir())
	t.Cleanup(func() { a.db.Close(); a.root.Close() })
	a.storage.Ready = true
	return a
}
func TestQueueFiltersAndOrder(t *testing.T) {
	a := featureApp(t)
	c := Channel{ID: "test", Title: "Test", Monitor: true, Mode: "All", Filter: MonitorFilter{Include: "history|documentary", Exclude: "clip", MinMinutes: 3}, Videos: []Video{
		{ID: "a", Title: "History", Duration: 210, Status: "Available"},
		{ID: "b", Title: "History clip", Duration: 270, Status: "Available"},
		{ID: "c", Title: "Documentary", Duration: 70, Status: "Available"},
	}}
	if !c.Filter.valid() || (MonitorFilter{Include: "["}).valid() {
		t.Fatal("patterns")
	}
	c.queueMissing(nil, a.sys.Pref)
	if c.Videos[0].Status != "Queued" || c.Videos[1].Status != "Available" || c.Videos[2].Status != "Available" {
		t.Fatal(c.Videos)
	}
	a.channels = []Channel{c}
	apply := func(q LibraryAction) {
		q.Channel = "test"
		if err := a.applyAction(q); err != nil {
			t.Fatal(err)
		}
	}
	apply(LibraryAction{Op: "hold", Video: "a"})
	if a.claimDownload() != nil {
		t.Fatal("held job started")
	}
	apply(LibraryAction{Op: "resume", Video: "a"})
	if a.applyAction(LibraryAction{Op: "bulk", Channel: "test", IDs: []string{"b", "missing"}}) == nil || c.Videos[1].Status != "Available" {
		t.Fatal("partial bulk change")
	}
	apply(LibraryAction{Op: "bulk", IDs: []string{"b", "c"}})
	apply(LibraryAction{Op: "sort", Order: [][2]string{{"test", "c"}, {"test", "a"}, {"test", "b"}}})
	if a.claimDownload() == nil || c.Videos[2].Status != "Downloading" {
		t.Fatal("order")
	}
	rule := SourceRule{FromHour: 22, ToHour: 6}
	if !rule.allowedAt(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) || rule.allowedAt(time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatal("overnight window")
	}
}
func TestMappingAndCreatorTabs(t *testing.T) {
	a := featureApp(t)
	a.channels = []Channel{{ID: "show", Kind: "TV Shows", Videos: []Video{{ID: "ep", Title: "Original", Season: 1, Episode: 2}}}}
	if e := a.applyAction(LibraryAction{Op: "map", Channel: "show", Video: "ep", Title: "Custom", Season: 1990, Episode: 3}); e != nil {
		t.Fatal(e)
	}
	v := &a.channels[0].Videos[0]
	updateEpisode(v, Video{Title: "Updated", Season: 1, Episode: 2, Duration: 90})
	if v.Season != 1990 || v.Episode != 3 || v.Title != "Custom" || v.Duration != 90 {
		t.Fatal(v)
	}
	a.channels = []Channel{{ID: "channel", Monitor: true, Mode: "All"}}
	for range 2 {
		if err := a.mergeTab("channel", "shorts", []byte(`{"entries":[{"id":"abcdefghijk","title":"Short"},{"id":"12345678901","live_status":"is_live"}]}`)); err != nil {
			t.Fatal(err)
		}
	}
	a.channels[0].queueMissing(nil, a.sys.Pref)
	if len(a.channels[0].Videos) != 1 || a.channels[0].Videos[0].Status != "Available" {
		t.Fatal("shorts scheduled")
	}
}
func TestRecycleAndNFO(t *testing.T) {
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
	root, e := os.OpenRoot(base)
	if e != nil {
		t.Fatal(e)
	}
	defer root.Close()
	if e = writeNFO(root, "Test", name, c, c.Videos[0], a.sys.Pref); e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(strings.TrimSuffix(path, ".mp4") + ".nfo")
	if e != nil || !strings.Contains(string(data), "A &amp; B") {
		t.Fatal(string(data), e)
	}
	feed, e := xml.Marshal(recentFeed(a.channels, "https://localhost/"))
	if e != nil || !strings.Contains(string(feed), "<item>") {
		t.Fatal(e)
	}
	if e = a.removeVideo("test", "abcdefghijk", name, revision(stat)); e != nil {
		t.Fatal(e)
	}
	token := a.channels[0].Bin[0].Token
	if e = os.WriteFile(path, []byte("other"), 0600); e != nil {
		t.Fatal(e)
	}
	if a.recycle("test", token, 0) == nil {
		t.Fatal("overwrote a file")
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e = a.recycle("test", token, 0); e != nil {
		t.Fatal(e)
	}
	data, e = os.ReadFile(path)
	if e != nil || string(data) != "original" {
		t.Fatal("restore failed")
	}
}

func TestTransferControl(t *testing.T) {
	a := featureApp(t)
	a.storage.Temp = t.TempDir()
	a.sys.Pref.Reserve = 0
	base := t.TempDir()
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("BARRIER", bin)
	script := `#!/bin/sh
i=0
while [ ! -f "$BARRIER/go" ];do
 i=$((i+1));[ "$i" -lt 200 ] || exit 1
 sleep .025
done
printf video > "$4.$2"
`
	if err := os.WriteFile(filepath.Join(bin, "svtplay-dl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(base, "Test"), 0755); err != nil {
		t.Fatal(err)
	}
	a.channels = []Channel{{ID: "test", Title: "Test", Base: base, Folder: "Test", Kind: "TV Shows", Source: svt + "/show", Videos: []Video{{ID: "a", Title: "Episode", Season: 1, Episode: 1, Status: "Queued", URL: svt + "/video/a"}}}}
	done := make(chan bool, 1)
	run := a.claimDownload()
	if run == nil {
		t.Fatal("not scheduled")
	}
	go func() { run(); done <- true }()
	action := func(op string) error { return a.applyAction(LibraryAction{Op: op, Channel: "test", Video: "a"}) }
	until := time.Now().Add(5 * time.Second)
	for action("hold") != nil {
		if time.Now().After(until) {
			t.Fatal("not active")
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
		t.Fatal("finished while paused")
	case <-time.After(150 * time.Millisecond):
	}
	if err := action("resume"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		t.Fatal("resume timeout")
	}
	if v := a.channels[0].Videos[0]; v.Status != "Downloaded" || v.Hold {
		t.Fatal(v)
	}
}

func TestDeletedTitleRecovery(t *testing.T) {
	a := featureApp(t)
	a.storage.Temp = t.TempDir()
	a.sys.Pref.Reserve = 0
	a.sys.Pref.Recreate = false
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(bin, "svtplay-dl"), []byte("#!/bin/sh\nprintf video > \"$4.$2\"\n"), 0755))
	c := Channel{ID: "test", Kind: "TV Shows", Title: "Politikbyrån", Base: t.TempDir(), Folder: "Politikbyrån", Source: svt + "/show", Videos: []Video{{ID: "eEqJZ97", Title: "Årskrönika", Season: 8, URL: svt + "/video/eEqJZ97", Status: "Queued"}}}
	a.channels = []Channel{c}
	a.job()
	show := filepath.Join(c.Base, c.Folder)
	v := a.channels[0].Videos[0]
	if v.Status != "Downloaded" || v.LocalPath == "" {
		t.Fatal(v)
	}
	must(os.Remove(filepath.Join(show, v.LocalPath)))
	must(os.Remove(show))
	must(os.Symlink(filepath.Join(c.Base, "gone"), show))
	if a.change("scan", c, "", false) == nil || a.channels[0].Videos[0].Status != "Downloaded" {
		t.Fatal("symlink accepted")
	}
	must(os.Remove(show))
	must(os.Remove(c.Base))
	if a.change("scan", c, "", false) == nil || a.channels[0].Videos[0].Status != "Downloaded" {
		t.Fatal("offline root")
	}
	must(os.Mkdir(c.Base, 0755))
	must(a.change("refresh", c, "", false))
	must(a.change("scan", c, "", false))
	v = a.channels[0].Videos[0]
	if !v.Missing || v.Status != "Available" || v.LocalPath != "" || v.Bytes != 0 || v.LocalRevision != "" || v.Finished != 0 || len(a.channels[0].Files) != 0 {
		t.Fatal(v)
	}
	if _, err := os.Stat(show); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	must(a.change("queue", c, v.ID, false))
	a.job()
	v = a.channels[0].Videos[0]
	if v.Status != "Downloaded" || v.Missing {
		t.Fatal(v)
	}
	_, err := os.Stat(filepath.Join(show, v.LocalPath))
	must(err)
}
