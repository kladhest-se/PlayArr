package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBackgroundAdd(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	if err := a.configure(a.storage); err != nil {
		t.Fatal(err)
	}
	// Hold the worker so no provider can finish while the browser waits.
	a.adds.jobs = make(map[string]addResult)
	a.adds.slots = make(chan struct{}, 1)
	a.adds.slots <- struct{}{}
	request := func(action, body string) addResult {
		r := httptest.NewRequest("POST", "/api/"+action, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.command(w, r, action)
		var j addResult
		if json.Unmarshal(w.Body.Bytes(), &j) != nil || action == "add" && w.Code != 202 {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
		return j
	}
	body := `{"Action":"add","Background":true,"Title":"LGR","Query":"LGR","Kind":"Creators","Channel":"LGR","URL":"https://podcasts.apple.com/invalid"}`
	start := time.Now()
	j := request("add", body)
	if j.Done || j.Token == "" || request("add", body).Token != j.Token || time.Since(start) > time.Second {
		t.Fatal(j)
	}
	var row []byte
	if err := a.db.QueryRow("SELECT data FROM shows WHERE id=? AND title='LGR'", j.ID).Scan(&row); err != nil || !strings.Contains(string(row), j.Token) {
		t.Fatal(err, string(row))
	}
	<-a.adds.slots
	for i := 0; i < 200; i++ {
		result := request("add-status", `{"Action":"add-status","Channel":"`+j.Token+`"}`)
		if result.Done {
			if len(a.channels) != 1 || a.channels[0].InitialScan != "failed" {
				t.Fatal("failed item missing")
			}
			if result.Error == "" || result.Token != j.Token {
				t.Fatal(result)
			}
			return
		}
		time.Sleep(time.Millisecond * 10)
	}
	t.Fatal("job did not finish")
}

func TestCreatorBackgroundFuture(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	if err := a.configure(a.storage); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	const script = `#!/bin/sh
echo '{"channel_id":"UC0fDG3byEcMtbOqPMymDNbw","channel":"LGR","entries":[{"id":"abcdefghijk","title":"Old upload"}]}'
`
	if err := os.WriteFile(filepath.Join(bin, "yt-dlp"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.command(w, httptest.NewRequest("POST", "/api/add", strings.NewReader(`{"Background":true,"Title":"LGR","Query":"LGR","Kind":"Creators","Mode":"Future","Channel":"UC0fDG3byEcMtbOqPMymDNbw","URL":"https://www.youtube.com/channel/UC0fDG3byEcMtbOqPMymDNbw"}`)), "add")
	var j addResult
	if w.Code != 202 || json.Unmarshal(w.Body.Bytes(), &j) != nil {
		t.Fatal(w.Body.String())
	}
	for i := 0; i < 500; i++ {
		if r := a.adds.status(j.Token); r.Done {
			if r.Error != "" || len(a.channels) != 1 || a.channels[0].Videos[0].Status != "Available" {
				t.Fatal(r)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("scan timeout")
}

func TestRemovedDuringMetadataScan(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	if err := a.configure(a.storage); err != nil {
		t.Fatal(err)
	}
	c := Channel{ID: "test", Title: "LGR", Folder: "LGR", Kind: "Creators", InitialScan: "pending"}
	if err := a.change("add", c, "", true); err != nil {
		t.Fatal(err)
	}
	if err := a.change("delete", c, "", false); err != nil {
		t.Fatal(err)
	}
	c.InitialScan = ""
	if err := a.changeAtRoot("complete", c, "pending", true, &a.storage); err == nil || len(a.channels) != 0 {
		t.Fatal("removed channel recreated")
	}
}

func TestPendingShowRepair(t *testing.T) {
	for _, state := range []string{"missing", "empty", "occupied", "collision", "custom"} {
		t.Run(state, func(t *testing.T) {
			a := open(t.TempDir(), t.TempDir())
			defer a.root.Close()
			defer a.db.Close()
			if err := a.configure(a.storage); err != nil {
				t.Fatal(err)
			}
			c := Channel{ID: "svt-test", Title: "Svenska nyheter", Kind: "TV Shows", Folder: "Pending " + key("svt-test")}
			c.Base = a.storage.destination(c)
			if state == "custom" {
				c.Folder = "Pending custom"
			}
			if err := os.MkdirAll(c.Base, 0755); err != nil {
				t.Fatal(err)
			}
			src := filepath.Join(c.Base, c.Folder)
			if state != "missing" {
				if err := os.Mkdir(src, 0755); err != nil {
					t.Fatal(err)
				}
			}
			if state == "occupied" {
				if err := os.WriteFile(filepath.Join(src, "episode"), []byte("video"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if state == "collision" {
				if err := os.Mkdir(filepath.Join(c.Base, c.Title), 0755); err != nil {
					t.Fatal(err)
				}
			}
			a.channels = []Channel{c}
			a.repairPendingShows()
			want := c.Folder
			if state == "missing" || state == "empty" {
				want = c.Title
			}
			if a.channels[0].Folder != want {
				t.Fatalf("got %s want %s", a.channels[0].Folder, want)
			}
		})
	}
}
