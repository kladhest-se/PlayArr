package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Only inspect an already downloaded video when the owner enabled upgrade notices.
func (a *App) upgrades() (string, error) {
	type candidate struct {
		channel string
		v       Video
		p       Profile
	}
	var list []candidate
	a.Lock()
	for _, c := range a.channels {
		if a.sys.Pref.Disabled[serviceName(c)] {
			continue
		}
		p := a.sys.Pref.profile(c.Profile)
		if (!p.Notify && !p.AutoUpgrade) || p.Container == "audio" {
			continue
		}
		for _, v := range c.Videos {
			if !a.sys.Pref.Sources[videoSource(c, v)].NoUpgrades && !a.sys.Pref.Disabled[videoSource(c, v)] && v.Status == "Downloaded" && v.Height > 0 && (p.Max == 0 || v.Height < p.Max) {
				list = append(list, candidate{c.ID, v, p})
			}
		}
	}
	a.Unlock()
	n, failed := 0, 0
	for _, x := range list {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		link, e := a.playback(ctx, x.v)
		if e != nil {
			cancel()
			failed++
			continue
		}
		args := append([]string{"--ignore-config", "--no-playlist", "--simulate", "--dump-single-json"}, x.p.args()...)
		args = append(args, publicArgs(link)...)
		data, e := toolOutput(ctx, videoLimit(x.v), append(args, "--", link)...)
		cancel()
		var meta struct{ Height int }
		if e != nil || json.Unmarshal(data, &meta) != nil {
			failed++
			continue
		}
		if meta.Height-x.v.Height < max(1, x.p.Improvement) || (meta.Height <= x.v.Upgrade && !x.p.AutoUpgrade) {
			continue
		}
		a.Lock()
		for i := range a.channels {
			c := &a.channels[i]
			if c.ID != x.channel {
				continue
			}
			for j := range c.Videos {
				v := &c.Videos[j]
				if v.ID == x.v.ID && v.Status == "Downloaded" && v.Height == x.v.Height {
					v.Upgrade = meta.Height
					if x.p.AutoUpgrade && a.sys.Pref.automatic(*c, *v) && !v.Skipped && v.LocalPath != "" && v.LocalRevision == x.v.LocalRevision && a.sys.Pref.profile(c.Profile) == x.p {
						v.Status = "Queued"
						v.Replacing = true
						v.Progress = 0
						v.Error = ""
					}
					n++
					a.event("Quality", "Info", fmt.Sprintf("%s · %s · %dp available", c.Title, v.Title, v.Upgrade))
					if err := a.save(); err != nil {
						a.Unlock()
						return "", err
					}
				}
			}
		}
		a.Unlock()
	}
	if failed > 0 {
		return "", fmt.Errorf("%d upgrades available · %d checks failed", n, failed)
	}
	return fmt.Sprintf("%d new upgrade notices", n), nil
}

func externalSubs(root *os.Root, folder, name, tmp, original string, files []os.DirEntry, options ...Preferences) error {
	prefix := strings.TrimSuffix(original, filepath.Ext(original)) + "."
	target := strings.TrimSuffix(name, filepath.Ext(name)) + "."
	subtitle := regexp.MustCompile("(?i)^([a-z0-9_-]+[.])*(srt|vtt|ass|ttml)$")
	for _, f := range files {
		if !f.Type().IsRegular() || !strings.HasPrefix(f.Name(), prefix) {
			continue
		}
		suffix := strings.TrimPrefix(f.Name(), prefix)
		if !subtitle.MatchString(suffix) {
			continue
		}
		suffix = strings.ToLower(suffix)
		if !strings.Contains(suffix, ".") {
			suffix = "und." + suffix
		}
		suffix = strings.ReplaceAll(suffix, "-caption.", ".sdh.")
		if len(options) > 0 && options[0].DownloadSubtitles != nil {
			if langs := options[0].SubtitleLanguages; langs != "" {
				lang, _, _ := strings.Cut(suffix, ".")
				if !strings.Contains(","+strings.ToLower(langs)+",", ","+lang+",") {
					continue
				}
			}
			if !*options[0].DownloadSubtitles {
				continue
			}
		}
		b, e := os.ReadFile(filepath.Join(tmp, f.Name()))
		if e != nil {
			return e
		}
		out, e := root.OpenFile(filepath.Join(folder, target+suffix), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if errors.Is(e, os.ErrExist) {
			continue
		}
		if e != nil {
			return e
		}
		_, e = out.Write(b)
		if e == nil && len(options) > 0 {
			e = options[0].setMediaMode(out)
		}
		ce := out.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
	}
	return nil
}
