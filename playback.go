package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (a *App) playbackItem(id, episode string) (string, string, Video) {
	a.Lock()
	defer a.Unlock()
	for _, c := range a.channels {
		if c.ID == id && id != "" {
			for _, v := range c.Videos {
				if v.ID == episode && episode != "" && v.Status == "Downloaded" {
					return c.Base, c.Folder, v
				}
			}
		}
	}
	return "", "", Video{}
}

func (a *App) serveVideo(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	base, folder, v := a.playbackItem(q.Get("id"), q.Get("video"))
	kind := map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm", ".mkv": "video/x-matroska"}[strings.ToLower(filepath.Ext(v.LocalPath))]
	if kind == "" || v.LocalRevision == "" || !filepath.IsLocal(folder) || !filepath.IsLocal(v.LocalPath) {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	dir, err := root.OpenRoot(folder)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer dir.Close()
	f, err := dir.Open(v.LocalPath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || revision(info) != v.LocalRevision {
		f.Close()
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if q.Get("compatible") == "1" {
		a.compatibleVideo(w, r, f, key(filepath.Join(base, folder, v.LocalPath)+"|"+v.LocalRevision))
		return
	}
	defer f.Close()
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}
