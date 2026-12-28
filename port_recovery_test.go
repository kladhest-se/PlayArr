package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallerPortRecovery(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SYNOPKG_PKGDEST", dir)
	t.Setenv("wizard_user", "")
	t.Setenv("wizard_pass", "")
	cfg, err := os.ReadFile("synology/app/config")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(filepath.Join(dir, "app"), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "app/config"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "https-port")
	if err = os.WriteFile(path, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = install(dir); err != nil {
		t.Fatal(err)
	}
	if p, e := savedPort(dir); p != defaultHTTPSPort || e != nil {
		t.Fatal(p, e)
	}
	files, _ := filepath.Glob(path + ".invalid-*")
	if len(files) != 1 {
		t.Fatal(files)
	}
	if b, e := os.ReadFile(files[0]); e != nil || string(b) != "broken" {
		t.Fatal(e)
	}
	if err = os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	var pathErr *os.PathError
	if err = install(dir); !errors.As(err, &pathErr) {
		t.Fatal(err)
	}
}
