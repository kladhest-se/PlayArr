package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
)

func creatorVideoID(u *url.URL) string {
	if u.Scheme != "https" || u.User != nil {
		return ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	var id string
	switch strings.TrimPrefix(strings.ToLower(u.Host), "www.") {
	case "youtu.be":
		if len(parts) == 1 {
			id = parts[0]
		}
	case "youtube.com", "m.youtube.com":
		if len(parts) == 1 && parts[0] == "watch" {
			id = u.Query().Get("v")
		}
		if len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live" || parts[0] == "embed") {
			id = parts[1]
		}
	}
	if videoID.MatchString(id) {
		return id
	}
	return ""
}

func creatorFromVideo(ctx context.Context, id string) (string, error) {
	link := yt + id
	raw, err := request(ctx, "https://www.youtube.com/oembed?format=json&url="+url.QueryEscape(link), nil, "")
	if err == nil {
		var d struct {
			Author string `json:"author_url"`
		}
		if json.Unmarshal(raw, &d) == nil {
			if channel, e := source(d.Author); e == nil {
				return channel, nil
			}
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	raw, err = toolOutput(ctx, limits["YouTube"], "--ignore-config", "--no-playlist", "--skip-download", "--print", "channel_id", "--", link)
	if err == nil && channelID.MatchString(strings.TrimSpace(string(raw))) {
		return strings.TrimSpace(string(raw)), nil
	}
	return "", errors.New("Could not identify the creator of this video. Paste the channel URL or @handle instead.")
}
