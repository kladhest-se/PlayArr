package main

import (
	"context"
	"fmt"

	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (p Preferences) automatic(c Channel, v Video) bool {
	k := videoSource(c, v)
	r := p.Sources[k]
	if !c.Filter.accepts(v) || p.Disabled[k] || r.NoAuto || r.MaxAge > 0 && v.AirDate != "" && v.AirDate < time.Now().UTC().AddDate(0, 0, -r.MaxAge).Format(time.DateOnly) {
		return false
	}
	if strings.TrimSpace(r.Tags) == "" {
		return true
	}
	for _, want := range strings.Split(r.Tags, ",") {
		for _, tag := range strings.Split(c.Tags, ",") {
			if strings.TrimSpace(want) != "" && strings.EqualFold(strings.TrimSpace(tag), strings.TrimSpace(want)) {
				return true
			}
		}
	}
	return false
}
func (p Preferences) priority(c Channel, v Video) int {
	n := p.Sources[videoSource(c, v)].Priority
	if n == 0 {
		return 25
	}
	return n
}
func (c *Channel) queueMissing(fresh map[string]bool, prefs ...Preferences) {
	c.eachWanted(fresh, func(v *Video) { v.Status = "Queued" }, prefs...)
}

// A library snapshot has no newly discovered releases. Only refresh supplies fresh IDs.
func (c *Channel) eachWanted(fresh map[string]bool, visit func(*Video), prefs ...Preferences) {
	if !c.Monitor || c.Single || c.Mode == "Off" {
		return
	}
	first, latest := 999999, 0
	have := map[[2]int]bool{}
	for _, v := range c.Videos {
		if v.Season > 0 {
			first = min(first, v.Season)
		}
		latest = max(latest, v.Season)
		if v.Status == "Downloaded" || v.Status == "Queued" || v.Status == "Downloading" {
			have[[2]int{v.Season, v.Episode}] = true
		}
	}
	for i := range c.Videos {
		v := &c.Videos[i]
		if len(prefs) > 0 && !prefs[0].automatic(*c, *v) {
			continue
		}
		if v.Status != "Available" || v.Skipped || c.Watch != "" && !strings.Contains(","+c.Watch+",", ","+strconv.Itoa(v.Season)+",") {
			continue
		}
		switch c.Mode {
		case "All":
		case "Missing":
			if fresh[v.ID] {
				continue
			}
		case "Existing":
			continue
		case "Recent":
			if v.AirDate == "" || v.AirDate < time.Now().UTC().AddDate(0, 0, -30).Format(time.DateOnly) {
				continue
			}
		case "First season":
			if v.Season != first {
				continue
			}
		case "Pilot":
			if v.Season != first || v.Episode != 1 {
				continue
			}
		case "Latest season":
			if latest == 0 || latest != v.Season {
				continue
			}
		default:
			if !fresh[v.ID] && !(c.Mode == "Future" && len(prefs) > 0 && prefs[0].SaveExpiring && prefs[0].urgent(*v, time.Now())) {
				continue
			}
		}
		if v.Season > 0 && v.Episode > 0 {
			k := [2]int{v.Season, v.Episode}
			if have[k] {
				continue
			}
			have[k] = true
		}
		if v.Expires != "" && v.Expires < time.Now().UTC().Format(time.DateOnly) {
			continue
		}
		visit(v)
	}
}

func (p Preferences) urgent(v Video, now time.Time) bool {
	if p.ExpiryDays == 0 || v.Expires == "" {
		return false
	}
	zone, err := time.LoadLocation(p.Zone)
	if err != nil {
		zone = time.UTC
	}
	day := now.In(zone)
	return v.Expires >= day.Format(time.DateOnly) && v.Expires <= day.AddDate(0, 0, p.ExpiryDays).Format(time.DateOnly)
}
func (a *App) alertOnce(kind, key string, e Event) {
	res, err := a.db.Exec("INSERT OR IGNORE INTO alerts VALUES(?,?)", kind, key)
	if err != nil {
		return
	}
	if n, _ := res.RowsAffected(); n == 1 {
		a.event(kind, "Info", e.Channel+" · "+e.Title)
		a.connections().notify(e)
	}
}
func (a *App) expiryAlerts() {
	p := a.prefs()
	if !p.ExpiryAlerts {
		return
	}
	var events []Event
	a.Lock()
	for _, c := range a.channels {
		for _, v := range c.Videos {
			if !p.urgent(v, time.Now()) || v.Status == "Downloaded" || v.Status == "DRM" {
				continue
			}
			events = append(events, Event{"Expiry", c.Title, v.ID, v.Title + " expires " + v.Expires})
		}
	}
	a.Unlock()
	for _, e := range events {
		a.alertOnce("Expiry", e.Video+e.Title, e)
	}
}

var movieSuffix = regexp.MustCompile("(?i)([.][0-9]{4})?[.]tt[0-9]{7,10}$")
var suffix = regexp.MustCompile(`(?i)\s*(?:\([0-9]{4}\)\s*)?(?:\{(?:imdb|tmdb|tvdb)-[^}]+\})?$`)

func folderTitle(folder string) string {
	return strings.TrimSpace(strings.NewReplacer(".", " ", "_", " ").Replace(suffix.ReplaceAllString(movieSuffix.ReplaceAllString(folder, ""), "")))
}
func exactHit(hits []Hit, title string) string {
	var link string
	for _, h := range hits {
		if words(h.Title) == words(title) {
			if link != "" && link != h.URL {
				return ""
			}
			link = h.URL
		}
	}
	return link
}

// Catalogue hits are suggestions. Never assign a folder or start monitoring from a title alone.
func (a *App) discover() (int, int) {
	type target struct{ root, folder, title string }
	started := time.Now().Unix()
	var list []target
	existing := map[target]Channel{}
	unreadable := 0
	for _, r := range a.availableRoots() {
		if r.Problem != "" && r.Kind != "Content Creators" {
			unreadable++
			continue
		}
		if r.Kind == "Content Creators" {
			continue
		}
		for _, f := range r.Folders {
			list = append(list, target{r.Path, f, folderTitle(f)})
		}
	}
	a.Lock()
	for _, c := range a.channels {
		if !c.Single && serviceName(c) != "YouTube" {
			t := target{c.Base, c.Folder, c.Title}
			list = append(list, t)
			existing[t] = c
		}
	}
	a.Unlock()
	found, failed := 0, unreadable
	var alerts []string
	for _, service := range []string{"SVT Play", "TV4 Play"} {
		if a.prefs().Disabled[service] || a.prefs().Sources[service].NoAuto {
			continue
		}
		for _, t := range list {
			if len(t.title) < 2 || len(t.title) > 150 {
				continue
			}
			hits, err := search(context.Background(), service, t.title)
			if err != nil {
				failed++
				break
			}
			link := exactHit(hits, t.title)
			var previous string
			a.db.QueryRow("SELECT url FROM availability WHERE root=? AND folder=? AND service=?", t.root, t.folder, service).Scan(&previous)
			if _, err = a.db.Exec("INSERT OR REPLACE INTO availability VALUES(?,?,?,?,?)", t.root, t.folder, service, link, time.Now().Unix()); err != nil {
				failed++
				break
			}
			if link != "" {
				found++
				if c, ok := existing[t]; ok && a.prefs().CrossService && c.Monitor && c.Kind == "TV Shows" && c.Guide > 0 && service != serviceName(c) && (service != "TV4 Play" || a.connections().TV4Token != "") {
					other, err := provider(context.Background(), link, c.Kind, false)
					if err != nil || a.addAlternate(c.ID, other) != nil {
						failed++
					}
				}
				if previous != link {
					a.event("Discovery", "Info", t.title+" · "+service+" · "+link)
					if a.prefs().DiscoveryAlerts {
						alerts = append(alerts, t.title+" ("+service+")")
					}
				}
			}
		}
	}
	if failed == 0 {
		a.db.Exec("DELETE FROM availability WHERE checked<?", started)
	}
	if len(alerts) > 0 {
		title := strings.Join(alerts[:min(5, len(alerts))], ", ")
		if len(alerts) > 5 {
			title += fmt.Sprintf(" and %d more", len(alerts)-5)
		}
		a.connections().notify(Event{"Availability", "Library Import", "", title})
	}
	return found, failed
}
func (a *App) providerState() map[string]any {
	a.Lock()
	var speeds []string
	for _, speed := range a.speeds {
		speeds = append(speeds, speed)
	}
	sort.Strings(speeds)
	speed := strings.Join(speeds, " / ")
	auth := a.links.TV4Token != ""
	expires := tokenExpiration(a.links.TV4Token)
	status := map[string]string{}
	for k, v := range a.checks {
		status[k] = v
	}
	root := a.storage.Media
	a.Unlock()
	history := a.serviceHistory()
	refresh := map[string]time.Time{}
	for _, name := range []string{"SVT Play", "TV4 Play"} {
		if x, ok := catalogue.Load(name); ok {
			refresh[name] = x.(snapshot).at
		}
	}
	var matches []map[string]string
	rows, err := a.db.Query("SELECT folder,service,url FROM availability WHERE url<>'' ORDER BY checked DESC LIMIT 100")
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var f, s, u string
			if rows.Scan(&f, &s, &u) == nil {
				matches = append(matches, map[string]string{"Folder": f, "Service": s, "URL": u})
			}
		}
	}
	return map[string]any{"History": history, "Expires": expires, "Pacing": pacingStatus(), "Checks": status, "Token": auth, "Catalogue": refresh, "Speed": speed, "Free": disk(root).Free, "Matches": matches}
}
func (a *App) recordCheck(name, state string) {
	a.Lock()
	defer a.Unlock()
	if a.checks == nil {
		a.checks = map[string]string{}
	}
	if name != "Playback" {
		level := "Info"
		if state != "Reachable" {
			level = "Error"
		}
		a.event("Check "+name, level, state)
	}
	a.checks[name] = fmt.Sprintf("%s · %s", state, time.Now().Format("15:04 MST"))
}

