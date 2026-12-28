package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"

	"regexp"
	"strings"
	"sync"
	"time"
)

const svt = "https://www.svtplay.se"
const tv4 = "https://www.tv4play.se"
const yt = "https://www.youtube.com/watch?v="

var regexpProgramPath = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,250}$`)
var safeID = regexp.MustCompile("^[A-Za-z0-9_-]{1,90}$")
var noEpisodes = errors.New("No available videos found. Try a direct episode link.")
var badLink = errors.New("Enter a supported HTTPS video, show or creator link")

type Hit struct{ Title, URL string }

var catalogue sync.Map

type snapshot struct {
	at     time.Time
	items  []Hit
	titles []string
}

func request(ctx context.Context, link string, payload any, token string) ([]byte, error) {
	var body io.Reader
	method := "GET"
	if payload != nil {
		buf, _ := json.Marshal(payload)
		body = strings.NewReader(string(buf))
		method = "POST"
	}
	r, e := http.NewRequestWithContext(ctx, method, link, body)
	if e != nil {
		return nil, e
	}
	if r.URL.Host == "psapi.nrk.no" {
		r.Header.Set("Accept", "application/vnd.nrk.psapi+json; version=9; player=tv-player; device=player-core")
	}
	if payload != nil {
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Client-Name", "tv4-web")
		r.Header.Set("Client-Version", "5.4.0")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	limit := limits[providerName(r.URL.Hostname())]
	if limit != nil {
		if err := limit.start(ctx); err != nil {
			return nil, err
		}
		defer limit.finish()
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if len(via) > 4 || next.URL.Scheme != "https" || next.URL.Host != r.URL.Host {
			return badLink
		}
		if limit != nil {
			return limit.space(next.Context())
		}
		return nil
	}}
	res, e := client.Do(r)
	if e == nil && method == "GET" && r.URL.Hostname() == "api.tvmaze.com" && (res.StatusCode == 502 || res.StatusCode == 503 || res.StatusCode == 504) && res.Header.Get("Retry-After") == "" {
		res.Body.Close()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(750 * time.Millisecond):
		}
		res, e = client.Do(r.Clone(ctx))
	}
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if limit != nil {
		limit.response(res.StatusCode, res.Header.Get("Retry-After"))
		if time.Now().Before(limit.paused()) && res.StatusCode != 200 {
			return nil, cooling
		}
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Provider returned HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 16<<20))
}
func words(s string) string {
	return strings.Join(strings.FieldsFunc(strings.NewReplacer("å", "a", "ä", "a", "ö", "o", "é", "e").Replace(strings.ToLower(s)), func(c rune) bool { return c == '-' || c == ' ' || c == ':' || c == '_' }), " ")
}

var fetching = map[string]chan struct{}{"SVT Movies": make(chan struct{}, 1), "SVT Play": make(chan struct{}, 1), "TV4 Play": make(chan struct{}, 1)}

func search(ctx context.Context, service, q string) ([]Hit, error) {
	return searchCatalogue(ctx, service, q, "")
}

// SVT disambiguates alternate editions with a numeric suffix or "langfilmen".
// Match whole titles only, keeping separately numbered sequels distinct.
var svtEdition = regexp.MustCompile(" (langfilmen|[12])$")

func svtFilmTitles(s snapshot) (map[string]bool, map[string]bool) {
	editions := make(map[string]bool)
	films := make(map[string]bool)
	for i, hit := range s.items {
		if strings.HasPrefix(hit.URL, svt+"/video/") {
			films[s.titles[i]] = true
			editions[svtEdition.ReplaceAllString(s.titles[i], "")] = true
		}
	}
	return films, editions
}

func searchCatalogue(ctx context.Context, service, q, kind string) ([]Hit, error) {
	q = strings.TrimSpace(q)
	out := []Hit{}
	if len(q) < 2 || len(q) > 150 {
		return nil, errors.New("Enter 2–150 characters")
	}
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	if service == "NRK TV" {
		return searchNRK(ctx, q)
	}
	if service == "YouTube" || service == "YouTube videos" {
		return youtubeSearch(ctx, service, q, nil)
	}
	snap, err := loadCatalogue(ctx, service)
	if err != nil {
		return nil, err
	}
	needle := words(q)
	if needle == "" {
		return out, nil
	}
	var films, editions map[string]bool
	if service == "SVT Play" && kind == "TV Shows" {
		films, editions = svtFilmTitles(snap)
	}
	var partial []Hit
	for i, title := range snap.titles {
		if films != nil && (films[title] || editions[title] || films[svtEdition.ReplaceAllString(title, "")]) {
			continue
		}
		if title == needle {
			out = append(out, snap.items[i])
			if len(out) == 40 {
				break
			}
		} else if len(partial) < 40 && strings.Contains(" "+title+" ", " "+needle+" ") {
			partial = append(partial, snap.items[i])
		}
	}
	out = append(out, partial...)
	if len(out) > 40 {
		out = out[:40]
	}
	return out, nil
}
func key(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:20] }

var ogImage = regexp.MustCompile(`property="og:image" content="(https://(?:www.svtstatic.se|imageproxy.a2d.tv)/[^"]+)"`)

