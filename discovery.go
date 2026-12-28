package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"
)

type discoveryHit struct {
	Hit
	Art string `json:",omitempty"`
}

// Sample the cached catalogue without reordering it for other searches.
func dailySelection(s snapshot, service string, day uint64) []Hit {
	var films, editions map[string]bool
	if service == "SVT Play" {
		films, editions = svtFilmTitles(s)
	}
	rng := rand.New(rand.NewPCG(day, 37))
	out := []Hit{}
	seen := map[string]bool{}
	for _, i := range rng.Perm(len(s.items)) {
		h := s.items[i]
		if h.Title == "" || seen[h.URL] {
			continue
		}
		if service == "TV4 Play" && !strings.HasPrefix(h.URL, tv4+"/program/") {
			continue
		}
		if service == "SVT Play" {
			title := s.titles[i]
			if strings.HasPrefix(h.URL, svt+"/video/") || films[title] || editions[title] || films[svtEdition.ReplaceAllString(title, "")] {
				continue
			}
		}
		seen[h.URL] = true
		out = append(out, h)
		if len(out) == 72 {
			break
		}
	}
	return out
}

func discoveryHits(ctx context.Context, service, kind, q string, now time.Time) ([]discoveryHit, error) {
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	q = strings.TrimSpace(q)
	if q != "" && (len(q) < 2 || len(q) > 150) {
		return nil, errors.New("Enter 2–150 characters")
	}
	day := uint64(now.Unix() / 86400)
	var hits []Hit
	var err error
	images := map[string]string{}
	switch service {
	case "YouTube":
		if kind != "Creators" && kind != "Movies" && kind != "Playlists" {
			return nil, badLink
		}
		if q == "" {
			topics := []string{"science", "technology", "travel", "wildlife", "history", "music", "cooking"}
			q = topics[day%uint64(len(topics))]
		}
		if kind == "Movies" {
			service = "YouTube videos"
		}
		if kind == "Playlists" {
			service = "YouTube playlists"
		}
		hits, err = youtubeSearch(ctx, service, q, images)
	case "NRK TV":
		if kind != "TV Shows" {
			return nil, badLink
		}
		if q == "" {
			letters := "ABCDEFGHIKLMNOPRSTUV"
			q = string(letters[day%uint64(len(letters))])
		}
		hits, err = searchNRK(ctx, q)
	case "SVT Play", "TV4 Play":
		if kind != "TV Shows" && kind != "Movies" {
			return nil, badLink
		}
		if service == "SVT Play" && kind == "Movies" {
			service = "SVT Movies"
		}
		if q == "" {
			var snap snapshot
			snap, err = loadCatalogue(ctx, service)
			if err == nil {
				hits = dailySelection(snap, service, day)
			}
		} else {
			hits, err = searchCatalogue(ctx, service, q, kind)
		}
	default:
		return nil, badLink
	}
	if err != nil {
		return nil, err
	}
	out := []discoveryHit{}
	for _, h := range hits {
		if service == "SVT Play" && strings.HasPrefix(h.URL, svt+"/video/") {
			continue
		}
		out = append(out, discoveryHit{Hit: h, Art: images[h.URL]})
	}
	return out, nil
}
