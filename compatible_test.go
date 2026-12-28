package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestBrowserCopy(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip()
	}
	dir := t.TempDir()
	name := filepath.Join(dir, "sample.mkv")
	if err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240", "-frames:v", "2", "-c:v", "mpeg4", name).Run(); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	path := browserCopy(f, dir)
	if path == "" {
		t.Fatal("conversion failed")
	}
	if out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=codec_name", "-of", "csv=p=0", path).Output(); err != nil || string(out) != "h264\n" {
		t.Fatal(string(out), err)
	}
}

func TestBrowserCopyKeepsAAC(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip()
	}
	dir := t.TempDir()
	name := filepath.Join(dir, "stereo.mkv")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=size=320x240", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "1", "-c:v", "libx264", "-c:a", "aac", "-ac", "2", name).CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	path := browserCopy(f, dir)
	hash := func(file string) string {
		out, err := exec.Command("ffmpeg", "-v", "error", "-i", file, "-map", "0:a:0", "-c:a", "copy", "-f", "hash", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if path == "" || hash(path) != hash(name) {
		t.Fatal("AAC was not preserved")
	}
}
