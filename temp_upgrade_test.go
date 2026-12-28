package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpgradeTemp(t *testing.T) {
	t.Setenv("PLAYARR_DSM", "")
	config, media, root := t.TempDir(), t.TempDir(), t.TempDir()
	a := open(config, media)
	defer a.db.Close()
	defer a.root.Close()
	if err := a.configure(Storage{Media: media, Temp: root}); err != nil {
		t.Fatal(err)
	}
	if err := a.upgradeTemp(root); err != nil {
		t.Fatal(err)
	}
	a.loadStorage()
	want := filepath.Join(root, "incomplete")
	if a.storage.Temp != want {
		t.Fatal(a.storage)
	}
	if fi, err := os.Stat(want); err != nil || !fi.IsDir() {
		t.Fatal(err)
	}
	custom := t.TempDir()
	a.storage.Temp = custom
	if err := a.upgradeTemp(root); err != nil || a.storage.Temp != custom {
		t.Fatal(err)
	}
}
