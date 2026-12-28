package main

import (
	"testing"
	"time"
)

func TestLibraryActivity(t *testing.T) {
	a := featureApp(t)
	if err := a.reportTables(); err != nil {
		t.Fatal(err)
	}
	a.recordTask("sample", time.Now(), true)
	for i := 0; i < 2; i++ {
		h, err := a.reports(syncRequest{Op: "reports"})
		if err != nil || len(h.Samples) != 1 || len(h.Tasks) != 1 || h.Tasks[0].Outcome != "Failed" {
			t.Fatal(h, err)
		}
	}
	if _, err := a.reports(syncRequest{Op: "restoreSnapshot", Key: "../bad"}); err == nil {
		t.Fatal("invalid snapshot accepted")
	}
}
func TestRestoreActivityBackup(t *testing.T) {
	a := featureApp(t)
	if err := a.reportTables(); err != nil {
		t.Fatal(err)
	}
	a.recordTask("original", time.Now(), false)
	name, err := a.task("Backup")
	if err != nil {
		t.Fatal(err)
	}
	if err = stageRestore(a.config, name); err != nil {
		t.Fatal(err)
	}
	a.recordTask("later", time.Now(), false)
	a.db.Close()
	if err = restore(a.config); err != nil {
		t.Fatal(err)
	}
	if len(a.backups()) < 2 {
		t.Fatal("missing recovery snapshot")
	}
	b := open(a.config, t.TempDir())
	defer b.db.Close()
	defer b.root.Close()
	h, err := b.reports(syncRequest{Op: "reports"})
	if err != nil || len(h.Tasks) != 1 || h.Tasks[0].Name != "original" {
		t.Fatal(h, err)
	}
}
