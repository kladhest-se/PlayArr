package main

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestIndependentQueues(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	a.storage.Ready = true
	a.channels = []Channel{{ID: "series", Source: svt + "/show", Videos: []Video{
		{ID: "a", URL: svt + "/video/a", Status: "Queued"},
		{ID: "b", URL: svt + "/video/b", Status: "Queued"},
		{ID: "c", URL: tv4 + "/video/c", Status: "Queued"},
		{ID: "d", URL: tv4 + "/video/d", Status: "Queued"},
	}}, {ID: "creator", Videos: []Video{{ID: "e", Status: "Queued"}, {ID: "f", Status: "Queued"}}}}
	for i := 0; i < 3; i++ {
		if a.claimDownload() == nil {
			t.Fatal("blocked source", i)
		}
	}
	if a.claimDownload() != nil {
		t.Fatal("exceeded default limits")
	}
	a.sys.Pref.Sources = map[string]SourceRule{"SVT Play": {Parallel: 2}, "TV4 Play": {Parallel: 2}}
	a.sys.Pref.Disabled = map[string]bool{"TV4 Play": true}
	if a.claimDownload() == nil || a.channels[0].Videos[1].Status != "Downloading" || a.claimDownload() != nil {
		t.Fatal("custom limit or disabled source")
	}
	a.sys.Pref.Sources["SVT Play"] = SourceRule{Parallel: 1}
	a.channels[0].Videos[0].Status = "Downloaded"
	a.channels[0].Videos = append(a.channels[0].Videos, Video{ID: "g", URL: svt + "/video/g", Status: "Queued"})
	if a.claimDownload() != nil {
		t.Fatal("limit reduction ignored")
	}
	a.channels[0].Videos[1].Status = "Failed"
	if a.claimDownload() == nil {
		t.Fatal("capacity not released")
	}
}

func TestOverlappingTransfers(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.root.Close()
	defer a.db.Close()
	a.storage.Ready = true
	a.storage.Temp = t.TempDir()
	a.sys.Pref.Reserve = 0
	a.sys.Pref.Sources = map[string]SourceRule{"SVT Play": {Parallel: 2}}
	bin := t.TempDir()
	t.Setenv("BARRIER", bin)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	script := `#!/bin/sh
id=${5##*/}
touch "$BARRIER/$id"
i=0
while [ ! -f "$BARRIER/a" ] || [ ! -f "$BARRIER/b" ]; do
 i=$((i+1))
 [ "$i" -lt 100 ] || exit 1
 sleep .05
done
printf video > "$4.$2"
`
	if err := os.WriteFile(filepath.Join(bin, "svtplay-dl"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(base, "Test"), 0755); err != nil {
		t.Fatal(err)
	}
	old := limits["SVT Play"]
	limits["SVT Play"] = newLimiter(10 * time.Millisecond)
	defer func() { limits["SVT Play"] = old }()
	a.channels = []Channel{{ID: "test", Kind: "TV Shows", Title: "Test", Base: base, Folder: "Test", Source: svt + "/show", Videos: []Video{
		{ID: "a", Season: 1, Episode: 1, URL: svt + "/video/a", Status: "Queued"},
		{ID: "b", Season: 1, Episode: 2, URL: svt + "/video/b", Status: "Queued"},
	}}}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); a.job() }()
	}
	wg.Wait()
	for _, v := range a.channels[0].Videos {
		if v.Status != "Downloaded" {
			t.Fatalf("%s %s", v.Status, v.Error)
		}
	}
}

func TestRetryClearsPreviousError(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	defer a.root.Close()
	a.storage.Ready = true
	a.channels = []Channel{{ID: "c", Videos: []Video{{ID: "one", Status: "Queued", Error: ytWait}}}}
	if a.claimDownload() == nil || a.channels[0].Videos[0].Error != "" {
		t.Fatal("stale error on active download")
	}
}
