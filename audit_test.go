package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAuditOrder(t *testing.T) {
	conf, media := t.TempDir(), t.TempDir()
	a := open(conf, media)
	a.channels = []Channel{{ID: "A"}, {ID: "B"}, {ID: "C"}, {ID: "D"}}
	a.save()
	a.channels = a.channels[2:]
	a.save()
	a.channels = append(a.channels, Channel{ID: "E"})
	a.save()
	a.db.Close()
	b := open(conf, media)
	defer b.db.Close()
	if len(b.channels) != 3 || b.channels[0].ID != "C" || b.channels[1].ID != "D" || b.channels[2].ID != "E" {
		t.Error("changed order")
	}
}
func TestAuditRecycle(t *testing.T) {
	for _, missing := range []bool{false, true} {
		media := t.TempDir()
		a := open(t.TempDir(), media)
		p := filepath.Join(media, "Show", ".trash")
		os.Mkdir(filepath.Dir(p), 0755)
		os.WriteFile(p, []byte("media"), 0600)
		fi, _ := os.Stat(p)
		c := Channel{ID: "A", Folder: "Show", Base: media, Videos: []Video{{ID: "v", Status: "Streaming only", StreamOnly: true}}, Bin: []RemovedFile{{ID: "v", File: "video.mp4", Token: ".trash", Revision: revision(fi)}}}
		a.channels = []Channel{c}
		if missing {
			os.Remove(p)
			a.recycle("", "", 100)
			if e := a.change("delete", c, "", false); e != nil {
				t.Error(e)
			}
		} else if e := a.recycle("A", ".trash", 0); e != nil {
			t.Error(e)
		} else if len(a.channels[0].Files) != 1 || a.channels[0].Files[0].Current != "video.mp4" {
			t.Error("restore did not refresh inventory")
		}
		a.db.Close()
	}
}

func TestLibrarySaveRecovery(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	a.storage.Ready = true
	a.channels = []Channel{{ID: "c", Videos: []Video{{ID: "one", Status: "Queued"}, {ID: "two", Status: "Available"}}}}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec("PRAGMA query_only=ON"); err != nil {
		t.Fatal(err)
	}
	if a.claimDownload() != nil || a.saveErr == nil || a.channels[0].Videos[0].Status != "Queued" {
		t.Fatal("failed claim was not rolled back")
	}
	if _, err := a.db.Exec("PRAGMA query_only=OFF"); err != nil {
		t.Fatal(err)
	}
	a.retrySave = time.Time{}
	if a.claimDownload() == nil || a.saveErr != nil {
		t.Fatal("did not resume after recovery")
	}
	if _, err := a.db.Exec(`CREATE TRIGGER keep_episode BEFORE UPDATE ON episodes WHEN OLD.id='two' BEGIN SELECT RAISE(ABORT,'unchanged row updated'); END;
 CREATE TRIGGER keep_row BEFORE DELETE ON episodes WHEN OLD.id='two' BEGIN SELECT RAISE(ABORT,'unchanged row deleted'); END;`); err != nil {
		t.Fatal(err)
	}
	a.channels[0].Videos[0].Title = "Edited"
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
}

type lockWriter struct {
	*httptest.ResponseRecorder
	app *App
	t   *testing.T
}

func (w lockWriter) Write(b []byte) (int, error) {
	if !w.app.TryLock() {
		w.t.Fatal("library lock held while writing to network")
	}
	w.app.Unlock()
	return w.ResponseRecorder.Write(b)
}
func TestLibraryPolling(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.db.Close()
	a.channels = []Channel{{ID: "c", Videos: []Video{{ID: "one", Status: "Downloading"}}}}
	if err := a.save(); err != nil {
		t.Fatal(err)
	}
	for _, since := range []string{"", a.libraryVersion} {
		w := lockWriter{httptest.NewRecorder(), a, t}
		a.serveLibrary(w, httptest.NewRequest("GET", "/api/library?since="+since, nil))
		var result struct {
			Library []Channel
			Jobs    []liveJob
		}
		if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil || len(result.Jobs) != 1 || (since == "") != (len(result.Library) == 1) {
			t.Fatal(w.Body.String(), e)
		}
	}
}
func TestForgetMissing(t *testing.T) {
	media := t.TempDir()
	a := open(t.TempDir(), media)
	defer a.db.Close()
	c := Channel{ID: "c", Base: media, Folder: "Show", Bin: []RemovedFile{{Token: ".trash", File: "file.mp4"}}}
	a.channels = []Channel{c}
	path := filepath.Join(media, "Show", ".trash")
	if e := os.Mkdir(filepath.Dir(path), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, []byte("existing"), 0600); e != nil {
		t.Fatal(e)
	}
	if a.forgetMissing("c", ".trash") == nil {
		t.Fatal("forgot existing file")
	}
	if e := os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e := a.forgetMissing("c", ".trash"); e != nil || len(a.channels[0].Bin) != 0 {
		t.Fatal(e)
	}
}
