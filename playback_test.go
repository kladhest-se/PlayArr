package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestLocalVideoRange(t *testing.T) {
	base := t.TempDir()
	name := filepath.Join(base, "sample.mp4")
	if err := os.WriteFile(name, []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	a := App{channels: []Channel{{ID: "c", Base: base, Folder: ".", Videos: []Video{{ID: "v", Status: "Downloaded", LocalPath: "sample.mp4", LocalRevision: revision(fi)}}}}}
	check := func(code int) {
		r := httptest.NewRequest("GET", "/api/play?id=c&video=v", nil)
		r.Header.Set("Range", "bytes=1-3")
		w := httptest.NewRecorder()
		a.serveVideo(w, r)
		if w.Code != code || code == 206 && w.Body.String() != "bcd" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	check(206)
	a.channels[0].Videos[0].LocalPath = "../sample.mp4"
	check(404)
	a.channels[0].Videos[0].LocalPath = "sample.mp4"
	a.channels[0].Videos[0].LocalRevision = "old"
	check(404)
}
