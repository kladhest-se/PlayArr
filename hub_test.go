package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHubAuditAndTimer(t *testing.T) {
	a := featureApp(t)
	base := t.TempDir()
	a.channels = []Channel{{Base: base, Folder: "old"}}
	if e := os.Mkdir(filepath.Join(base, "old"), 0700); e != nil {
		t.Fatal(e)
	}
	a.restoreHold()
	end := time.Now().Add(time.Hour).Unix()
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer", Until: end}); e != nil {
		t.Fatal(e)
	}
	a.syncWorker.until.Store(0)
	a.restoreHold()
	if a.syncWorker.until.Load() != end {
		t.Fatal("timer lost")
	}
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer", Until: 1}); e == nil {
		t.Fatal("accepted past time")
	}
	if _, e := a.hub(context.Background(), syncRequest{Op: "timer"}); e != nil || a.syncWorker.until.Load() != 0 {
		t.Fatal("resume", e)
	}
	path := filepath.Join(base, "old", "extra.mp4")
	if e := os.WriteFile(path, []byte("ok"), 0600); e != nil {
		t.Fatal(e)
	}
	h, e := a.hub(context.Background(), syncRequest{Op: "audit"})
	if e != nil || len(h.Findings) != 1 || h.Free[base] == 0 {
		t.Fatal(h, e)
	}
	if b, e := os.ReadFile(path); e != nil || string(b) != "ok" {
		t.Fatal("modified file")
	}
}
