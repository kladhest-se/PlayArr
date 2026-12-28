package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var movieID = regexp.MustCompile("^tt[0-9]{7,10}$")
var movieYear = regexp.MustCompile("^(18|19|20)[0-9]{2}$")
var originalMovie = regexp.MustCompile(`\(([^()]{2,120})\)\s*$`)

func movieName(c Channel, v *Video) string {
	title, year, id := c.Title, "", ""
	if d := c.Details; d != nil {
		if d.Name != "" {
			title = d.Name
		}
		if movieID.MatchString(d.Externals.IMDB) {
			id = "." + d.Externals.IMDB
		}
		if len(d.Premiered) >= 4 && movieYear.MatchString(d.Premiered[:4]) {
			year = "." + d.Premiered[:4]
		}
	}
	name := strings.Trim(dotSeparators.ReplaceAllString(title, "."), ".-")
	if name == "" {
		name = "Movie"
	}
	if year != "" {
		name = strings.TrimSuffix(name, year)
	}
	for len([]rune(name)) > 78 || len(name) > 175 {
		name = string([]rune(name)[:len([]rune(name))-1])
	}
	name = strings.TrimRight(name, ".-") + year
	if v == nil {
		return name + id
	}
	if v.Height > 0 {
		name += fmt.Sprintf(".%dp", v.Height)
	}
	return name + id + "-" + strings.ReplaceAll(strings.ToLower(videoSource(c, *v)), " ", "")
}
func movieFields(c *Channel, id, year string) error {
	if id != "" && !movieID.MatchString(id) || year != "" && !movieYear.MatchString(year) {
		return errors.New("Use an IMDb ID like tt0099785 and a four-digit year")
	}
	d := ShowDetails{}
	if c.Details != nil && c.Details.Externals.IMDB == id {
		d = *c.Details
	}
	d.Externals.IMDB = id
	d.Premiered = year
	c.Details = &d
	return nil
}

type imdbSuggestions struct {
	D []struct {
		ID, L, S, QID string
		Y             int
		I             struct{ ImageURL string }
	}
}

func (hits imdbSuggestions) matchMovie(c *Channel, title, id, year string) {
	var selected *ShowDetails
	for _, h := range hits.D {
		y := strconv.Itoa(h.Y)
		if !movieID.MatchString(h.ID) || h.QID != "movie" || !movieYear.MatchString(y) {
			continue
		}
		cast := strings.Split(h.S, ", ")
		if id != "" {
			if id != h.ID {
				continue
			}
		} else {
			if !strings.EqualFold(title, h.L) || year != "" && year != y {
				continue
			}
			corroborated := year == y
			for _, person := range cast {
				if len(person) > 4 && strings.Contains(strings.ToLower(c.Overview), strings.ToLower(person)) {
					corroborated = true
				}
			}
			if !corroborated {
				continue
			}
		}
		if selected != nil {
			return
		}
		selected = &ShowDetails{Name: h.L, Premiered: y, Cast: cast}
		selected.Externals.IMDB = h.ID
		if strings.HasPrefix(h.I.ImageURL, "https://m.media-amazon.com/") {
			selected.Image.Medium = h.I.ImageURL
		}
	}
	if selected != nil && (c.Details == nil || c.Details.Name == "" || c.Details.Externals.IMDB != selected.Externals.IMDB) {
		c.Details = selected
	}
}
func movieJSON(ctx context.Context, link string, out any) bool {
	req, e := http.NewRequestWithContext(ctx, "GET", link, nil)
	if e != nil {
		return false
	}
	res, e := http.DefaultClient.Do(req)
	if e != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 512<<10)).Decode(out) == nil
}
func (a *App) movieInfo(ctx context.Context, c *Channel, id, year string) error {
	if c.Kind != "Movies" || c.Single {
		return nil
	}
	if err := movieFields(c, id, year); err != nil {
		return err
	}
	title := c.Title
	if m := originalMovie.FindStringSubmatch(c.Overview); m != nil && !movieYear.MatchString(m[1]) {
		title = m[1]
	}
	query := strings.ToLower(strings.TrimSpace(title))
	if query == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var hits imdbSuggestions
	if movieJSON(ctx, "https://v3.sg.media-imdb.com/suggestion/"+url.PathEscape(string([]rune(query)[0]))+"/"+url.PathEscape(query)+".json", &hits) {
		hits.matchMovie(c, title, id, year)
	}
	d := c.Details
	token := a.connections().OMDb
	if token != "" && movieID.MatchString(d.Externals.IMDB) {
		var m struct{ Title, Year, Type, ImdbID, ImdbRating, Genre, Language, Director, Actors, Rated, Runtime, Poster string }
		if movieJSON(ctx, "https://www.omdbapi.com/?i="+d.Externals.IMDB+"&apikey="+url.QueryEscape(token), &m) && m.Type == "movie" && m.ImdbID == d.Externals.IMDB {
			if movieYear.MatchString(m.Year) {
				d.Premiered = m.Year
			}
			d.Name = m.Title
			if m.Genre != "N/A" {
				d.Genres = strings.Split(m.Genre, ", ")
			}
			if m.Language != "N/A" {
				d.Language = m.Language
			}
			if m.Director != "N/A" {
				d.Directors = strings.Split(m.Director, ", ")
			}
			if m.Actors != "N/A" {
				d.Cast = strings.Split(m.Actors, ", ")
			}
			if m.Rated != "N/A" {
				d.Certification = m.Rated
			}
			if m.Runtime != "N/A" {
				d.Runtime = runtimeText(m.Runtime)
			}
			if strings.HasPrefix(m.Poster, "https://m.media-amazon.com/") {
				d.Image.Medium = m.Poster
			}
			d.Rating.Average, _ = strconv.ParseFloat(m.ImdbRating, 64)
		}
	}
	return nil
}
