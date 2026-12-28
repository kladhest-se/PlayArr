package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var seasonRE = regexp.MustCompile(`(?i)^(?:season-|säsong |season )(\d+)`)
var numberRE = regexp.MustCompile(`(?i)^(?:Avsnitt |Del )?(\d+)(?:\.|$| )`)
var partRE = regexp.MustCompile(`(?i)\bDel (\d+) av \d+`)
var minutesRE = regexp.MustCompile(`(\d+) min`)
var hoursRE = regexp.MustCompile(`(\d+) tim`)

func number(re *regexp.Regexp, text string) int {
	m := re.FindStringSubmatch(text)
	if len(m) < 2 {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

type svtPage struct {
	Description string
	Modules     []struct {
		ID               string
		DefaultSelection struct {
			ID, Name   string
			ItemsAdult []struct {
				Heading, Description, SubHeading string
				ValidTo, AvailableUntil          string
				Images                           struct {
					Wide struct {
						ID      string
						Changed int64
					}
				}
				Item struct {
					VideoSvtId string
					Name       string
					Urls       struct{ SVTPlay string }
				}
			}
		}
	}
}

var periodNumber = regexp.MustCompile("-([0-9]{1,3})$")
var periodYear = regexp.MustCompile("(20[0-9]{2})$")
var swedishDate = regexp.MustCompile("(?i)^[a-zåäö]+ ([0-9]{1,2}) ([a-zåäö]+) [0-9]{1,2}:[0-9]{2}$")

func periodDate(title, label string) string {
	year := number(periodYear, label)
	m := swedishDate.FindStringSubmatch(title)
	if year == 0 || m == nil {
		return ""
	}
	day, _ := strconv.Atoi(m[1])
	for i, month := range strings.Fields("jan feb mar apr maj jun jul aug sep okt nov dec") {
		if strings.EqualFold(month, m[2]) {
			date := fmt.Sprintf("%04d-%02d-%02d", year, i+1, day)
			if _, e := time.Parse("2006-01-02", date); e == nil {
				return date
			}
		}
	}
	return ""
}
func svtDetails(b []byte, c *Channel) {
	_, raw, ok := bytes.Cut(b, []byte("URQL_DATA = "))
	if !ok {
		return
	}
	var records map[string]struct{ Data string }
	if json.NewDecoder(bytes.NewReader(raw)).Decode(&records) != nil {
		return
	}
	byID := map[string]*Video{}
	for i := range c.Videos {
		byID[c.Videos[i].ID] = &c.Videos[i]
	}
	for _, r := range records {
		var data struct{ DetailsPageByPath svtPage }
		if json.Unmarshal([]byte(r.Data), &data) != nil {
			continue
		}
		page := data.DetailsPageByPath
		if page.Description != "" {
			c.Overview = page.Description
		}
		for _, module := range page.Modules {
			if strings.HasPrefix(module.ID, "related") || strings.HasPrefix(module.ID, "clips") {
				continue
			}
			if strings.HasPrefix(module.DefaultSelection.ID, "productionPeriod-") {
				module.ID = module.DefaultSelection.ID
			}
			season := number(seasonRE, module.ID)
			label := module.DefaultSelection.Name
			if season == 0 {
				season = number(seasonRE, label)
			}
			if season == 0 && strings.HasPrefix(module.ID, "productionPeriod-") {
				season = number(periodNumber, module.ID)
			}
			for _, row := range module.DefaultSelection.ItemsAdult {
				path := strings.TrimPrefix(row.Item.Urls.SVTPlay, svt)
				if !strings.HasPrefix(path, "/video/") {
					continue
				}
				id, _, _ := strings.Cut(strings.TrimPrefix(path, "/video/"), "/")
				v := byID[id]
				if v == nil {
					continue
				}
				v.SVTID = row.Item.VideoSvtId
				v.Season = season
				if strings.HasPrefix(module.ID, "productionPeriod-") {
					v.SeasonName = label
				}
				v.Summary = row.Description
				for _, date := range []string{row.ValidTo, row.AvailableUntil} {
					if t, e := time.Parse(time.RFC3339, date); e == nil {
						v.Expires = t.Format("2006-01-02")
					}
				}
				if row.Item.Name != "" {
					v.Title = row.Item.Name
				} else if row.Heading != "" {
					v.Title = row.Heading
				}
				v.AirDate = periodDate(v.Title, v.SeasonName)
				if v.AirDate != "" {
					if zone, e := time.LoadLocation("Europe/Stockholm"); e == nil {
						if t, e := time.ParseInLocation("2006-01-02 15:04", v.AirDate+" "+v.Title[strings.LastIndex(v.Title, " ")+1:], zone); e == nil {
							v.AirStamp = t.Format(time.RFC3339)
						}
					}
				}
				v.Episode = number(partRE, v.Summary)
				if v.Episode == 0 {
					v.Episode = number(numberRE, row.Heading)
				}
				v.Duration = float64(number(minutesRE, row.SubHeading)*60 + number(hoursRE, row.SubHeading)*3600)
				art := row.Images.Wide
				if safeID.MatchString(art.ID) && art.Changed > 0 {
					v.Thumb = fmt.Sprintf("https://www.svtstatic.se/image/wide/640/%s/%d", art.ID, art.Changed)
				}
			}
		}
	}
}

type guideEpisode struct {
	Summary                 string
	Image                   struct{ Medium string }
	Season, Number, Runtime int
	Name, Airdate, Airstamp string
}

// TVmaze sends minutes as a number or null. Movie metadata and stored
// libraries use display strings. Keep the persisted representation textual.
type runtimeText string

func (r *runtimeText) UnmarshalJSON(data []byte) error {
	if string(data) == "null" {
		*r = ""
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*r = runtimeText(value)
		return nil
	}
	var minutes int
	if err := json.Unmarshal(data, &minutes); err != nil {
		return err
	}
	*r = ""
	if minutes > 0 {
		*r = runtimeText(fmt.Sprintf("%d min", minutes))
	}
	return nil
}

type ShowDetails struct {
	ManualIMDb, ManualTVDB, ManualTMDB         bool
	Runtime                                    runtimeText
	Certification                              string
	Cast, Directors                            []string
	SeasonArt                                  map[int]string
	ID                                         int
	Name, Status, Language, Premiered, Summary string
	Genres                                     []string
	Network                                    struct{ Name string }
	Rating                                     struct{ Average float64 }
	Image                                      struct{ Medium string }
	Externals                                  struct {
		TheTVDB, TMDB int
		IMDB          string
	}
}

func enrich(ctx context.Context, c *Channel) {
	if c.Kind != "TV Shows" || c.Single {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	if isKurtCalendar(*c) {
		calendarGuide(c)
		return
	}
	var selected ShowDetails
	var raw []byte
	var e error
	if hint, _ := ctx.Value(folderGuide{}).(guideHint); hint.ID > 0 && words(hint.Title) == words(c.Title) {
		external := hint.ID
		raw, e = request(ctx, fmt.Sprintf("https://api.tvmaze.com/lookup/shows?thetvdb=%d", external), nil, "")
		if e != nil || json.Unmarshal(raw, &selected) != nil || selected.Externals.TheTVDB != external {
			return
		}
	} else {
		raw, e = request(ctx, "https://api.tvmaze.com/search/shows?q="+url.QueryEscape(c.Title), nil, "")
		var hits []struct{ Show ShowDetails }
		if e != nil || json.Unmarshal(raw, &hits) != nil {
			return
		}
		for _, hit := range hits {
			if sameSeriesName(hit.Show.Name, c.Title) {
				if selected.ID != 0 {
					return
				}
				selected = hit.Show
			}
		}
	}
	id := selected.ID
	if id <= 0 {
		return
	}
	c.Details = &selected
	c.Guide = id
	if c.Overview == "" {
		c.Overview = regexp.MustCompile("<[^>]+>").ReplaceAllString(selected.Summary, "")
	}
	selected.Summary = ""
	raw, e = request(ctx, fmt.Sprintf("https://api.tvmaze.com/shows/%d?embed[]=episodes&embed[]=cast&embed[]=crew&embed[]=seasons", id), nil, "")
	if e != nil {
		return
	}
	var data struct {
		Links struct {
			Episodes []guideEpisode
			Cast     []struct{ Person struct{ Name string } }
			Crew     []struct {
				Type   string
				Person struct{ Name string }
			}
			Seasons []struct {
				Number int
				Image  struct{ Medium string }
			}
		} `json:"_embedded"`
	}
	if json.Unmarshal(raw, &data) != nil {
		return
	}
	for _, actor := range data.Links.Cast {
		if len(selected.Cast) >= 8 {
			break
		}
		selected.Cast = append(selected.Cast, actor.Person.Name)
	}
	for _, crew := range data.Links.Crew {
		if strings.EqualFold(crew.Type, "Director") {
			selected.Directors = append(selected.Directors, crew.Person.Name)
		}
	}
	selected.SeasonArt = map[int]string{}
	for _, season := range data.Links.Seasons {
		if season.Image.Medium != "" {
			selected.SeasonArt[season.Number] = season.Image.Medium
		}
	}
	matchEpisodes(c, data.Links.Episodes, id)
}

type folderGuide struct{}
type guideHint struct {
	ID    int
	Title string
}

var tvdbFolder = regexp.MustCompile(`(?i)\{tvdb-([0-9]+)\}`)

func withFolder(ctx context.Context, folder string) context.Context {
	if n := number(tvdbFolder, folder); n > 0 {
		return context.WithValue(ctx, folderGuide{}, guideHint{n, folderTitle(folder)})
	}
	return ctx
}

var cleanSummary = regexp.MustCompile("<[^>]+>")
var genericTitle = regexp.MustCompile(`(?i)^(?:avsnitt|del|episode)\s*\d+$`)

func matchEpisodes(c *Channel, guide []guideEpisode, id int) {
	byDate := map[string][]guideEpisode{}
	lookup := map[[2]int]guideEpisode{}
	for _, ep := range guide {
		if ep.Season > 0 && ep.Number > 0 {
			lookup[[2]int{ep.Season, ep.Number}] = ep
			if ep.Airdate != "" {
				byDate[ep.Airdate] = append(byDate[ep.Airdate], ep)
			}
		}
	}
	for i := range c.Videos {
		v := &c.Videos[i]
		if matches := byDate[v.AirDate]; len(matches) == 1 && v.Episode == 0 && v.Season == matches[0].Season {
			v.Episode = matches[0].Number
		}
		ep, ok := lookup[[2]int{v.Season, v.Episode}]
		if !ok {
			continue
		}
		c.Guide = id
		if v.Thumb == "" {
			v.Thumb = ep.Image.Medium
		}
		if v.Summary == "" {
			v.Summary = cleanSummary.ReplaceAllString(ep.Summary, "")
		}
		if _, e := time.Parse("2006-01-02", ep.Airdate); e == nil {
			v.AirDate = ep.Airdate
			if _, err := time.Parse(time.RFC3339, ep.Airstamp); err == nil {
				v.AirStamp = ep.Airstamp
			}
		}
		if v.Duration == 0 {
			v.Duration = float64(ep.Runtime) * 60
		}
		if genericTitle.MatchString(v.Title) && ep.Name != "" && !genericTitle.MatchString(ep.Name) {
			v.Title = ep.Name
		}
	}
}

// Preserve local job state and keep prior metadata if a provider is temporarily unavailable.
func updateEpisode(v *Video, f Video) {
	if v.StreamOnly != f.StreamOnly && strings.HasPrefix(f.URL, "https://tv.nrk.no/") {
		v.StreamOnly = f.StreamOnly
		if v.StreamOnly && (v.Status == "Available" || v.Status == "Failed" || v.Status == "Queued") {
			v.Status = "Streaming only"
		} else if !v.StreamOnly && v.Status == "Streaming only" {
			v.Status = "Available"
		}
	}
	if v.Locked {
		f.Title = ""
		f.SeasonName = ""
		f.Season = 0
		f.Episode = 0
	}
	if f.Title != "" && (v.Title == "" || !genericTitle.MatchString(f.Title) || genericTitle.MatchString(v.Title)) {
		v.Title = f.Title
	}
	if f.SVTID != "" {
		v.SVTID = f.SVTID
	}
	if f.SeasonName != "" {
		v.SeasonName = f.SeasonName
	}
	if f.Season != 0 {
		v.Season = f.Season
	}
	if f.Episode != 0 {
		v.Episode = f.Episode
	}
	if f.Summary != "" {
		v.Summary = f.Summary
	}
	if f.Expires != "" {
		v.Expires = f.Expires
	}
	if f.AirStamp != "" {
		v.AirStamp = f.AirStamp
	}
	if f.AirDate != "" {
		v.AirDate = f.AirDate
	}
	if f.Thumb != "" {
		v.Thumb = f.Thumb
	}
	if f.Duration > 0 {
		v.Duration = f.Duration
	}
	if f.URL != "" {
		v.URL = f.URL
	}
}

func svtExpiry(ctx context.Context, id string) string {
	if !safeID.MatchString(id) {
		return ""
	}
	raw, e := request(ctx, "https://api.svt.se/video/"+id, nil, "")
	if e != nil {
		return ""
	}
	var x struct{ Rights struct{ ValidTo time.Time } }
	if json.Unmarshal(raw, &x) != nil || x.Rights.ValidTo.IsZero() {
		return ""
	}
	return x.Rights.ValidTo.Format("2006-01-02")
}

// Empty fields release a manual override so a later lookup can fill it again.
func editIDs(c *Channel, imdb, tvdb, tmdb *string, year string) error {
	var d ShowDetails
	if c.Details != nil {
		d = *c.Details
	}
	if imdb != nil {
		if *imdb != "" && !movieID.MatchString(*imdb) {
			return fmt.Errorf("Use an IMDb ID like tt0099785")
		}
		if c.Kind == "Movies" {
			if err := movieFields(c, *imdb, year); err != nil {
				return err
			}
			if *imdb != d.Externals.IMDB {
				d = *c.Details
			} else {
				d.Premiered = year
			}
		}
		if *imdb != d.Externals.IMDB || c.Kind == "Movies" {
			d.ManualIMDb = *imdb != ""
		}
		d.Externals.IMDB = *imdb
	}
	for _, x := range []struct {
		raw    *string
		dest   *int
		manual *bool
	}{{tvdb, &d.Externals.TheTVDB, &d.ManualTVDB}, {tmdb, &d.Externals.TMDB, &d.ManualTMDB}} {
		if x.raw == nil {
			continue
		}
		n := 0
		if *x.raw != "" {
			var err error
			n, err = strconv.Atoi(*x.raw)
			if err != nil || n < 1 || n > 999999999 || strconv.Itoa(n) != *x.raw {
				return fmt.Errorf("TheTVDB and TheMovieDB IDs must be positive numbers")
			}
		}
		if n != *x.dest {
			*x.manual = n > 0
		}
		*x.dest = n
	}
	if c.Details != nil || d.Externals.IMDB != "" || d.Externals.TheTVDB > 0 || d.Externals.TMDB > 0 {
		c.Details = &d
	}
	return nil
}

func refreshedDetails(old, fresh *ShowDetails) *ShowDetails {
	if fresh == nil {
		return old
	}
	if old == nil {
		return fresh
	}
	d := *fresh
	if old.ManualIMDb {
		d.ManualIMDb = true
		d.Externals.IMDB = old.Externals.IMDB
	}
	if old.ManualTMDB {
		d.ManualTMDB = true
		d.Externals.TMDB = old.Externals.TMDB
	}
	if old.ManualTVDB {
		d.ManualTVDB = true
		d.Externals.TheTVDB = old.Externals.TheTVDB
	}
	return &d
}

func sameSeriesName(a, b string) bool {
	normalize := func(s string) string {
		return strings.Join(strings.Fields(strings.NewReplacer(",", " ", "–", " ", "-", " ", "_", " ").Replace(s)), " ")
	}
	return normalize(a) != "" && strings.EqualFold(normalize(a), normalize(b))
}
