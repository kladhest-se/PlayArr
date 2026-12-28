package main

import (
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func TestBrowseShare(t *testing.T) {
	base := t.TempDir()
	child := filepath.Join(base, "Video & Music")
	if e := os.Mkdir(child, 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.Symlink(t.TempDir(), filepath.Join(base, "outside")); e != nil {
		t.Fatal(e)
	}
	paths := []string{base}
	list, e := browse(paths, base)
	if e != nil || len(list.Folders) != 1 || list.Folders[0] != child || list.Parent != "" {
		t.Fatal(list, e)
	}
	list, e = browse(paths, child)
	if e != nil || list.Parent != base {
		t.Fatal(list, e)
	}
	for _, p := range []string{base + "/outside", base + "/..", filepath.Dir(base)} {
		if _, e = browse(paths, p); e == nil {
			t.Fatal(p)
		}
	}
}
func TestInstallPort(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"0", loopbackPort, "1023", "65536", "018473", "abc"} {
		if validPort(p) {
			t.Fatal(p)
		}
	}
	if p, e := savedPort(dir); p != defaultHTTPSPort || e != nil {
		t.Fatal(p, e)
	}
	l, e := net.Listen("tcp", ":0")
	if e != nil {
		t.Fatal(e)
	}
	p := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	if setPort(dir, "", p) == nil {
		t.Error("accepted occupied port")
	}
	l.Close()
	b, e := os.ReadFile("synology/app/config")
	if e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(dir, "app/config")
	if e = os.Mkdir(filepath.Dir(file), 0755); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(file, b, 0644); e != nil {
		t.Fatal(e)
	}
	if e = setPort(dir, dir, p); e != nil {
		t.Fatal(e)
	}
	if got, e := savedPort(dir); got != p || e != nil {
		t.Fatal(got, e)
	}
	b, e = os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	var cfg map[string]map[string]map[string]any
	if json.Unmarshal(b, &cfg) != nil || cfg[".url"][launcherID]["port"] != p {
		t.Fatal("launcher port")
	}
}
