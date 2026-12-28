package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Only accept provider pages. Never pass arbitrary URLs or generic extractors
// to the downloader, including links returned by a collection.
type publicSource struct {
	name, host, extractor string
	path                  *regexp.Regexp
	creator               bool
}

var publicSources = []publicSource{
	{"NRK TV", "tv.nrk.no", "NRK.*", regexp.MustCompile("^(serie|program)/[a-zA-Z0-9._/-]+$"), false},
	{"DRTV", "www.dr.dk", "DRTV.*", regexp.MustCompile("^drtv/(se|episode|program|serie|saeson)/[a-zA-Z0-9_-]+$"), false},
	{"Yle Areena", "areena.yle.fi", "YleAreena", regexp.MustCompile("^[0-9]+-[0-9]+$"), false},
	{"Vimeo", "vimeo.com", "Vimeo.*", regexp.MustCompile("^([0-9]+|channels/[A-Za-z0-9_-]+(/[0-9]+)?|[A-Za-z0-9_-]+(/videos)?)$"), true},
	{"Twitch", "www.twitch.tv", "Twitch.*", regexp.MustCompile("^(videos/[0-9]+|collections/[A-Za-z0-9_-]+|[A-Za-z0-9_]+/(videos|clips|clip/[A-Za-z0-9_-]+))$"), true},
}

func publicPage(raw string) (publicSource, string) {
	if raw == "" {
		return publicSource{}, ""
	}
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Scheme != "https" || u.User != nil || u.RawPath != "" || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "//") {
		return publicSource{}, ""
	}
	host := strings.ToLower(u.Host)
	path := strings.Trim(u.Path, "/")
	for _, s := range publicSources {
		if host == "player.vimeo.com" && s.name == "Vimeo" && strings.HasPrefix(path, "video/") && safeID.MatchString(strings.TrimPrefix(path, "video/")) {
			return s, "https://" + host + "/" + path
		}
		if host == "clips.twitch.tv" && s.name == "Twitch" && safeID.MatchString(path) {
			return s, "https://" + host + "/" + path
		}
		if host != s.host && host != strings.TrimPrefix(s.host, "www.") && !(host == "www.vimeo.com" && s.name == "Vimeo") {
			continue
		}
		if s.name == "Twitch" && !strings.Contains(path, "/") {
			path += "/videos"
		}
		if s.path.MatchString(path) {
			return s, "https://" + s.host + "/" + path
		}
	}
	return publicSource{}, ""
}
func (s publicSource) flags() []string {
	return []string{"--no-geo-bypass", "--use-extractors", s.extractor}
}
func publicArgs(raw string) []string {
	if s, page := publicPage(raw); page != "" {
		return append(s.flags(), "--playlist-end", "1", "--match-filter", "!is_live & !is_upcoming & !has_drm & availability=?public & vcodec!=?none")
	}
	return nil
}

type publicEntry struct {
	IsLive                                                       bool `json:"is_live"`
	ID, Title, URL, Thumbnail, Description, Availability, Vcodec string
	Webpage                                                      string `json:"webpage_url"`
	IE                                                           string `json:"ie_key"`
	Season                                                       int    `json:"season_number"`
	Episode                                                      int    `json:"episode_number"`
	Date                                                         string `json:"upload_date"`
	Live                                                         string `json:"live_status"`
	DRM                                                          any    `json:"has_drm"`
	Duration                                                     float64
	Entries                                                      []publicEntry
}

func (s publicSource) lookup(ctx context.Context, page string) (publicEntry, error) {
	var d publicEntry
	var sig rateSignal
	l := limits[s.name]
	args := append([]string{"--ignore-config", "--simulate", "--flat-playlist", "-J"}, s.flags()...)
	cmd, e := pacedTool(ctx, l, &sig, append(args, "--", page)...)
	if e != nil {
		return d, e
	}
	b, e := cmd.Output()
	if sig.limited {
		l.response(429, "")
		return d, cooling
	}
	if e != nil || json.Unmarshal(b, &d) != nil {
		reason := "No public video found. Check the link and availability."
		msg := strings.ToLower(sig.tail)
		switch {
		case ctx.Err() != nil:
			return d, ctx.Err()
		case strings.Contains(msg, "drm"):
			reason = "DRM-protected media is unsupported."
		case strings.Contains(msg, "country") || strings.Contains(msg, "geo-restrict"):
			reason = "This video is region restricted."
		case strings.Contains(msg, "login") || strings.Contains(msg, "logged") || strings.Contains(msg, "sign in"):
			reason = "This link requires sign-in. Only anonymous access is supported."
		}
		return d, fmt.Errorf("%s: %s", s.name, reason)
	}
	return d, nil
}