func artwork(b []byte) string {
	if m := ogImage.FindSubmatch(b); len(m) > 1 {
		u, e := url.Parse(html.UnescapeString(string(m[1])))
		if e == nil && (u.Host == "www.svtstatic.se" || u.Host == "imageproxy.a2d.tv") && !strings.ContainsAny(u.String(), "'()\\") {
			return u.String()
		}
	}
	return ""
}
func provider(ctx context.Context, link, kind string, single bool) (Channel, error) {
	return providerWithHistory(ctx, link, kind, single, false)
}

func providerWithHistory(ctx context.Context, link, kind string, single, full bool) (Channel, error) {
	link = strings.TrimSpace(link)
	u, e := url.Parse(link)
	if e != nil || u.User != nil {
		return Channel{}, badLink
	}
	if src, page := publicPage(link); page != "" {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		c, err := src.catalogue(ctx, page, kind, single)
		if err != nil {
			return Channel{}, err
		}
		return finishProvider(ctx, c, single)
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if !single && kind != "Movies" && kind != "TV Shows" && youtubeList(link) != "" {
		return preview(ctx, link, true)
	}
	if kind == "Playlists" {
		return Channel{}, errors.New("Paste a YouTube playlist URL with a list ID")
	}
	libraryVideo := !single && (kind == "TV Shows" || kind == "Movies")
	if !single && !libraryVideo && (host == "" || host == "youtube.com" || host == "m.youtube.com" || host == "youtu.be") {
		if id := creatorVideoID(u); id != "" {
			link, e = creatorFromVideo(ctx, id)
			if e != nil {
				return Channel{}, e
			}
		}
		return preview(ctx, link, full)
	}
	if u.Scheme != "https" {
		return Channel{}, badLink
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return Channel{}, badLink
	}
	for _, p := range parts {
		if !regexpProgramPath.MatchString(p) {
			return Channel{}, badLink
		}
		if p == "." || p == ".." || strings.ContainsAny(p, "?#%\\") {
			return Channel{}, badLink
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	c := Channel{Kind: kind, Single: single}
	if kind != "Movies" {
		c.Kind = "TV Shows"
	}
	switch host {
	case "youtube.com", "m.youtube.com", "youtu.be":
		id := u.Query().Get("v")
		if host == "youtu.be" {
			id = parts[0]
		} else if len(parts) > 1 && (parts[0] == "shorts" || parts[0] == "live") {
			id = parts[1]
		}
		if !videoID.MatchString(id) {
			return c, badLink
		}
		if single {
			c.Kind = "Creators"
		}
		c.Source = yt + id
		c.Title = "YouTube " + id
		if b, err := request(ctx, "https://www.youtube.com/oembed?format=json&url="+url.QueryEscape(c.Source), nil, ""); err == nil {
			var d struct{ Title string }
			if json.Unmarshal(b, &d) == nil && d.Title != "" {
				c.Title = d.Title
			}
		}
		c.Videos = []Video{{ID: id, Title: c.Title, Status: "Available"}}
	case "svtplay.se", "tv4play.se":
		base := svt
		if host == "tv4play.se" {
			base = tv4
		}
		c.Source = base + u.EscapedPath()
		if parts[0] == "video" && len(parts) > 1 && safeID.MatchString(parts[1]) {
			c.Title = strings.ReplaceAll(parts[len(parts)-1], "-", " ")
			if base == svt && !single {
				if kind == "Movies" {
					c.Kind = "Movies"
				}

				if b, err := request(ctx, c.Source, nil, ""); err == nil {
					c.Art = artwork(b)
					if m := descriptionTag.FindSubmatch(b); len(m) > 1 {
						c.Overview = html.UnescapeString(string(m[1]))
					}
					if m := regexp.MustCompile(`<title[^>]*>([^<]+)`).FindSubmatch(b); len(m) > 1 {
						c.Title = html.UnescapeString(strings.Split(string(m[1]), " |")[0])
					}
				}
			}
			c.Videos = []Video{{ID: parts[1], URL: c.Source, Title: c.Title, Status: "Available"}}
		} else {
			if base == tv4 && parts[0] != "program" {
				return c, badLink
			}
			b, err := request(ctx, c.Source, nil, "")
			if err != nil {
				return c, err
			}
			c.Art = artwork(b)
			if base == tv4 {
				e = tvProgramme(ctx, b, &c)
			} else {
				e = svtProgramme(b, &c)
			}
			if e != nil {
				return c, e
			}
		}
	default:
		return c, badLink
	}
	if len(c.Videos) == 0 {
		if single || c.Kind != "TV Shows" || c.Title == "" {
			return c, noEpisodes
		}
		c.Videos = []Video{}
	}
	if single && len(c.Videos) == 1 && c.Videos[0].Status == "DRM" {
		return c, errors.New("Protected video cannot be downloaded")
	}
	if single && len(c.Videos) != 1 {
		return c, errors.New("Paste a single video or episode link")
	}
	return finishProvider(ctx, c, single)
}
func finishProvider(ctx context.Context, c Channel, single bool) (Channel, error) {
	enrich(ctx, &c)
	c.ID = "item_" + key(c.Source)
	if single {
		c.ID = "once_" + key(c.Source)
	}
	c.Folder = strings.Trim(regexp.MustCompile("[^[:alnum:]_() .\\-\\p{L}]").ReplaceAllString(c.Title, "-"), " .")
	if c.Kind == "TV Shows" && !single && c.Details != nil {
		c.Folder = seriesFolder(c.Folder, c.Details)
	}
	if !validFolder(c.Folder) {
		c.Folder = c.ID
	}
	return c, nil
}

var descriptionTag = regexp.MustCompile(`(?i)<meta[^>]+(?:name="description"|property="og:description")\s+content="([^"]+)"`)

func svtProgramme(b []byte, c *Channel) error {
	if m := descriptionTag.FindSubmatch(b); len(m) > 1 {
		c.Overview = html.UnescapeString(string(m[1]))
	}
	page := strings.ReplaceAll(string(b), `\"`, `"`)
	if m := regexp.MustCompile(`<title[^>]*>([^<]+)`).FindStringSubmatch(page); len(m) > 1 {
		c.Title = html.UnescapeString(strings.Split(m[1], " |")[0])
	}
	if c.Title == "" {
		c.Title = strings.TrimPrefix(c.Source, svt+"/")
	}
	if strings.Contains(page, "Inga avsnitt finns tillgängliga just nu") {
		return nil
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`"svtplay":"(/video/([a-zA-Z0-9_-]+)(?:/[^"?#]*)?)"`).FindAllStringSubmatch(page, -1) {
		if seen[m[2]] {
			continue
		}
		parts := strings.Split(m[1], "/")
		if len(parts) > 3 && parts[3] != strings.Trim(strings.TrimPrefix(c.Source, svt), "/") {
			continue
		}
		seen[m[2]] = true
		c.Videos = append(c.Videos, Video{ID: m[2], Title: strings.ReplaceAll(parts[len(parts)-1], "-", " "), URL: svt + m[1], Status: "Available"})
	}
	if len(c.Videos) == 0 && (c.Overview == "" || c.Title == "" || c.Title == "SVT Play") {
		return badLink
	}
	svtDetails(b, c)
	return nil
}
func tvProgramme(ctx context.Context, b []byte, c *Channel) error {
	m := regexp.MustCompile(`(?s)id="__NEXT_DATA__"[^>]*>(.*?)</script>`).FindSubmatch(b)
	var doc struct {
		Props struct{ ApolloStateFromServer map[string]json.RawMessage }
	}
	if len(m) < 2 || json.Unmarshal(m[1], &doc) != nil {
		return errors.New("TV4 programme data unavailable")
	}
	for k, raw := range doc.Props.ApolloStateFromServer {
		var show struct {
			Title, ID      string
			AllSeasonLinks []struct{ SeasonID, Title string }
		}
		if !(strings.HasPrefix(k, "Series:") || strings.HasPrefix(k, "Movie:")) || json.Unmarshal(raw, &show) != nil {
			continue
		}
		c.Title = show.Title
		if strings.HasPrefix(k, "Movie:") && safeID.MatchString(show.ID) {
			c.Kind = "Movies"
			c.Videos = []Video{{ID: show.ID, Title: c.Title, URL: tv4 + "/video/" + show.ID, Status: "Available"}}
			return nil
		}
		c.Kind = "TV Shows"
		seen := map[string]bool{}
		for _, s := range show.AllSeasonLinks {
			for offset := 0; offset < 1200; offset += 12 {
				input := map[string]any{"limit": 12, "offset": offset, "sortOrder": "ASC"}
				query := map[string]any{"operationName": "SeasonEpisodes", "query": "query SeasonEpisodes($seasonId: ID!, $input: SeasonEpisodesInput!) { season(id: $seasonId) { episodes(input: $input) { pageInfo { totalCount } items { id title episodeNumber synopsis { brief } isDrmProtected duration { seconds } } } } }", "variables": map[string]any{"seasonId": s.SeasonID, "input": input}}
				data, e := request(ctx, "https://nordic-gateway.tv4.a2d.tv/graphql", query, "")
				var result struct {
					Data struct {
						Season struct {
							Episodes struct {
								PageInfo struct{ TotalCount int }
								Items    []struct {
									ID, Title      string
									EpisodeNumber  int
									Synopsis       struct{ Brief string }
									IsDrmProtected bool
									Duration       struct{ Seconds float64 }
								}
							}
						}
					}
				}
				if e != nil || json.Unmarshal(data, &result) != nil || result.Data.Season.Episodes.Items == nil {
					return errors.New("Could not load TV4 episodes. Try a direct video link.")
				}
				page := result.Data.Season.Episodes
				for _, v := range page.Items {
					if !safeID.MatchString(v.ID) || seen[v.ID] {
						continue
					}
					seen[v.ID] = true
					status := "Available"
					if v.IsDrmProtected {
						status = "DRM"
					}
					c.Videos = append(c.Videos, Video{ID: v.ID, Title: v.Title, Season: number(seasonRE, s.Title), Episode: v.EpisodeNumber, Summary: v.Synopsis.Brief, Duration: v.Duration.Seconds, URL: tv4 + "/video/" + v.ID, Status: status})
				}
				if offset+len(page.Items) >= page.PageInfo.TotalCount || len(page.Items) == 0 {
					break
				}
			}
		}
		return nil
	}
	return badLink
}
func (a *App) playback(ctx context.Context, video Video) (string, error) {
	if video.StreamOnly {
		return "", errors.New("Provider restricts this episode to streaming")
	}
	if _, page := publicPage(video.URL); page != "" && safeID.MatchString(video.ID) {
		return page, nil
	}
	if video.URL == "" && videoID.MatchString(video.ID) {
		return yt + video.ID, nil
	}
	if strings.HasPrefix(video.URL, svt+"/video/") {
		return video.URL, nil
	}
	if !strings.HasPrefix(video.URL, tv4+"/video/") || !safeID.MatchString(video.ID) {
		return "", badLink
	}
	token := a.connections().TV4Token
	if token == "" {
		return "", errors.New("Add your TV4 Play token in Settings → Connections")
	}
	b, e := request(ctx, "https://playback2.a2d.tv/play/"+video.ID+"?service=tv4play&device=browser&protocol=hls&browser=GoogleChrome", nil, token)
	if errors.Is(e, cooling) {
		return "", e
	}
	var info struct {
		Metadata     struct{ IsDrmProtected, IsLive bool }
		PlaybackItem struct{ ManifestURL string }
	}
	if e != nil || json.Unmarshal(b, &info) != nil {
		return "", errors.New("TV4 playback denied. Check your token and programme access.")
	}
	if info.Metadata.IsDrmProtected || info.Metadata.IsLive {
		return "", errors.New("DRM and live streams are unsupported")
	}
	u, e := url.Parse(info.PlaybackItem.ManifestURL)
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", errors.New("TV4 did not offer a playable stream")
	}
	return u.String(), nil
}
func (s Storage) destination(c Channel) string {
	path := s.YouTube
	switch c.Kind {
	case "Movies":
		path = s.SVTMovies
	case "TV Shows":
		path = s.TV
	case "Creators", "Content Creators":
	default:
		// Older series may only carry a provider URL.
		src, page := publicPage(c.Source)
		if (page != "" && !src.creator) || strings.HasPrefix(c.Source, svt) || strings.HasPrefix(c.Source, tv4) || (!c.Single && strings.HasPrefix(c.Source, yt)) {
			path = s.TV
		}
	}
	if path == "" {
		return s.Media
	}
	return path
}

func loadCatalogue(ctx context.Context, service string) (snapshot, error) {
	link := map[string]string{"SVT Movies": svt + "/sitemap-details-singles.xml", "SVT Play": svt + "/sitemap-details.xml", "TV4 Play": tv4 + "/sitemaps/sitemap-programs.xml"}[service]
	if link == "" {
		return snapshot{}, badLink
	}
	cached, _ := catalogue.Load(service)
	snap, _ := cached.(snapshot)
	if time.Since(snap.at) > time.Hour {
		gate := fetching[service]
		select {
		case gate <- struct{}{}:
		case <-ctx.Done():
			return snapshot{}, ctx.Err()
		}
		defer func() { <-gate }()
		cached, _ = catalogue.Load(service)
		snap, _ = cached.(snapshot)
	}
	if time.Since(snap.at) > time.Hour {
		b, e := request(ctx, link, nil, "")
		if e != nil {
			return snapshot{}, e
		}
		var doc struct {
			Links []string `xml:"url>loc"`
		}
		if xml.Unmarshal(b, &doc) != nil || len(doc.Links) == 0 {
			return snapshot{}, errors.New("Catalogue unavailable")
		}
		if service == "SVT Play" {
			var singles struct {
				Links []string `xml:"url>loc"`
			}
			if extra, err := request(ctx, svt+"/sitemap-details-singles.xml", nil, ""); err == nil && xml.Unmarshal(extra, &singles) == nil {
				doc.Links = append(doc.Links, singles.Links...)
			}
		}
		snap = snapshot{at: time.Now()}
		for _, v := range doc.Links {
			if !strings.HasPrefix(v, strings.Split(link, "/sitemap")[0]+"/") {
				continue
			}
			parts := strings.Split(strings.TrimRight(v, "/"), "/")
			name, _ := url.PathUnescape(parts[len(parts)-1])
			snap.items = append(snap.items, Hit{strings.ReplaceAll(name, "-", " "), v})
		}
		for _, hit := range snap.items {
			snap.titles = append(snap.titles, words(hit.Title))
		}
		catalogue.Store(service, snap)
	}
	return snap, nil
}

func youtubeSearch(ctx context.Context, service, q string, images map[string]string) ([]Hit, error) {
	out := []Hit{}
	if service == "YouTube playlists" {
		target := "https://www.youtube.com/results?search_query=" + url.QueryEscape(q) + "&sp=EgIQAw%253D%253D"
		raw, e := toolOutput(ctx, limits["YouTube"], "--ignore-config", "--flat-playlist", "--playlist-end", "20", "-J", "--", target)
		if e != nil {
			return nil, errors.New("Playlist search failed. Paste a public playlist link instead.")
		}
		return playlistSearchHits(raw, images)
	}
	raw, e := toolOutput(ctx, limits["YouTube"], "--ignore-config", "--flat-playlist", "-J", "--", "ytsearch20:"+q)
	var result struct {
		Entries []struct {
			Channel      string
			Title        string
			Availability string
			Live         string `json:"live_status"`
			VideoID      string `json:"id"`
			ID           string `json:"channel_id"`
		}
	}
	if e != nil || json.Unmarshal(raw, &result) != nil {
		return nil, errors.New("YouTube search failed. Try a channel link or handle.")
	}
	seen := map[string]bool{}
	for _, v := range result.Entries {
		if service == "YouTube videos" {
			if (v.Availability != "" && v.Availability != "public") || v.Live == "is_live" || v.Live == "is_upcoming" {
				continue
			}
			if videoID.MatchString(v.VideoID) && !seen[v.VideoID] {
				seen[v.VideoID] = true
				out = append(out, Hit{v.Title, yt + v.VideoID})
			}
			continue
		}
		if channelID.MatchString(v.ID) && !seen[v.ID] {
			seen[v.ID] = true
			link := "https://www.youtube.com/channel/" + v.ID
			if images != nil && videoID.MatchString(v.VideoID) {
				images[link] = "https://i.ytimg.com/vi/" + v.VideoID + "/hqdefault.jpg"
			}
			out = append(out, Hit{v.Channel, link})
		}
	}
	return out, nil
}

func playlistSearchHits(raw []byte, images map[string]string) ([]Hit, error) {
	var r struct {
		Entries []struct {
			URL, Title, Thumbnail string
			Thumbnails            []struct{ URL string }
		}
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	hits := []Hit{}
	seen := map[string]bool{}
	for _, v := range r.Entries {
		id := youtubeList(v.URL)
		u, err := url.Parse(v.URL)
		if err != nil || u.Path != "/playlist" || id == "" || seen[id] || v.Title == "" {
			continue
		}
		seen[id] = true
		link := playlistPrefix + id
		hits = append(hits, Hit{Title: v.Title, URL: link})
		if v.Thumbnail == "" && len(v.Thumbnails) > 0 {
			v.Thumbnail = v.Thumbnails[0].URL
		}
		if images != nil && strings.HasPrefix(v.Thumbnail, "https://") {
			images[link] = v.Thumbnail
		}
	}
	return hits, nil
}