// A secondary catalogue is never allowed to replace a primary episode.
func (a *App) addAlternate(id string, other Channel) error {
	a.Lock()
	defer a.Unlock()
	if !a.sys.Pref.CrossService || other.Kind != "TV Shows" || other.Guide == 0 {
		return nil
	}
	for i := range a.channels {
		c := &a.channels[i]
		if c.ID != id || !c.Monitor || c.Guide != other.Guide || serviceName(*c) == serviceName(other) {
			continue
		}
		next := *c
		next.Videos = append([]Video(nil), c.Videos...)
		seen := map[[2]int]bool{}
		ids := map[string]bool{}
		for _, v := range c.Videos {
			seen[[2]int{v.Season, v.Episode}] = true
			ids[v.ID] = true
		}
		fresh := map[string]bool{}
		for _, v := range other.Videos {
			k := [2]int{v.Season, v.Episode}
			if v.Status != "Available" || v.Season < 1 || v.Episode < 1 || seen[k] || ids[v.ID] {
				continue
			}
			next.Videos = append(next.Videos, v)
			fresh[v.ID] = true
			ids[v.ID] = true
			seen[k] = true
		}
		if len(fresh) == 0 {
			return nil
		}
		if err := a.scan(&next, false); err != nil {
			return err
		}
		next.queueMissing(fresh, a.sys.Pref)
		*c = next
		if err := a.save(); err != nil {
			return err
		}
		a.event("Discovery", "Info", fmt.Sprintf("%s · %d more episodes on %s", c.Title, len(fresh), serviceName(other)))
		break
	}
	return nil
}

// Automatic rules skip videos held by another subscription. A manual request
// can still create an intentional second copy.
func (a *App) queueUnique(c *Channel, fresh map[string]bool) {
	if !c.Monitor || c.Single || serviceName(*c) != "YouTube" {
		c.queueMissing(fresh, a.sys.Pref)
		return
	}
	held := map[string]bool{}
	for _, other := range a.channels {
		if other.ID == c.ID || serviceName(other) != "YouTube" {
			continue
		}
		for _, v := range other.Videos {
			if v.Status == "Downloaded" || v.Status == "Queued" || v.Status == "Downloading" {
				held[v.ID] = true
			}
		}
	}
	blocked := []int{}
	for i, v := range c.Videos {
		if held[v.ID] && !v.Skipped {
			blocked = append(blocked, i)
			c.Videos[i].Skipped = true
		}
	}
	c.queueMissing(fresh, a.sys.Pref)
	for _, i := range blocked {
		c.Videos[i].Skipped = false
	}
}
