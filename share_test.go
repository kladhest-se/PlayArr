package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDSMShareSetup(t *testing.T) {
	t.Setenv("PLAYARR_DSM", "")
	config, media, root := t.TempDir(), t.TempDir(), t.TempDir()
	a := open(config, media)
	s := dsmDefaults(root)
	if err := a.provisionShare(s); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tv-shows", "movies", "incomplete", "content creators"} {
		if fi, err := os.Stat(filepath.Join(root, name)); err != nil || !fi.IsDir() {
			t.Fatal(name)
		}
	}
	s.TV = t.TempDir()
	s.TV4Shows = s.TV
	if err := a.configure(s); err != nil {
		t.Fatal(err)
	}
	a.db.Close()
	t.Setenv("PLAYARR_DSM", "1")
	a = open(config, media)
	defer a.db.Close()
	s.Ready = true
	if a.storage != s {
		t.Fatal(a.storage)
	}
	other := t.TempDir()
	if err := os.Symlink(root, filepath.Join(other, "movies")); err != nil {
		t.Fatal(err)
	}
	if a.provisionShare(dsmDefaults(other)) == nil {
		t.Fatal("followed symlink")
	}
}
