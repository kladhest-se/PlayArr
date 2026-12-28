package main

import (
	"errors"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type MonitorFilter struct {
	Include, Exclude, Since string
	MinMinutes, MaxMinutes  int
}

func (f MonitorFilter) valid() bool {
	if f.MinMinutes < 0 || f.MaxMinutes < 0 || f.MaxMinutes > 0 && f.MaxMinutes < f.MinMinutes {
		return false
	}
	if f.Since != "" {
		if _, e := time.Parse(time.DateOnly, f.Since); e != nil {
			return false
		}
	}
	for _, s := range []string{f.Include, f.Exclude} {
		if len(s) > 256 {
			return false
		}
		if _, e := regexp.Compile("(?i)" + s); e != nil {
			return false
		}
	}
	return true
}
func (f MonitorFilter) accepts(v Video) bool {
	if f.Since != "" && v.AirDate < f.Since || v.Duration < float64(f.MinMinutes)*60 || f.MaxMinutes > 0 && (v.Duration <= 0 || v.Duration > float64(f.MaxMinutes)*60) {
		return false
	}
	if f.Include != "" {
		if ok, _ := regexp.MatchString("(?i)"+f.Include, v.Title); !ok {
			return false
		}
	}
	if f.Exclude != "" {
		if ok, _ := regexp.MatchString("(?i)"+f.Exclude, v.Title); ok {
			return false
		}
	}
	return true
}

func (r SourceRule) allowedAt(now time.Time) bool {
	h := now.Hour()
	if r.Paused {
		return false
	}
	if r.FromHour == r.ToHour {
		return true
	}
	if r.FromHour < r.ToHour {
		return h >= r.FromHour && h < r.ToHour
	}
	return h >= r.FromHour || h < r.ToHour
}

type LibraryAction struct {
	ApplyProfile, ApplyTag, ApplyFavorite string
	Order                                 [][2]string
	Op, Channel, Video, Title             string
	IDs                                   []string
	Season, Episode                       int
}

func (a *App) applyAction(q LibraryAction) error {
	a.Lock()
	defer a.Unlock()
	stale := errors.New("Selection changed. Refresh and try again.")
	if q.Op == "sort" {
		indexed := map[[2]string]*Video{}
		sources := map[[2]string]string{}
		for _, c := range a.channels {
			for j := range c.Videos {
				v := &c.Videos[j]
				if v.Status == "Queued" {
					key := [2]string{c.ID, v.ID}
					indexed[key] = v
					sources[key] = videoSource(c, *v)
				}
			}
		}
		for _, key := range q.Order {
			if indexed[key] == nil || sources[key] != sources[q.Order[0]] {
				return stale
			}
		}
		rank := time.Now().UnixMicro()
		for j, key := range q.Order {
			indexed[key].Rank = rank - int64(j)
		}
		return a.save()
	}
	if q.Op == "titles" {
		if len(q.IDs) == 0 {
			return errors.New("Select at least one title")
		}
		if len(q.ApplyTag) > 80 || strings.Contains(q.ApplyTag, ",") || a.sys.Pref.profile(q.ApplyProfile).Name == "" {
			return errors.New("Check the profile and enter a single tag")
		}
		ids := map[string]bool{}
		for _, id := range q.IDs {
			ids[id] = true
		}
		var chosen []*Channel
		for i := range a.channels {
			c := &a.channels[i]
			if ids[c.ID] && !c.Single {
				chosen = append(chosen, c)
			}
		}
		if len(chosen) != len(ids) {
			return stale
		}
		for _, c := range chosen {
			if q.ApplyProfile != "" {
				c.Profile = q.ApplyProfile
			}
			if q.ApplyFavorite == "Favourite" || q.ApplyFavorite == "Clear favourite" {
				c.Favorite = q.ApplyFavorite == "Favourite"
			}
			if q.ApplyTag != "" {
				exists := false
				for _, t := range strings.Split(c.Tags, ",") {
					if strings.EqualFold(strings.TrimSpace(t), q.ApplyTag) {
						exists = true
					}
				}
				if !exists {
					c.Tags = strings.Trim(c.Tags+", "+q.ApplyTag, ", ")
				}
			}
		}
		return a.save()
	}
	for i := range a.channels {
		c := &a.channels[i]
		if c.ID != q.Channel {
			continue
		}
		if q.Op == "bulk" {
			ids := map[string]bool{}
			for _, id := range q.IDs {
				ids[id] = true
			}
			var jobs []*Video
			for j := range c.Videos {
				v := &c.Videos[j]
				if ids[v.ID] && (v.Status == "Available" || v.Status == "Failed") && !a.sys.Pref.Disabled[videoSource(*c, *v)] {
					jobs = append(jobs, v)
				}
			}
			if len(jobs) == 0 || len(jobs) != len(ids) {
				return stale
			}
			for _, v := range jobs {
				v.Status = "Queued"
				v.Skipped = false
				v.Error = ""
				v.Progress = 0
				v.Attempts = 0
				v.NextTry = 0
				v.Hold = false
			}
			return a.save()
		}
		for j := range c.Videos {
			v := &c.Videos[j]
			if v.ID != q.Video {
				continue
			}
			switch q.Op {
			case "stop":
				cancel := a.stops[[2]string{c.ID, v.ID}]
				if cancel == nil || v.Status != "Downloading" {
					return stale
				}
				cancel()
				return nil
			case "hold", "resume", "first":
				if v.Status == "Downloading" && q.Op != "first" {
					proc := a.transfers[[2]string{c.ID, v.ID}]
					if proc == nil || (!v.Hold && v.Stage != "Downloading") {
						return stale
					}
					sig := syscall.SIGSTOP
					if q.Op == "resume" {
						sig = syscall.SIGCONT
					}
					if err := proc.Signal(sig); err != nil {
						return err
					}
					v.Hold = q.Op == "hold"
					return nil
				}
				if v.Status != "Queued" {
					return stale
				}
				if q.Op == "first" {
					v.Rank = time.Now().UnixNano() / 1000
				} else {
					v.Hold = q.Op == "hold"
					if !v.Hold {
						v.NextTry = 0
					}
				}
			case "map", "season", "unlock":
				if c.Kind != "TV Shows" || v.Status == "Downloading" {
					return stale
				}
				if q.Op == "unlock" {
					v.Locked = false
					break
				}
				if q.Season < 0 || q.Season > 9999 || q.Episode < 1 || q.Episode > 99999 || strings.TrimSpace(q.Title) == "" || len(q.Title) > 512 {
					return errors.New("Check the episode title and numbers")
				}
				previous := v.Season
				if q.Op == "season" && previous == 0 {
					return errors.New("Choose a numbered season")
				}
				for k := range c.Videos {
					other := &c.Videos[k]
					if other == v {
						continue
					}
					if q.Op == "season" && other.Season == previous && other.Status == "Downloading" {
						return stale
					}
					if other.Season == q.Season && (q.Op == "season" && previous != q.Season || q.Op == "map" && other.Episode == q.Episode) {
						return errors.New("That number is already in use")
					}
				}
				if q.Op == "season" {
					for k := range c.Videos {
						other := &c.Videos[k]
						if other.Season == previous {
							other.Season = q.Season
							other.SeasonName = ""
							other.Locked = true
						}
					}
				} else {
					v.Season = q.Season
					v.SeasonName = ""
					v.Episode = q.Episode
					v.Title = strings.TrimSpace(q.Title)
					v.Locked = true
				}
			default:
				return stale
			}
			return a.save()
		}
	}
	return stale
}
