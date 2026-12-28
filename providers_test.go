package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestLive(t *testing.T) {
	if os.Getenv("PLAYARR_LIVE") == "" {
		t.Skip()
	}
	for _, v := range [][2]string{{"SVT Play", "Tunna blå linjen"}, {"SVT Play", "A bigger splash"}, {"TV4 Play", "solsidan"}, {"TV4 Play", "a christmas angel match"}, {"YouTube", "NASA"}} {
		hits, e := search(context.Background(), v[0], v[1])
		if e != nil || len(hits) == 0 {
			t.Error(v, e)
			continue
		}
		t.Log(v, hits[0])
		if v[0] == "YouTube" {
			continue
		}
		c, e := provider(context.Background(), hits[0].URL, "", false)
		t.Log(c.Title, len(c.Videos), e)
		if len(c.Videos) > 0 {
			first := c.Videos[0]
			dates := 0
			for _, video := range c.Videos {
				if video.AirDate != "" {
					dates++
				}
			}
			t.Log(first.Title, first.Season, first.Episode, first.Duration, first.Thumb, first.AirDate, dates)
			if c.Title == "Tunna blå linjen" && (first.Season != 1 || first.Episode != 1 || first.Summary == "" || first.AirDate != "2021-01-17" || first.Thumb == "") {
				t.Error("missing SVT details")
			}
		}
		if e != nil {
			t.Error(e)
		}
	}
}
func TestDestinations(t *testing.T) {
	dir := t.TempDir()
	a := open(dir, t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	s := Storage{Media: t.TempDir(), Temp: t.TempDir(), TV: t.TempDir(), YouTube: t.TempDir(), SVTMovies: t.TempDir(), TV4Shows: t.TempDir(), TV4Movies: t.TempDir()}
	if err := a.configure(s); err != nil {
		t.Fatal(err)
	}
	a.storage = Storage{}
	a.loadStorage()
	for i, base := range []string{s.YouTube, s.TV, s.SVTMovies, s.TV, s.SVTMovies} {
		folder := "Test" + string(rune(65+i))
		c := Channel{ID: folder, Source: []string{"", svt, svt, tv4, tv4}[i], Folder: folder}
		if i == 2 || i == 4 {
			c.Kind = "Movies"
		}
		if e := a.change("add", c, "", false); e != nil {
			t.Fatal(e)
		}
		if _, e := os.Stat(filepath.Join(base, folder)); e != nil {
			t.Fatal(e)
		}
	}
}
func TestVideoLink(t *testing.T) {
	for _, s := range []string{"https://svtplay.se.example.com/video/1", "https://www.tv4play.se@localhost/video/1", "file:///tmp/test", "https://www.youtube.com/playlist?list=x", "https://svtplay.se/video/../test"} {
		if _, e := provider(context.Background(), s, "", true); e == nil {
			t.Fatal(s)
		}
	}
	c, e := provider(context.Background(), "https://www.svtplay.se/video/abc123/film", "Movies", true)
	if e != nil || !c.Single || c.Kind != "Movies" || c.Videos[0].ID != "abc123" {
		t.Fatal(c, e)
	}
}

func TestGuideRefresh(t *testing.T) {
	c := Channel{Videos: []Video{{Season: 2, Episode: 1, Title: "Avsnitt 1"}, {Season: 1, Episode: 1, Title: "Original"}}}
	matchEpisodes(&c, []guideEpisode{{Season: 2, Number: 1, Name: "Final", Airdate: "2021-01-17"}}, 12)
	old := Video{Title: "avsnitt 1", Status: "Downloaded", Progress: 100}
	updateEpisode(&old, c.Videos[0])
	if old.Title != "Final" || old.AirDate != "2021-01-17" || old.Status != "Downloaded" || old.Progress != 100 || c.Videos[1].AirDate != "" {
		t.Fatal(old, c)
	}
}

func TestMediaNamingPaths(t *testing.T) {
	p := defaults()
	p.SeriesDirectory = "{title} ({year})"
	p.Template = "{show} - {code}"
	p.Seasons = true
	paths := p.namingPaths("TV Shows")
	if len(paths) != 3 || paths[1] != paths[0] || paths[2] != paths[0] || filepath.Dir(paths[0]) != "The Series Title (2010)/Season 01" {
		t.Fatal(paths)
	}
	p.DailyTemplate = "{date} - {show}"
	next := p.namingPaths("TV Shows")
	if next[1] == paths[1] || next[0] != paths[0] || next[2] != paths[2] {
		t.Fatal(next)
	}
}