func (s publicSource) catalogue(ctx context.Context, page, kind string, single bool) (Channel, error) {
	if s.creator {
		kind = "Creators"
	} else if kind != "Movies" {
		kind = "TV Shows"
	}
	c := Channel{Source: page, Kind: kind, Single: single}
	root, e := s.lookup(ctx, page)
	if e != nil {
		return c, e
	}
	c.Title, c.Art, c.Overview = root.Title, root.Thumbnail, root.Description
	if root.Entries != nil && (single || kind == "Movies") {
		return c, errors.New("Choose an individual video for this download")
	}
	seen := map[string]bool{}
	var add func(publicEntry, string, int) error
	add = func(x publicEntry, link string, depth int) error {
		if depth > 3 || seen[link] {
			return nil
		}
		seen[link] = true
		if x.Entries != nil {
			for _, v := range x.Entries {
				raw := v.URL
				if raw == "" {
					raw = v.Webpage
				}
				if s.name == "NRK TV" && strings.HasPrefix(raw, "nrk:") {
					raw = "https://tv.nrk.no/program/" + strings.TrimPrefix(raw, "nrk:")
				}
				src, target := publicPage(raw)
				if target == "" || src.name != s.name || seen[target] {
					continue
				}
				if v.IE == "NRKTVSeason" || v.IE == "DRTVSeason" {
					next, err := s.lookup(ctx, target)
					if err != nil {
						return err
					}
					v = next
				}
				if err := add(v, target, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		if x.IsLive || x.Vcodec == "none" || x.Live == "is_live" || x.Live == "is_upcoming" || x.Live == "post_live" || x.DRM != nil && x.DRM != false || x.Availability != "" && x.Availability != "public" {
			return nil
		}
		id := x.ID
		if !safeID.MatchString(id) {
			id = key(link)
		}
		if seen[id] {
			return nil
		}
		seen[id] = true
		title := x.Title
		if title == "" {
			title = c.Title + " · " + id
		}
		date, _ := time.Parse("20060102", x.Date)
		v := Video{URL: link, ID: id, Title: title, Summary: x.Description, Thumb: x.Thumbnail, Duration: x.Duration, Season: x.Season, Episode: x.Episode, Status: "Available"}
		if !date.IsZero() {
			v.AirDate = date.Format(time.DateOnly)
		}
		c.Videos = append(c.Videos, v)
		return nil
	}
	if e = add(root, page, 0); e != nil {
		return c, e
	}
	if len(c.Videos) == 0 {
		return c, errors.New("No public on-demand videos found. Audio, live, private and protected items are excluded.")
	}
	if s.name == "NRK TV" && strings.HasPrefix(page, "https://tv.nrk.no/serie/") {
		if err := nrkDetails(ctx, &c); err != nil {
			return c, fmt.Errorf("NRK catalogue: %w", err)
		}
		if single && c.Videos[0].StreamOnly {
			return c, errors.New("NRK restricts this episode to streaming")
		}
	}
	if c.Title == "" {
		c.Title = s.name + " " + key(page)
	}
	return c, nil
}

func init() {
	for _, s := range publicSources {
		limits[s.name] = newLimiter(time.Second)
	}
}
func checkPages() map[string]string {
	pages := map[string]string{"YouTube": "https://www.youtube.com/robots.txt", "SVT Play": svt + "/robots.txt", "TV4 Play": tv4 + "/robots.txt"}
	for _, s := range publicSources {
		pages[s.name] = "https://" + s.host + "/robots.txt"
	}
	return pages
}

// NRK flat series results contain only programme IDs. Join metadata by ID,
// never by list position, since seasons can be incomplete or out of order.
type nrkNode struct {
	PrfID, EpisodeID, ReleaseDateOnDemand string
	SequenceNumber                        int
	DurationInSeconds                     float64
	Titles                                struct{ Title, Subtitle string }
	Image                                 []struct{ URL string }
	UsageRights                           struct{ Offline *bool }
	Embedded                              struct {
		Seasons, Episodes, Instalments []nrkNode
		ExtraMaterial                  *nrkNode
	} `json:"_embedded"`
}

func (n nrkNode) apply(videos map[string]*Video, season int) {
	id := n.PrfID
	if id == "" {
		id = n.EpisodeID
	}
	if v := videos[id]; v != nil {
		if n.Titles.Title != "" {
			v.Title = n.Titles.Title
		}
		v.Summary = n.Titles.Subtitle
		v.Duration = n.DurationInSeconds
		v.Season, v.Episode = season, n.SequenceNumber
		if t, e := time.Parse(time.RFC3339, n.ReleaseDateOnDemand); e == nil {
			v.AirDate = t.Format(time.DateOnly)
		}
		if len(n.Image) > 0 && strings.HasPrefix(n.Image[0].URL, "https://gfx.nrk.no/") {
			v.Thumb = n.Image[0].URL
		}
		if n.UsageRights.Offline != nil {
			v.StreamOnly = !*n.UsageRights.Offline
			if v.StreamOnly {
				v.Status = "Streaming only"
			}
		}
	}
	if extra := n.Embedded.ExtraMaterial; extra != nil {
		extra.apply(videos, 0)
	}
	for _, s := range n.Embedded.Seasons {
		s.apply(videos, s.SequenceNumber)
	}
	for _, x := range n.Embedded.Episodes {
		x.apply(videos, season)
	}
	for _, x := range n.Embedded.Instalments {
		x.apply(videos, season)
	}
}
func nrkDetails(ctx context.Context, c *Channel) error {
	slug, _, _ := strings.Cut(strings.TrimPrefix(c.Source, "https://tv.nrk.no/serie/"), "/")
	if !safeID.MatchString(slug) {
		return badLink
	}
	b, e := request(ctx, "https://psapi.nrk.no/tv/catalog/series/"+slug+"?embeddedInstalmentsPageSize=50", nil, "")
	if e != nil {
		return e
	}
	var n nrkNode
	if e = json.Unmarshal(b, &n); e != nil {
		return e
	}
	videos := map[string]*Video{}
	for i := range c.Videos {
		videos[c.Videos[i].ID] = &c.Videos[i]
	}
	n.apply(videos, 0)
	var details struct{ Sequential, Standard nrkNode }
	if json.Unmarshal(b, &details) == nil {
		for _, info := range []nrkNode{details.Sequential, details.Standard} {
			if info.Titles.Subtitle != "" {
				c.Overview = info.Titles.Subtitle
			}
			if len(info.Image) > 0 && strings.HasPrefix(info.Image[0].URL, "https://gfx.nrk.no/") {
				c.Art = info.Image[0].URL
			}
		}
	}
	return nil
}
