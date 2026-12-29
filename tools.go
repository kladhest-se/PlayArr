package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type toolInfo struct {
	Previous, Pinned                             bool
	Name, Path, Target, Installed, Latest, Error string
	Checked                                      time.Time
}

var manager struct {
	sync.Mutex
	Busy  bool
	Tools []toolInfo
}
var versionNumber = regexp.MustCompile("^[0-9]+([.][0-9]+)+$")

func newer(v, current string) bool {
	if !versionNumber.MatchString(v) {
		return false
	}
	a, b := strings.Split(v, "."), strings.Split(current, ".")
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		if i < len(a) {
			x, _ = strconv.Atoi(a[i])
		}
		if i < len(b) {
			y, _ = strconv.Atoi(b[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
func diagnostic(raw string) string {
	raw = regexp.MustCompile("(?i)https?://[^[:space:]]+").ReplaceAllString(raw, "[URL]")
	raw = regexp.MustCompile("(?i)(authorization|cookie|bearer|password|token|signature)[^\n\r]*").ReplaceAllString(raw, "[private]")
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	msg := strings.Join(strings.Fields(strings.Join(lines[max(0, len(lines)-3):], " ")), " ")
	return msg[:min(440, len(msg))]
}
func probeTool(path, archive string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	if archive != "" {
		cmd.Env = append(os.Environ(), "PLAYARR_SVT_ZIP="+archive)
	}
	out, e := cmd.CombinedOutput()
	if e != nil {
		return "", fmt.Errorf("%v %s", e, diagnostic(string(out)))
	}
	v := strings.TrimPrefix(strings.TrimSpace(string(out)), "svtplay-dl ")
	if !versionNumber.MatchString(v) {
		return "", errors.New("Unrecognized version")
	}
	return v, nil
}
func fetchTool(url string, limit int64) ([]byte, error) {
	client := http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) > 5 {
			return errors.New("Invalid release redirect")
		}
		return nil
	}}
	res, e := client.Get(url)
	if e != nil {
		return nil, errors.New("Cannot reach release server")
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errors.New(res.Status)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("Release too large")
	}
	return b, e
}
func releaseFor(name string) (string, string, string, error) {
	url := "https://pypi.org/pypi/svtplay-dl/json"
	if name == "yt-dlp" {
		url = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"
	}
	b, e := fetchTool(url, 8<<20)
	if e != nil {
		return "", "", "", e
	}
	var r struct {
		Tag    string `json:"tag_name"`
		Assets []struct{ Name, Digest string }
		Info   struct{ Version string }
		URLs   []struct {
			URL, Filename string
			Digests       struct{ SHA256 string }
		}
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return "", "", "", e
	}
	if name == "yt-dlp" {
		for _, a := range r.Assets {
			if a.Name == "yt-dlp_linux" && versionNumber.MatchString(r.Tag) {
				return r.Tag, "https://github.com/yt-dlp/yt-dlp/releases/download/" + r.Tag + "/yt-dlp_linux", strings.TrimPrefix(a.Digest, "sha256:"), nil
			}
		}
	} else {
		for _, f := range r.URLs {
			if strings.HasPrefix(f.URL, "https://files.pythonhosted.org/") && strings.HasSuffix(f.Filename, ".tar.gz") && versionNumber.MatchString(r.Info.Version) {
				return r.Info.Version, f.URL, f.Digests.SHA256, nil
			}
		}
	}
	return "", "", "", errors.New("No compatible stable release")
}

// Load only the Python package using the SPK's bundled interpreter and dependencies.
func svtZip(b []byte, w io.Writer) error {
	gz, e := gzip.NewReader(bytes.NewReader(b))
	if e != nil {
		return e
	}
	defer gz.Close()
	tr := tar.NewReader(io.LimitReader(gz, 32<<20))
	z := zip.NewWriter(w)
	for {
		h, e := tr.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		_, p, ok := strings.Cut(h.Name, "/lib/")
		if !ok || h.Typeflag != tar.TypeReg || !strings.HasPrefix(p, "svtplay_dl/") || !filepath.IsLocal(p) || strings.Contains(p, "..") || !strings.HasSuffix(p, ".py") {
			continue
		}
		dst, e := z.Create(p)
		if e != nil {
			return e
		}
		if _, e = io.Copy(dst, tr); e != nil {
			return e
		}
	}
	return z.Close()
}
func installTool(t toolInfo, url, sum string) error {
	b, e := fetchTool(url, 100<<20)
	if e != nil {
		return e
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != sum {
		return errors.New("Release checksum mismatch")
	}
	f, e := os.CreateTemp(filepath.Dir(t.Target), ".candidate-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	path, archive := f.Name(), ""
	if t.Name == "svtplay-dl" {
		path, archive = t.Path, f.Name()
		e = svtZip(b, f)
	} else {
		if e = f.Chmod(0700); e == nil {
			_, e = f.Write(b)
		}
	}
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	v, e := probeTool(path, archive)
	if e != nil {
		return e
	}
	if v != t.Latest {
		return errors.New("Candidate version check failed")
	}
	if fi, err := os.Lstat(t.Target); err == nil {
		if !fi.Mode().IsRegular() {
			return errors.New("Unexpected tool location")
		}
		backup := f.Name() + ".previous"
		if err = os.Link(t.Target, backup); err != nil {
			return err
		}
		defer os.Remove(backup)
		if err = os.Rename(backup, t.Target+".previous"); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.Rename(f.Name(), t.Target)
}
func (a *App) checkTools(apply string) {
	manager.Lock()
	if manager.Busy {
		manager.Unlock()
		return
	}
	manager.Busy = true
	manager.Unlock()
	go func() {
		var results []toolInfo
		for _, name := range []string{"svtplay-dl", "yt-dlp"} {
			t := toolInfo{Name: name, Checked: time.Now()}
			if status := videoToolStatus(name); status != "" {
				t.Error = status
				results = append(results, t)
				continue
			}
			t.Path, _ = exec.LookPath(name)
			t.Target = filepath.Join(os.Getenv("PLAYARR_CONFIG"), "tools", name)
			if name == "svtplay-dl" {
				t.Target += ".zip"
			}
			var err error
			t.Installed, err = probeTool(name, "")
			if apply == "restore:"+name && os.Getenv("PLAYARR_DSM") == "1" {
				previous := t.Target + ".previous"
				path, archive := previous, ""
				if name == "svtplay-dl" {
					path, archive = t.Path, previous
				}
				var restored string
				info, problem := os.Lstat(previous)
				if problem == nil && !info.Mode().IsRegular() {
					problem = errors.New("Invalid rollback file")
				}
				if problem == nil {
					restored, problem = probeTool(path, archive)
				}
				if problem == nil {
					problem = os.WriteFile(t.Target+".hold", []byte(restored), 0600)
				}
				if problem == nil {
					problem = os.Rename(previous, t.Target)
				}
				if problem == nil {
					a.event("Tools", "Info", "Restored "+name+" "+restored)
					t.Installed = restored
					err = nil
				} else {
					err = problem
				}
			}
			if apply == name {
				os.Remove(t.Target + ".hold")
			}
			_, holdErr := os.Stat(t.Target + ".hold")
			t.Pinned = holdErr == nil
			latest, url, sum, e := releaseFor(name)
			t.Latest = latest
			if err != nil {
				t.Error = err.Error()
			}
			if e == nil && !t.Pinned && (apply == "all" || apply == name) && newer(latest, t.Installed) && os.Getenv("PLAYARR_DSM") == "1" {
				if e = installTool(t, url, sum); e == nil {
					t.Installed = latest
					t.Error = ""
					t.Path, _ = exec.LookPath(name)
					a.event("Tools", "Info", "Updated "+name+" "+latest)
				}
			}
			if e != nil {
				t.Error = strings.TrimSpace(t.Error + " " + e.Error())
			}
			if t.Error != "" {
				a.event("Tools", "Error", name+" · "+t.Error)
			}
			if f, err := os.Lstat(t.Target + ".previous"); err == nil && f.Mode().IsRegular() {
				t.Previous = true
			}
			results = append(results, t)
		}
		manager.Lock()
		manager.Tools = results
		manager.Busy = false
		manager.Unlock()
	}()
}
func (a *App) toolsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" && r.Header.Get("X-PlayArr") == "1" {
		var q struct{ Update string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&q) != nil {
			http.Error(w, "Invalid request", 400)
			return
		}
		a.checkTools(q.Update)
	} else if r.Method != "GET" {
		http.Error(w, "Invalid request", 400)
		return
	}
	manager.Lock()
	defer manager.Unlock()
	json.NewEncoder(w).Encode(&manager)
}
