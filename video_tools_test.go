package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestToolInstallation(t *testing.T) {
	for _, tool := range dsmTools {
		if tool.name == "svtplay-dl" {
			continue
		}
		t.Run(tool.name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, tool.name)
			content := []byte("sample binary")
			payload := content
			if tool.name == "deno" {
				var buf bytes.Buffer
				writer := zip.NewWriter(&buf)
				f, err := writer.Create("deno")
				if err != nil {
					t.Fatal(err)
				}
				if _, err = f.Write(content); err != nil {
					t.Fatal(err)
				}
				if err = writer.Close(); err != nil {
					t.Fatal(err)
				}
				payload = buf.Bytes()
			}
			digest := sha256.Sum256(payload)
			client := &http.Client{Transport: releaseTransport(func(r *http.Request) (*http.Response, error) {
				data := payload
				switch r.URL.String() {
				case "https://api.github.com/repos/" + tool.repo + "/releases/latest":
					data = []byte(fmt.Sprintf(`{"tag_name":"v1.2.3","assets":[{"name":"%s","digest":"sha256:%x"}]}`, tool.asset, digest))
				case "https://github.com/" + tool.repo + "/releases/download/v1.2.3/" + tool.asset:
				default:
					t.Fatal(r.URL)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(data))}, nil
			})}
			verify := func(p string) error {
				data, err := os.ReadFile(p)
				if err != nil {
					return err
				}
				if !bytes.Equal(data, content) {
					t.Fatal("unexpected executable")
				}
				return nil
			}
			if err := tool.install(t.Context(), client, dir, verify); err != nil {
				t.Fatal(err)
			}
			payload = []byte("corrupted")
			if err := tool.install(t.Context(), client, dir, func(string) error { t.Fatal("unverified tool reached probe"); return nil }); err == nil {
				t.Fatal("accepted invalid digest")
			}
			if err := verify(target); err != nil {
				t.Fatal(err)
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != 1 {
				t.Fatal("temporary files left behind", files)
			}
		})
	}
}
func TestVideoToolCache(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "tools"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tool := range dsmTools {
		if err := os.WriteFile(filepath.Join(dir, "tools", tool.name), []byte("#!/bin/sh\necho 1.0.0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	startVideoTools(dir)
	deadline := time.Now().Add(5 * time.Second)
	for videoToolError("YouTube") != nil || videoToolError("SVT Play") != nil {
		if time.Now().After(deadline) {
			t.Fatal("cached tools unavailable")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
func TestToolSizeLimit(t *testing.T) {
	dir := t.TempDir()
	if _, err := stageTool(dir, strings.NewReader("too large"), 3); err == nil {
		t.Fatal("accepted oversized download")
	}
}

func TestSVTLauncher(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "svt-env", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "python"), []byte("#!/bin/sh\n[ \"$4\" = --version ] && echo 'svtplay-dl 4.223'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := publishSVT(dir, probeVideoTool); err != nil {
		t.Fatal(err)
	}
	if _, err := probeTool(filepath.Join(dir, "svtplay-dl"), ""); err != nil {
		t.Fatal(err)
	}
}
func TestIndependentToolReadiness(t *testing.T) {
	pendingTools.Store("svtplay-dl", "Installing")
	defer pendingTools.Delete("svtplay-dl")
	if videoToolError("SVT Play") == nil || videoToolError("YouTube") != nil {
		t.Fatal("SVT installation should only block SVT")
	}
	pendingTools.Store("deno", "Installing")
	defer pendingTools.Delete("deno")
	if videoToolError("YouTube") == nil || videoToolError("TV4 Play") != nil {
		t.Fatal("Deno installation should only block YouTube")
	}
}
