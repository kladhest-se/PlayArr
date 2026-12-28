package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type matchChoice struct {
	Name, Year, IMDb string
	TVDB             int
	Exact            bool
}

func choices(ctx context.Context, kind, query string) ([]matchChoice, error) {
	query = strings.TrimSpace(query)
	failed := errors.New("Could not retrieve matches")
	if query == "" || len(query) > 250 {
		return nil, errors.New("Enter a title")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	var result []matchChoice
	if kind == "Movies" {
		q := strings.ToLower(query)
		var hits imdbSuggestions
		if !movieJSON(ctx, "https://v3.sg.media-imdb.com/suggestion/"+url.PathEscape(string([]rune(q)[0]))+"/"+url.PathEscape(q)+".json", &hits) {
			return nil, failed
		}
		for _, h := range hits.D {
			if h.QID == "movie" && movieID.MatchString(h.ID) && h.Y > 1800 && h.Y < 2200 {
				result = append(result, matchChoice{h.L, strconv.Itoa(h.Y), h.ID, 0, words(h.L) == words(query)})
			}
		}
	} else {
		data, e := request(ctx, "https://api.tvmaze.com/search/shows?q="+url.QueryEscape(query), nil, "")
		var hits []struct{ Show ShowDetails }
		if e != nil || json.Unmarshal(data, &hits) != nil {
			return nil, failed
		}
		for _, hit := range hits {
			h := hit.Show
			if h.Externals.TheTVDB > 0 || movieID.MatchString(h.Externals.IMDB) {
				result = append(result, matchChoice{h.Name, strings.Split(h.Premiered, "-")[0], h.Externals.IMDB, h.Externals.TheTVDB, sameSeriesName(h.Name, query)})
			}
		}
	}
	return result, nil
}

type nfo struct {
	XMLName xml.Name
	Title   string `xml:"title"`
	Show    string `xml:"showtitle,omitempty"`
	Plot    string `xml:"plot,omitempty"`
	Season  int    `xml:"season,omitempty"`
	Episode int    `xml:"episode,omitempty"`
	Aired   string `xml:"aired,omitempty"`
	IMDb    string `xml:"id,omitempty"`
}

func writeNFO(root *os.Root, folder, name string, c Channel, v Video, p Preferences) error {
	d := nfo{XMLName: xml.Name{Local: "episodedetails"}, Show: c.Title, Title: v.Title, Plot: v.Summary, Season: v.Season, Episode: v.Episode, Aired: v.AirDate}
	if c.Kind == "Movies" {
		d = nfo{XMLName: xml.Name{Local: "movie"}, Title: c.Title, Plot: c.Overview}
		if c.Details != nil {
			d.IMDb = c.Details.Externals.IMDB
		}
	}
	data, e := xml.MarshalIndent(d, "", "  ")
	if e != nil {
		return e
	}
	target := filepath.Join(folder, strings.TrimSuffix(name, filepath.Ext(name))+".nfo")
	file, e := root.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if errors.Is(e, os.ErrExist) {
		return nil
	}
	if e != nil {
		return e
	}
	defer file.Close()
	if _, e = file.Write(data); e != nil {
		return e
	}
	return p.setMediaMode(file)
}

type feedItem struct {
	Title string `xml:"title"`
	Date  string `xml:"pubDate"`
	ID    string `xml:"guid"`
	When  int64  `xml:"-"`
}
type feed struct {
	XMLName     xml.Name   `xml:"rss"`
	Version     string     `xml:"version,attr"`
	Title       string     `xml:"channel>title"`
	Description string     `xml:"channel>description"`
	Link        string     `xml:"channel>link"`
	Items       []feedItem `xml:"channel>item"`
}

func recentFeed(channels []Channel, link string) feed {
	f := feed{Version: "2.0", Title: "PlayArr", Description: "Recent downloads", Link: link}
	for _, c := range channels {
		for _, v := range c.Videos {
			if v.Finished > 0 && v.Status == "Downloaded" && v.Error == "" {
				f.Items = append(f.Items, feedItem{c.Title + " · " + v.Title, time.Unix(v.Finished, 0).UTC().Format(time.RFC1123Z), link + "#" + url.QueryEscape(c.ID+"/"+v.ID), v.Finished})
			}
		}
	}
	sort.Slice(f.Items, func(i, j int) bool { return f.Items[i].When > f.Items[j].When })
	f.Items = f.Items[:min(len(f.Items), 100)]
	return f
}
