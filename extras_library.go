package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func tokenExpiration(token string) int64 {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var payload struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(data, &payload) != nil || payload.Exp <= 0 || payload.Exp > 253402300799 {
		return 0
	}
	return payload.Exp
}

func (a *App) serviceHistory() map[string]any {
	result := map[string]any{}
	rows, e := a.db.Query("SELECT component,COUNT(*),SUM(level='Info'),MAX(CASE WHEN level='Info' THEN stamp ELSE 0 END) FROM events WHERE component LIKE 'Check %' GROUP BY component")
	if e != nil {
		return result
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var total, ok, last int64
		if rows.Scan(&name, &total, &ok, &last) == nil {
			result[strings.TrimPrefix(name, "Check ")] = map[string]int64{"Count": total, "OK": ok, "Last": last}
		}
	}
	return result
}
func (p Preferences) setCooldown() {
	for name, l := range limits {
		l.mu.Lock()
		l.cooldown = time.Duration(p.Sources[name].Cooldown) * time.Minute
		l.mu.Unlock()
	}
}

var autoSeason = regexp.MustCompile("^Season [0-9]{1,4}$")

func cleanEmptySeasons(root *os.Root, c *Channel) {
	if c.Kind != "TV Shows" || c.Imported {
		return
	}
	dir, e := root.OpenRoot(c.Folder)
	if e != nil {
		return
	}
	defer dir.Close()
	d, e := dir.Open(".")
	if e != nil {
		return
	}
	defer d.Close()
	entries, _ := d.ReadDir(-1)
	for _, entry := range entries {
		if entry.IsDir() && autoSeason.MatchString(entry.Name()) {
			sub, e := dir.Open(entry.Name())
			if e != nil {
				continue
			}
			children, err := sub.ReadDir(-1)
			sub.Close()
			if err == nil && len(children) == 0 {
				dir.Remove(entry.Name())
			}
		}
	}
}

func saveArt(ctx context.Context, root *os.Root, path, link string, p Preferences) {
	u, e := url.Parse(link)
	if e != nil || u.Scheme != "https" || u.User != nil {
		return
	}
	switch u.Host {
	case "static.tvmaze.com", "www.svtstatic.se", "imageproxy.a2d.tv", "m.media-amazon.com", "i.ytimg.com", "yt3.googleusercontent.com", "yt3.ggpht.com":
	default:
		return
	}
	if _, e = root.Lstat(path + ".jpg"); e == nil {
		return
	}
	if _, e = root.Lstat(path + ".png"); e == nil {
		return
	}
	b, e := request(ctx, link, nil, "")
	if e != nil || len(b) >= 16<<20 {
		return
	}
	ext := map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}[http.DetectContentType(b)]
	if ext == "" {
		return
	}
	dest, e := root.OpenFile(path+ext, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return
	}
	_, e = dest.Write(b)
	p.setMediaMode(dest)
	dest.Close()
	if e != nil {
		root.Remove(path + ext)
	}
}
func libraryArt(ctx context.Context, root *os.Root, c Channel, v Video, p Preferences) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	art := c.Art
	if c.Details != nil && c.Details.Image.Medium != "" {
		art = c.Details.Image.Medium
	}
	saveArt(ctx, root, filepath.Join(c.Folder, "poster"), art, p)
	thumb := v.Thumb
	if thumb == "" && videoID.MatchString(v.ID) && v.URL == "" {
		thumb = "https://i.ytimg.com/vi/" + v.ID + "/hqdefault.jpg"
	}
	if v.LocalPath != "" && c.Kind != "Movies" {
		saveArt(ctx, root, filepath.Join(c.Folder, strings.TrimSuffix(v.LocalPath, filepath.Ext(v.LocalPath))+"-thumb"), thumb, p)
	}
}
