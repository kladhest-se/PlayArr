package main

import (
	"os"
	"slices"
	"strconv"
	"testing"
)

func TestSVTCounters(t *testing.T) {
	var got []float64
	s := svtCounter{report: func(n float64) { got = append(got, n) }}
	for _, part := range []string{"INFO: video\r[01", "0/100][==] ETA: 0:34\r[050/100][", "==]\r[100/100][====]\r[1/0]["} {
		s.Write([]byte(part))
	}
	if !slices.Equal(got, []float64{10, 50, 99}) {
		t.Fatal(got)
	}
}
func TestMediaMode(t *testing.T) {
	d := t.TempDir()
	f, e := os.CreateTemp(d, "video")
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	p := Preferences{FolderMode: "775", MediaGroup: strconv.Itoa(os.Getgid())}
	check := func(f *os.File, want os.FileMode) {
		t.Helper()
		if e := p.setMediaMode(f); e != nil {
			t.Fatal(e)
		}
		info, e := f.Stat()
		if e != nil || info.Mode().Perm() != want {
			t.Fatal(info, e)
		}
	}
	check(f, 0600)
	p.SetPermissions = true
	check(f, 0664)
	dir, e := os.Open(d)
	if e != nil {
		t.Fatal(e)
	}
	defer dir.Close()
	check(dir, 0775)
	if e = os.Link(f.Name(), d+"/other"); e != nil {
		t.Fatal(e)
	}
	if p.setMediaMode(f) == nil {
		t.Fatal("hard link accepted")
	}
	for _, bad := range []string{"7777", "799", "600", ""} {
		p.FolderMode = bad
		if _, _, e := p.mediaMode(); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestSVTLiveProgress(t *testing.T) {
	bin := t.TempDir()
	ready := bin + "/observed"
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	t.Setenv("OBSERVED", ready)
	script := `#!/bin/sh
printf '\r[025/100][===.....] ETA: 0:30' >&2
i=0
while [ ! -f "$OBSERVED" ]; do
 i=$((i+1))
 [ "$i" -lt 100 ] || exit 1
 sleep 0.02
done
printf video > 'episode [vid].mp4'
`
	if e := os.WriteFile(bin+"/svtplay-dl", []byte(script), 0755); e != nil {
		t.Fatal(e)
	}
	base := t.TempDir()
	a := open(t.TempDir(), base)
	defer a.db.Close()
	a.sys.Pref.Reserve = 0
	a.sys.Pref.SetPermissions = true
	a.sys.Pref.FolderMode = "750"
	if e := os.Mkdir(base+"/show", 0755); e != nil {
		t.Fatal(e)
	}
	v := Video{ID: "vid", URL: svt + "/video/vid", Title: "Test"}
	err := a.download(t.TempDir(), Channel{Base: base, Folder: "show", Title: "Show", Kind: "TV Shows", Source: svt + "/show"}, &v, func(n float64) {
		if n == 25 {
			if e := os.WriteFile(ready, nil, 0600); e != nil {
				t.Error(e)
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	fi, e := os.Stat(base + "/show/" + v.LocalPath)
	if e != nil || fi.Mode().Perm() != 0640 {
		t.Fatal(fi, e)
	}
}
