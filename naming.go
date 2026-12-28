package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

const tvFormat = "{show} ({year}) - s{season:00}e{episode:00} ({quality}-{source}) (tvdb-{tvdb})"
const movieFormat = "{movie}.{year}.{quality}.{imdb}-{source}"
const creatorFormat = "{date} - {title}"

func isKurtCalendar(c Channel) bool {
	return c.Kind == "TV Shows" && serviceName(c) == "SVT Play" && strings.EqualFold(strings.TrimSpace(c.Title), "Kurt Olssons julkalender")
}

// SVT publishes this season as a standalone programme. TheTVDB uses aired order.
func calendarGuide(c *Channel) {
	d := &ShowDetails{Name: "Julkalendern", Premiered: "1990-12-01", Language: "Swedish"}
	d.Externals.TheTVDB = 128831
	c.Details = refreshedDetails(c.Details, d)
	watch := strings.Split(c.Watch, ",")
	for i, s := range watch {
		if s == "1" {
			watch[i] = "1990"
		}
	}
	c.Watch = strings.Join(watch, ",")
	for i := range c.Videos {
		v := &c.Videos[i]
		if !v.Locked && v.Episode >= 1 && v.Episode <= 24 && (v.Season <= 1 || v.Season == 1990) {
			v.Season = 1990
			v.SeasonName = ""
			v.AirDate = fmt.Sprintf("1990-12-%02d", v.Episode)
		}
	}
}

func (p Preferences) pattern(kind string) string {
	switch kind {
	case "Movies":
		if p.MovieTemplate != "" {
			return p.MovieTemplate
		}
		return movieFormat
	case "TV Shows":
		if p.Template != "" && p.Template != "{dotted}" {
			return p.Template
		}
		return tvFormat
	default:
		if p.CreatorTemplate != "" {
			return p.CreatorTemplate
		}
		return creatorFormat
	}
}

var extraDots = regexp.MustCompile("[.]{2,}")

func (p Preferences) formatted(c Channel, v Video, ext string) string {
	pattern := p.pattern(c.Kind)
	if c.Kind == "TV Shows" {
		if c.NamingStyle == "Daily" && p.DailyTemplate != "" {
			pattern = p.DailyTemplate
		}
		if c.NamingStyle == "Documentary" && p.DocumentaryTemplate != "" {
			pattern = p.DocumentaryTemplate
		}
	}
	service := videoSource(c, v)
	source := strings.ToLower(strings.ReplaceAll(service, " ", ""))
	tmdb := ""
	year, tvdb, imdb, movie := "", "", "", c.Title
	if d := c.Details; d != nil {
		if len(d.Premiered) >= 4 && movieYear.MatchString(d.Premiered[:4]) {
			year = d.Premiered[:4]
		}
		if d.Externals.TMDB > 0 {
			tmdb = fmt.Sprint(d.Externals.TMDB)
		}
		if d.Externals.TheTVDB > 0 {
			tvdb = fmt.Sprint(d.Externals.TheTVDB)
		}
		if movieID.MatchString(d.Externals.IMDB) {
			imdb = d.Externals.IMDB
		}
		if d.Name != "" {
			movie = d.Name
		}
	}
	quality := p.label(v.Height)
	if c.Kind == "Movies" && pattern == movieFormat {
		return movieName(c, &v) + ext
	}
	if year == "" {
		pattern = strings.ReplaceAll(pattern, "({year})", "")
	}
	if tvdb == "" {
		pattern = strings.NewReplacer("(tvdb-{tvdb})", "", "tvdb-{tvdb}", "").Replace(pattern)
	}
	if quality == "" {
		pattern = strings.ReplaceAll(pattern, "{quality}-", "")
	}
	code := fmt.Sprintf("S%02dE%02d", v.Season, v.Episode)
	title := strings.NewReplacer("{movie}", movie, "{year}", year, "{imdb}", imdb, "{tmdb}", tmdb, "{tvdb}", tvdb, "{show}", c.Title, "{creator}", c.Title, "{title}", v.Title, "{code}", code, "{season:00}", fmt.Sprintf("%02d", v.Season), "{episode:00}", fmt.Sprintf("%02d", v.Episode), "{date}", v.AirDate, "{service}", service, "{source}", source, "{quality}", quality, "{codec}", v.Technical).Replace(pattern)
	title = strings.Join(strings.Fields(badFilename.ReplaceAllString(title, "-")), " ")
	suffix := ext
	switch c.Kind {
	case "Movies":
		title = strings.Trim(extraDots.ReplaceAllString(strings.ReplaceAll(title, " ", "."), "."), ".-")
	case "TV Shows":
		if !episodeFile.MatchString(title) {
			suffix = " [" + v.ID + "]" + ext
		}
	default:
		suffix = " [" + v.ID + "]" + ext
	}
	title = strings.Trim(title, " .-")
	if title == "" {
		title = "Video [" + badFilename.ReplaceAllString(v.ID, "-") + "]"
	}
	if limit := 255 - len(suffix); limit > 0 && len(title) > limit {
		// Retain trailing metadata and enough room for the episode number.
		title = strings.ToValidUTF8(title[len(title)-limit:], "")
		if c.Kind == "TV Shows" && !episodeFile.MatchString(title) && limit > len(code)+1 {
			title = code + " " + strings.ToValidUTF8(title[len(title)-limit+len(code)+1:], "")
		}
	}
	// New uploads are prepended, so count from the oldest end.
	if (c.Kind == "Creators" || c.Kind == "") && videoID.MatchString(v.ID) && !episodeFile.MatchString(title) {
		for i := range c.Videos {
			if c.Videos[i].ID != v.ID {
				continue
			}
			season, ep := v.Season, v.Episode
			if ep <= 0 {
				ep = len(c.Videos) - i
			}
			prefix := fmt.Sprintf("S%02dE%02d - ", max(1, season), ep)
			if limit := 255 - len(prefix) - len(suffix); limit > 0 && len(title) > limit {
				title = strings.ToValidUTF8(title[:limit], "")
			}
			title = prefix + title
			break
		}
	}
	return title + suffix
}

func (p Preferences) namingExample(kind string) string {
	return filepath.Base(p.namingPaths(kind)[0])
}

func (p Preferences) namingPaths(kind string) []string {
	c := Channel{Kind: kind, Title: "The Series Title", Source: svt + "/example", Details: &ShowDetails{Premiered: "2010-03-01"}}
	c.Details.Externals.TheTVDB = 12345
	c.Details.Externals.TMDB = 54321
	c.Details.Externals.IMDB = "tt1234567"
	v := Video{ID: "AbCdEf12345", Title: "Episode Title", Height: 1080, Technical: "h264", AirDate: "2025-03-04", Season: 1, Episode: 2}
	switch kind {
	case "Daily", "Documentary":
		c.Kind = "TV Shows"
		c.NamingStyle = kind
	case "Movies":
		c.Title = "Home Alone"
		c.Details.Premiered = "1990"
		c.Details.Externals.IMDB = "tt0099785"
	case "Creators":
		c.Title = "Example Channel"
		c.Source = ""
		v.Title = "Studio Tour"
	}
	folder := p.folderProposal(c)
	if kind == "TV Shows" && p.Seasons {
		folder = seasonFolder(folder, v.Season)
	}
	var examples []string
	styles := []string{c.NamingStyle}
	if kind == "TV Shows" {
		styles = []string{"Standard", "Daily", "Documentary"}
	}
	for _, style := range styles {
		c.NamingStyle = style
		examples = append(examples, filepath.Join(folder, p.filename(c, v, ".mkv")))
	}
	return examples
}
