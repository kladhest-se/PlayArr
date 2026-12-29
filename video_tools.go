package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

type videoTool struct{ name, repo, asset string }

var dsmTools = []videoTool{
	{name: "svtplay-dl"},
	{"yt-dlp", "yt-dlp/yt-dlp", "yt-dlp_linux"},
	{"deno", "denoland/deno", "deno-x86_64-unknown-linux-gnu.zip"},
}
var pendingTools sync.Map

func videoToolStatus(name string) string {
	state, _ := pendingTools.Load(name)
	status, _ := state.(string)
	return status
}
func videoToolError(provider string) error {
	names := []string{"yt-dlp"}
	if provider == "SVT Play" {
		names = []string{"svtplay-dl"}
	}
	if provider == "YouTube" {
		names = append(names, "deno")
	}
	for _, name := range names {
		if status := videoToolStatus(name); status != "" {
			return fmt.Errorf("%s: %s", name, status)
		}
	}
	return nil
}

// Set the readiness flags before workers can claim any provider downloads.
func startVideoTools(data string) {
	dir := filepath.Join(data, "tools")
	for _, t := range dsmTools {
		pendingTools.Store(t.name, "Checking installation")
		go func() {
			for delay := time.Minute; ; delay = min(delay*2, 30*time.Minute) {
				pendingTools.Store(t.name, "Checking installation")
				target := filepath.Join(dir, t.name)
				if probeVideoTool(target) == nil {
					break
				}
				pendingTools.Store(t.name, "Installing download tool")
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				err := t.install(ctx, toolHTTP, dir, probeVideoTool)
				cancel()
				if err == nil {
					break
				}
				log.Printf("Cannot install %s: %v", t.name, err)
				pendingTools.Store(t.name, fmt.Sprintf("Installation failed. Retry at %s. See service.log.", time.Now().Add(delay).Format("15:04 MST")))
				time.Sleep(delay)
			}
			log.Printf("%s ready", t.name)
			pendingTools.Delete(t.name)
		}()
	}
}

func probeVideoTool(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return errors.New("invalid executable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return fmt.Errorf("version check failed: %w", err)
	}
	if len(output) == 0 {
		return errors.New("empty tool version")
	}
	return nil
}

var toolHTTP = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
	if req.URL.Scheme != "https" || len(via) > 5 {
		return errors.New("unexpected release redirect")
	}
	return nil
}}
var stableToolTag = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){2,3}$`)

func (t videoTool) install(ctx context.Context, client *http.Client, dir string, probe func(string) error) error {
	if t.name == "svtplay-dl" {
		return installSVT(ctx, dir, probe)
	}
	var release struct {
		Tag    string `json:"tag_name"`
		Assets []struct{ Name, Digest string }
	}
	if err := githubRead(client, ctx, t.repo+"/releases/latest", &release); err != nil {
		return err
	}
	if !stableToolTag.MatchString(release.Tag) {
		return errors.New("invalid stable release tag")
	}
	digest := ""
	for _, asset := range release.Assets {
		if asset.Name == t.asset && strings.HasPrefix(asset.Digest, "sha256:") {
			digest = strings.TrimPrefix(asset.Digest, "sha256:")
			break
		}
	}
	if len(digest) != 64 {
		return errors.New("missing release SHA-256")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	url := "https://github.com/" + t.repo + "/releases/download/" + release.Tag + "/" + t.asset
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("cannot reach GitHub release asset")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("release download: %s", res.Status)
	}
	sum := sha256.New()
	file, err := stageTool(dir, io.TeeReader(res.Body, sum), 128<<20)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	if !strings.EqualFold(hex.EncodeToString(sum.Sum(nil)), digest) {
		return errors.New("release checksum mismatch")
	}
	if t.name == "deno" {
		z, err := zip.OpenReader(file)
		if err != nil {
			return err
		}
		defer z.Close()
		src, err := z.Open("deno")
		if err != nil {
			return err
		}
		defer src.Close()
		file, err = stageTool(dir, src, 256<<20)
		if err != nil {
			return err
		}
		defer os.Remove(file)
	}
	if err = os.Chmod(file, 0700); err != nil {
		return err
	}
	if err = probe(file); err != nil {
		return err
	}
	return os.Rename(file, filepath.Join(dir, t.name))
}

// Stage on the destination filesystem so only a verified executable is published.
func stageTool(dir string, src io.Reader, limit int64) (string, error) {
	f, err := os.CreateTemp(dir, ".download-*")
	if err != nil {
		return "", err
	}
	n, err := io.Copy(f, io.LimitReader(src, limit+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if n == 0 || n > limit {
		err = errors.New("invalid tool size")
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// SVT's source package needs Python and native dependencies. Install them
// under DSM package data, without touching system Python or requiring root.
func installSVT(ctx context.Context, dir string, probe func(string) error) error {
	const wheel = "https://files.pythonhosted.org/packages/3a/a9/a83cee9b8cf63e57ce64ba27c77777cc66410e144fd178368f55af1fa18d/uv-0.8.22-py3-none-manylinux_2_17_x86_64.manylinux2014_x86_64.whl"
	b, err := fetchTool(wheel, 32<<20)
	if err != nil {
		return err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != "8efec4ef5acddc35f0867998c44e0b15fc4dace1e4c26d01443871a2fbb04bf6" {
		return errors.New("uv checksum mismatch")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	src, err := z.Open("uv-0.8.22.data/scripts/uv")
	if err != nil {
		return err
	}
	defer src.Close()
	uv, err := stageTool(dir, src, 128<<20)
	if err != nil {
		return err
	}
	defer os.Remove(uv)
	if err = os.Chmod(uv, 0700); err != nil {
		return err
	}
	env := filepath.Join(dir, "svt-env")
	run := func(args ...string) error {
		cmd := exec.CommandContext(ctx, uv, args...)
		cmd.Env = append(os.Environ(), "UV_NO_CONFIG=1", "UV_PYTHON_INSTALL_DIR="+filepath.Join(dir, "python"), "UV_NO_CACHE=1", "UV_NATIVE_TLS=1")
		cmd.Dir = dir
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	if err = run("venv", "--clear", "--managed-python", "--python", "3.11", env); err != nil {
		return fmt.Errorf("install private Python: %w", err)
	}
	if err = run("pip", "install", "--python", filepath.Join(env, "bin", "python"), "svtplay-dl==4.223"); err != nil {
		return fmt.Errorf("install SVT dependencies: %w", err)
	}
	return publishSVT(dir, probe)
}

func publishSVT(dir string, probe func(string) error) error {
	// Keep support for verified updates and rollbacks via PLAYARR_SVT_ZIP.
	const launcher = `#!/bin/sh
exec "${0%/*}/svt-env/bin/python" -I -c '
import os, sys
archive = os.environ.get("PLAYARR_SVT_ZIP")
if archive:
    sys.path.insert(0, archive)
from svtplay_dl import main
sys.exit(main())
' "$@"
`
	path, err := stageTool(dir, strings.NewReader(launcher), 4096)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	if err = os.Chmod(path, 0700); err != nil {
		return err
	}
	if err = probe(path); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(dir, "svtplay-dl"))
}
