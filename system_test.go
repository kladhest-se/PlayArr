package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApprovedNames(t *testing.T) {
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	folder := filepath.Join(base, "Show")
	if err := os.Mkdir(folder, 0755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "orig [abc].mp4")
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	a.channels = []Channel{{ID: "a", Title: "Test", Base: base, Folder: "Show", Videos: []Video{{ID: "abc", Title: "New name"}}}}
	preview := func() []localFile {
		f, e := a.renamePreview("a")
		if e != nil || len(f) != 1 {
			t.Fatal(f, e)
		}
		return f
	}
	f := preview()
	if e := a.applyNames("a", nil); e == nil {
		t.Fatal("empty accepted")
	}
	f[0].Proposed = "../oops.mp4"
	if e := a.applyNames("a", f); e == nil {
		t.Fatal("forged target accepted")
	}
	f = preview()
	if e := os.WriteFile(file, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.applyNames("a", f); e == nil {
		t.Fatal("stale preview accepted")
	}
	f = preview()
	target := filepath.Join(folder, f[0].Proposed)
	if e := os.WriteFile(target, []byte("different"), 0600); e != nil {
		t.Fatal(e)
	}
	if e := a.applyNames("a", f); e == nil {
		t.Fatal("conflict accepted")
	}
	if b, e := os.ReadFile(target); e != nil || string(b) != "different" {
		t.Fatal(e)
	}
	if e := os.Remove(target); e != nil {
		t.Fatal(e)
	}
	if e := a.applyNames("a", preview()); e != nil {
		t.Fatal(e)
	}
	if b, e := os.ReadFile(target); e != nil || string(b) != "changed" {
		t.Fatal(e)
	}
	if _, e := os.Stat(file); !os.IsNotExist(e) {
		t.Fatal(e)
	}
}
func TestFixedSettings(t *testing.T) {
	p := defaults()
	if !p.valid() || allowed("nas", "example.com") || !allowed("nas, localhost", "NAS:18473") {
		t.Fatal("defaults")
	}
	if p.profile("Up to 1080p").Max != 1080 || p.profile("Up to 1080p").Min != 0 {
		t.Fatal("resolution limit should allow lower quality streams")
	}
	args := strings.Join((Profile{Min: 720, Max: 1080}).args(), " ")
	if !strings.Contains(args, "[height>=720][height<=1080]") {
		t.Fatal(args)
	}
	p.Minutes["Scan"] = -1
	if p.valid() {
		t.Fatal("invalid schedule")
	}
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	if _, e := a.task("Backup"); e != nil || len(a.backups()) != 1 {
		t.Fatal(e)
	}
	if _, e := a.task("Scan"); e != nil {
		t.Fatal(e)
	}
}
func TestProbeFixture(t *testing.T) {
	path := os.Getenv("PLAYARR_TEST_VIDEO")
	if path == "" {
		t.Skip()
	}
	h, codec := probe(path)
	if h != 240 || !strings.Contains(codec, "h264") {
		t.Fatal(h, codec)
	}
}
