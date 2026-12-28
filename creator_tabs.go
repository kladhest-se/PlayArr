package main

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"time"
)

type Playlist struct{ ID, Title string }

var playlistID = regexp.MustCompile("^[A-Za-z0-9_-]{10,100}$")

func (a *App) creatorTab(ctx context.Context, id, tab string) error {
	bad := errors.New("Channel tab unavailable")
	if !channelID.MatchString(id) || (tab != "streams" && tab != "shorts" && tab != "playlists") || a.prefs().Disabled["YouTube"] {
		return bad
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	raw, e := toolOutput(ctx, limits["YouTube"], "--ignore-config", "--flat-playlist", "--dump-single-json", "https://www.youtube.com/channel/"+id+"/"+tab)
	if e != nil {
		return bad
	}
	return a.mergeTab(id, tab, raw)
}

func (a *App) mergeTab(id, tab string, raw []byte) error {
	var d struct {
		Channel string `json:"channel_id"`
		Entries []struct {
			ID, Title, Availability string
			Live                    string `json:"live_status"`
			Duration                float64
		}
	}
	if json.Unmarshal(raw, &d) != nil || d.Channel != "" && d.Channel != id {
		return errors.New("Unexpected channel")
	}
	a.Lock()
	defer a.Unlock()
	for i := range a.channels {
		c := &a.channels[i]
		if c.ID != id {
			continue
		}
		known := map[string]bool{}
		for _, v := range c.Videos {
			known[v.ID] = true
		}
		if tab == "playlists" {
			c.Playlists = nil
		}
		for _, v := range d.Entries {
			if v.Availability != "" && v.Availability != "public" {
				continue
			}
			if tab == "playlists" {
				if playlistID.MatchString(v.ID) {
					c.Playlists = append(c.Playlists, Playlist{v.ID, v.Title})
				}
				continue
			}
			if known[v.ID] || !videoID.MatchString(v.ID) || v.Live == "is_live" || v.Live == "is_upcoming" {
				continue
			}
			known[v.ID] = true
			c.Videos = append(c.Videos, Video{ID: v.ID, Title: v.Title, Tab: tab, Duration: v.Duration, Status: "Available", Skipped: true})
		}
		return a.save()
	}
	return errors.New("Channel removed")
}
