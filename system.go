package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

const release = "0.1-0099"

type Profile struct {
	AutoUpgrade                                  bool
	Improvement                                  int
	FPS                                          int
	HDR                                          string
	Name, Codec, Container, Audio, Subs          string
	Min, Max, Size, Rate, CodecScore, AudioScore int
	AutoSubs, External, Notify                   bool
}
type SourceRule struct {
	YouTubeCache, YouTubeLookupGap, PreviewCache     *int `json:",omitempty"`
	YouTubeDelay                                     *int `json:",omitempty"`
	Cooldown                                         int
	Paused                                           bool
	FromHour, ToHour, Retries, RetryMinutes, RateKiB int
	NoSearch, NoAuto, NoUpgrades                     bool
	Priority, MaxAge, Parallel                       int
	Tags                                             string
}
type Preferences struct {
	CompatibilityDefaults, ResolutionDefaults               bool
	SeriesDirectory, MovieDirectory, CreatorDirectory       string
	SaveArt, CleanSeasons                                   bool
	DailyTemplate, DocumentaryTemplate                      string
	RecycleDays                                             int
	WriteNFO                                                bool
	SubtitleLanguages                                       string
	MinMiB                                                  int
	VerifyOutput                                            bool
	DownloadSubtitles                                       *bool
	Sources                                                 map[string]SourceRule
	Disabled                                                map[string]bool
	Recreate, UnmonitorDeleted                              bool
	SetPermissions, RelativeDates, TwelveHour               bool
	AddedServices                                           map[string]bool
	FolderMode, FileMode, MediaUser, MediaGroup, DateFormat string
	CrossService                                            bool
	PeakRate, PeakStart, PeakEnd                            int
	DiscoveryAlerts, SaveExpiring, ExpiryAlerts             bool
	ExpiryDays                                              int
	Labels, Provider                                        map[string]string
	Feed                                                    string
	MovieTemplate, CreatorTemplate                          string
	Name, Zone, Hosts, Base, Template, Default, Level       string
	Seasons, Compact                                        bool
	LogDays, Keep, Reserve                                  int
	Profiles                                                []Profile
	Minutes                                                 map[string]int
}
type Task struct {
	Last, Next       time.Time
	Running          bool
	Result, Duration string
}
type Session struct {
	Until time.Time
	User  string
}
type System struct {
	Pref     Preferences
	Tasks    map[string]Task
	Sessions map[string]Session
	Started  time.Time
}

func defaults() Preferences {
	p := Preferences{CompatibilityDefaults: true, ResolutionDefaults: true, ExpiryDays: 7, Labels: map[string]string{"480p": "480p", "720p": "720p", "1080p": "1080p", "2160p": "2160p"}, Provider: map[string]string{}, Name: "PlayArr", Zone: "Europe/Stockholm", CreatorTemplate: "{date} - {title}", Template: tvFormat, Default: "Best available", Level: "Info", LogDays: 14, Keep: 28, Reserve: 1, Seasons: false, Minutes: map[string]int{"YouTube": 30, "SVT Play": 60, "TV4 Play": 60, "Metadata": 1440, "Scan": 720, "Health": 15, "Backup": 10080, "Expiry": 720, "Updates": 1440, "Upgrades": 1440}}
	for _, src := range publicSources {
		p.Minutes[src.name] = 60
	}
	for _, x := range []Profile{{Name: p.Default}, {Name: "Up to 720p", Max: 720}, {Name: "Up to 1080p", Max: 1080}, {Name: "Up to 2160p", Max: 2160}, {Name: "Audio only", Container: "audio"}} {
		if x.Container == "" {
			x.Container = "mp4"
		}
		p.Profiles = append(p.Profiles, x)
	}
	return p
}

// Keep legacy names intact because channels and providers reference them.
func (p *Preferences) ensureAudioProfile() {
	for _, x := range p.Profiles {
		if x.Container == "audio" {
			return
		}
	}
	name := "Audio only"
	for p.profile(name).Name != "" {
		name += " (M4A)"
	}
	p.Profiles = append(p.Profiles, Profile{Name: name, Container: "audio"})
}

func (p Preferences) sameAudioProfiles(next Preferences) bool {
	for _, pair := range [][2]Preferences{{p, next}, {next, p}} {
		for _, x := range pair[0].Profiles {
			if x.Container == "audio" && pair[1].profile(x.Name) != x {
				return false
			}
		}
	}
	return true
}

func (p Preferences) profile(name string) Profile {
	if name == "" {
		name = p.Default
	}
	for _, x := range p.Profiles {
		if x.Name == name {
			return x
		}
	}
	return Profile{}
}
func (p Preferences) valid() bool {
	for _, pattern := range []string{p.SeriesDirectory, p.MovieDirectory, p.CreatorDirectory} {
		if pattern != "" && (!strings.Contains(pattern, "{title}") || strings.ContainsAny(pattern, "/\\") || len(pattern) > 150 || strings.ContainsAny(strings.NewReplacer("{title}", "", "{year}", "", "{tvdb}", "", "{imdb}", "", "{tmdb}", "").Replace(pattern), "{}")) {
			return false
		}
	}
	if p.SubtitleLanguages != "" && !regexp.MustCompile(`^[a-zA-Z]{2,3}(-[a-zA-Z0-9]+)*(,[a-zA-Z]{2,3}(-[a-zA-Z0-9]+)*)*$`).MatchString(p.SubtitleLanguages) {
		return false
	}
	if !validPeak(p.PeakRate, p.PeakStart, p.PeakEnd) || p.RecycleDays < 0 || p.RecycleDays > 365 || p.MinMiB < 0 || p.MinMiB > 1000000 {
		return false
	}
	if p.ExpiryDays != 0 && p.ExpiryDays != 1 && p.ExpiryDays != 3 && p.ExpiryDays != 7 {
		return false
	}
	if _, e := time.LoadLocation(p.Zone); e != nil {
		return false
	}
	if p.Base == "/api" || p.Base == "/logout" || p.Zone == "" || p.Zone == "Local" || p.Name == "" || p.Template == "" || p.LogDays < 1 || p.Keep < 1 || p.Reserve < 0 || p.Reserve > 100000 || p.LogDays > 3650 || p.Keep > 3650 || !regexp.MustCompile("^(/[a-zA-Z0-9_-]+)*$").MatchString(p.Base) || p.profile("").Name == "" {
		return false
	}
	seen := map[string]bool{}
	for _, x := range p.Profiles {
		if !regexp.MustCompile("^[a-zA-Z0-9-]*$").MatchString(x.Audio) || x.Improvement < 0 || x.Improvement > 4320 || x.FPS < 0 || x.FPS > 240 || x.Name == "" || seen[x.Name] || x.Min < 0 || x.Max < 0 || x.Max > 0 && x.Min > x.Max || x.Size < 0 || x.Rate < 0 || !regexp.MustCompile("^(mkv|mp4|audio)$").MatchString(x.Container) || !regexp.MustCompile("^(h264|hevc|vp9|av1)?$").MatchString(x.Codec) || !regexp.MustCompile("^[a-zA-Z0-9,-]*$").MatchString(x.Audio+x.Subs) {
			return false
		}
		seen[x.Name] = true
	}
	for _, r := range p.Sources {
		if !r.validLookups() {
			return false
		}
		if r.YouTubeDelay != nil && (*r.YouTubeDelay < 0 || *r.YouTubeDelay > 3600) {
			return false
		}
		if r.Cooldown < 0 || r.Cooldown > 1440 || r.FromHour < 0 || r.FromHour > 23 || r.ToHour < 0 || r.ToHour > 23 || r.Retries < 0 || r.Retries > 10 || r.RetryMinutes < 0 || r.RetryMinutes > 1440 || r.RateKiB < 0 || r.RateKiB > 10000000 || r.Parallel < 0 || r.Parallel > 4 || r.Priority < 0 || r.Priority > 50 || r.MaxAge < 0 || r.MaxAge > 36500 {
			return false
		}
	}
	for _, name := range p.Provider {
		if p.profile(name).Name == "" {
			return false
		}
	}
	if p.Feed != "" && !strings.HasPrefix(p.Feed, "https://") {
		return false
	}
	for k := range defaults().Minutes {
		if n, ok := p.Minutes[k]; !ok || n < 0 || n > 525600 {
			return false
		}
	}
	return len(p.Minutes) == len(defaults().Minutes)
}
func (a *App) initSystem() {
	a.sys = System{Pref: defaults(), Tasks: map[string]Task{}, Sessions: map[string]Session{}, Started: time.Now()}
	if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS prefs(id INTEGER PRIMARY KEY,data BLOB);CREATE TABLE IF NOT EXISTS events(stamp INTEGER, component TEXT,level TEXT,message TEXT)"); err != nil {
		panic(err)
	}
	var b []byte
	if a.db.QueryRow("SELECT data FROM prefs WHERE id=1").Scan(&b) == nil {
		p := Preferences{ExpiryDays: 7, Minutes: map[string]int{}}
		for _, src := range publicSources {
			p.Minutes[src.name] = 60
		}
		if json.Unmarshal(b, &p) == nil && p.valid() {
			// Normalize the old factory labels without changing custom names or files.
			for key, label := range defaults().Labels {
				if p.Labels[key] == "WEB-DL-"+key {
					p.Labels[key] = label
				}
			}
			p.upgradeVideoDefaults()
			p.ensureAudioProfile()
			a.sys.Pref = p
		}
	}
	a.schedule()
	a.sys.Pref.setCooldown()
	a.sys.Pref.Sources["YouTube"].applyLookups()
	a.event("System", "Info", "Started PlayArr "+release)
}
func (a *App) schedule() {
	for k, m := range a.sys.Pref.Minutes {
		t := a.sys.Tasks[k]
		t.Next = time.Now().Add(time.Duration(m) * time.Minute)
		if m == 0 {
			t.Next = time.Time{}
		}
		a.sys.Tasks[k] = t
	}
}
func (a *App) event(component, level, msg string) {
	a.db.Exec("INSERT INTO events VALUES(?,?,?,?)", time.Now().Unix(), component, level, msg)
}
func (a *App) events() []map[string]any {
	rows, e := a.db.Query("SELECT * FROM events ORDER BY rowid DESC LIMIT 1000")
	if e != nil {
		return nil
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var t int64
		var c, l, m string
		if rows.Scan(&t, &c, &l, &m) == nil {
			out = append(out, map[string]any{"Time": t, "Component": c, "Level": l, "Message": m})
		}
	}
	return out
}
func (a *App) prefs() Preferences { a.Lock(); defer a.Unlock(); return a.sys.Pref }
func (a *App) tick() {
	for range time.Tick(time.Minute) {
		a.Lock()
		var due []string
		for k, t := range a.sys.Tasks {
			if !t.Next.IsZero() && time.Now().After(t.Next) && !t.Running {
				due = append(due, k)
			}
		}
		a.Unlock()
		for _, k := range due {
			a.runTask(k, true)
		}
	}
}
func serviceName(c Channel) string {
	if s, page := publicPage(c.Source); page != "" {
		return s.name
	}
	source := strings.ToLower(strings.TrimSpace(c.Source))
	if strings.HasPrefix(source, svt) || strings.HasPrefix(source, "https://svtplay.se/") {
		return "SVT Play"
	}
	if strings.HasPrefix(source, tv4) || strings.HasPrefix(source, "https://tv4play.se/") {
		return "TV4 Play"
	}
	return "YouTube"
}
func (a *App) run(k string) bool { return a.runTask(k, false) }
func (a *App) runTask(k string, automatic bool) bool {
	a.Lock()
	t, ok := a.sys.Tasks[k]
	if !ok || t.Running {
		a.Unlock()
		return false
	}
	t.Running = true
	a.sys.Tasks[k] = t
	a.Unlock()
	go func() {
		start := time.Now()
		result, err := a.task(k)
		if k == "Backup" && err == nil {
			suffix := ".manual"
			if automatic {
				suffix = ".daily"
			}
			_ = os.WriteFile(filepath.Join(a.config, "backups", result+suffix), nil, 0600)
		}
		a.recordTask(k, start, err != nil)
		level := "Info"
		if err != nil {
			result = err.Error()
			level = "Error"
		}
		a.event(k, level, result)
		a.Lock()
		defer a.Unlock()
		t = a.sys.Tasks[k]
		t.Last = time.Now()
		t.Duration = time.Since(start).Round(time.Millisecond).String()
		t.Result = result
		t.Running = false
		if m := a.sys.Pref.Minutes[k]; m > 0 {
			t.Next = t.Last.Add(time.Duration(m) * time.Minute)
		}
		a.sys.Tasks[k] = t
	}()
	return true
}
func (a *App) task(k string) (string, error) {
	p := a.prefs()
	switch k {
	case "Upgrades":
		return a.upgrades()
	case "Updates":
		tools := downloaderVersions()
		if p.Feed == "" {
			info, e := a.releaseFeed(context.Background(), "checkUpdates", "")
			if e != nil {
				return tools, e
			}
			selected := info.Options[info.Target]
			if selected == "" {
				if len(info.Errors) == 0 || strings.Contains(info.Errors[0], "404") {
					return "No public version for " + info.Target + " · " + tools, nil
				}
				return tools, fmt.Errorf("No matching GitHub version for %s · %v", info.Target, info.Errors)
			}
			return info.Target + " · " + selected + " · " + tools, nil
		}
		b, e := request(context.Background(), p.Feed, nil, "")
		if e != nil {
			return "", errors.New("Unable to read update feed")
		}
		var u struct{ Version, Notes string }
		if json.Unmarshal(b, &u) != nil || u.Version == "" {
			return "", errors.New("Invalid update feed")
		}
		return u.Version + " · " + u.Notes + " · " + tools, nil
	case "Backup":
		dir := filepath.Join(a.config, "backups")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		name := time.Now().UTC().Format("20060102-150405") + ".sqlite"
		if _, e := a.db.Exec("VACUUM INTO ?", filepath.Join(dir, name)); e != nil {
			return "", e
		}
		for _, f := range a.backups() {
			if d, e := time.Parse("20060102-150405.sqlite", f); e == nil && time.Since(d) > 24*time.Hour*time.Duration(p.Keep) {
				if os.Remove(filepath.Join(dir, f)) == nil {
					for _, suffix := range []string{".daily", ".manual", ".update", ".restore"} {
						os.Remove(filepath.Join(dir, f+suffix))
					}
				}
			}
		}
		return name, nil
	case "Health":
		if exp := tokenExpiration(a.connections().TV4Token); p.ExpiryAlerts && exp > 0 && exp <= time.Now().Add(72*time.Hour).Unix() {
			a.alertOnce("Token", fmt.Sprint(exp), Event{"Expiry", "TV4 Play", "", "Playback token expires " + time.Unix(exp, 0).Format(time.RFC3339)})
		}
		a.recycleDue(time.Now().Unix())
		a.recycle("", "", time.Now().Unix())
		for name, link := range checkPages() {
			if p.Disabled[name] {
				continue
			}
			if _, err := request(context.Background(), link, nil, ""); err != nil {
				a.recordCheck(name, "Unreachable")
			} else {
				a.recordCheck(name, "Reachable")
			}
		}
		a.db.Exec("DELETE FROM events WHERE stamp < ?", time.Now().AddDate(0, 0, -p.LogDays).Unix())
		_, issues := a.health()
		if len(issues) > 0 {
			return "", errors.New(strings.Join(issues, " · "))
		}
		return "All checks passed", nil
	}
	a.Lock()
	items := append([]Channel(nil), a.channels...)
	a.Unlock()
	n, failed := 0, 0
	for _, c := range items {
		if k == "Scan" {
			a.Lock()
			for i := range a.channels {
				item := &a.channels[i]
				if item.ID == c.ID {
					if e := a.scan(item, false); e != nil {
						failed++
					} else {
						a.queueUnique(item, nil)
						n++
					}
					break
				}
			}
			a.Unlock()
			continue
		}
		if a.prefs().Disabled[serviceName(c)] || c.Single || k == "Expiry" && serviceName(c) != "SVT Play" || k != "Expiry" && k != "Metadata" && (!c.Monitor || serviceName(c) != k) {
			continue
		}
		link := c.Source
		if link == "" {
			link = c.ID
		}
		next, e := provider(withFolder(context.Background(), c.Folder), link, c.Kind, false)
		if e == nil && k == "Expiry" && serviceName(c) == "SVT Play" {
			for i, v := range next.Videos {
				if v.SVTID != "" && v.Expires == "" {
					next.Videos[i].Expires = svtExpiry(context.Background(), v.SVTID)
					time.Sleep(150 * time.Millisecond)
				}
			}
		}
		if e != nil || next.ID != c.ID {
			failed++
			continue
		}
		if k == "Metadata" && c.Kind == "Movies" {
			id, year := "", ""
			if c.Details != nil {
				id = c.Details.Externals.IMDB
				year = c.Details.Premiered
			}
			next.Details = c.Details
			_ = a.movieInfo(context.Background(), &next, id, year)
		}
		op := "refresh"
		if k == "Metadata" || k == "Expiry" {
			op = "metadata"
		}
		if a.change(op, next, "", false) != nil {
			failed++
		} else {
			n++
		}
	}
	if k == "Expiry" {
		a.expiryAlerts()
	}
	if k == "Scan" {
		found, fail := a.discover()
		failed += fail
		a.event("Discovery", "Info", fmt.Sprintf("%d catalogue matches", found))
		a.inspectFiles()
		a.Lock()
		err := a.save()
		a.Unlock()
		if err != nil {
			return "", err
		}
	}
	if failed > 0 {
		return "", fmt.Errorf("%d processed, %d failed", n, failed)
	}
	return fmt.Sprintf("%d processed", n), nil
}
func (a *App) backups() []string {
	files, _ := os.ReadDir(filepath.Join(a.config, "backups"))
	var names []string
	for _, f := range files {
		if f.Type().IsRegular() && regexp.MustCompile(`^[0-9]{8}-[0-9]{6}\.sqlite$`).MatchString(f.Name()) {
			names = append(names, f.Name())
		}
	}
	return names
}

type Disk struct {
	Name, Path  string
	Free, Total uint64
}

func disk(path string) Disk {
	d := Disk{Path: path}
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) == nil {
		d.Free = uint64(s.Bavail) * uint64(s.Bsize)
		d.Total = uint64(s.Blocks) * uint64(s.Bsize)
	}
	return d
}
func (a *App) health() ([]Disk, []string) {
	a.Lock()
	s := a.storage
	p := a.sys.Pref
	a.Unlock()
	var disks []Disk
	var issues []string
	if os.Getenv("PLAYARR_DSM") == "1" {
		root := dsmShare()
		if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
			issues = append(issues, "DSM share download-playarr missing or inaccessible. Check Control Panel → Shared Folder and restart PlayArr in Package Center.")
		} else if syscall.Access(root, 7) != nil {
			issues = append(issues, "Grant the PlayArr package account read/write access to "+root+" in DSM Shared Folder permissions.")
		}
	}
	for _, r := range append(s.importRoots(), importRoot{Kind: "Temporary", Path: s.Temp}, importRoot{Kind: "Application", Path: a.config}) {
		d := disk(r.Path)
		d.Name = r.Kind
		disks = append(disks, d)
		if d.Total == 0 || syscall.Access(r.Path, 7) != nil {
			issues = append(issues, r.Kind+" · check read/write access for PlayArr on "+r.Path)
		} else if d.Free < uint64(p.Reserve)<<30 {
			issues = append(issues, r.Kind+" · low disk space")
		}
	}
	for _, tool := range []string{"yt-dlp", "svtplay-dl", "ffmpeg", "ffprobe", "deno"} {
		if state := videoToolStatus(tool); state != "" {
			issues = append(issues, tool+" · "+state)
		} else if _, e := exec.LookPath(tool); e != nil {
			issues = append(issues, tool+" unavailable")
		}
	}
	return disks, issues
}
func (a *App) system(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Days                                                     int
		NamingStyle                                              *string
		Command                                                  LibraryAction
		Filter                                                   *MonitorFilter
		Favorite                                                 *bool
		Root, Folder, Year                                       string
		IMDb, TVDB, TMDB                                         *string
		SeasonFolders                                            *bool
		Files                                                    []localFile
		KeepMonitoring                                           bool
		Action, Name, ID, Profile, Tags, Monitor, File, Revision string
		Season                                                   int
		Pref                                                     Preferences
	}
	fail := func(s string) { http.Error(w, s, 400) }
	if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 131072)).Decode(&q) != nil {
		fail("Invalid request")
		return
	}
	var out any = true
	switch q.Action {
	case "libraryAction":
		if e := a.applyAction(q.Command); e != nil {
			fail(e.Error())
			return
		}
	case "creatorTab":
		if err := a.creatorTab(r.Context(), q.ID, q.Name); err != nil {
			fail(err.Error())
			return
		}
	case "matches":
		result, err := choices(r.Context(), q.ID, q.Name)
		if err != nil {
			fail(err.Error())
			return
		}
		out = result
	case "overview":
		disks, issues := a.health()
		out = map[string]any{"Disks": disks, "Issues": issues}
	case "diagnostics":
		var result string
		if err := a.db.QueryRow("PRAGMA quick_check(1)").Scan(&result); err != nil {
			result = "Unavailable"
		}
		if result != "ok" {
			result = "Check failed"
		}
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		a.Lock()
		totals := map[string]int{}
		for _, c := range a.channels {
			for _, v := range c.Videos {
				totals[v.Status]++
			}
		}
		a.Unlock()
		out = map[string]any{"Version": release, "Platform": runtime.GOOS + "/" + runtime.GOARCH, "Go": runtime.Version(), "Database": result, "HeapBytes": mem.Alloc, "LogicalCPUs": runtime.NumCPU(), "Videos": totals}
	case "namingPaths":
		out = q.Pref.namingPaths(q.Name)
	case "namingExample":
		out = q.Pref.namingExample(q.Name)
	case "forgetMissing":
		if err := a.forgetMissing(q.ID, q.File); err != nil {
			fail(err.Error())
			return
		}
	case "restoreFile":
		if q.File == "" {
			fail("Choose a file")
			return
		}
		if err := a.recycle(q.ID, q.File, 0); err != nil {
			fail(err.Error())
			return
		}
	case "scheduleRecycle":
		if err := a.scheduleRecycle(q.ID, q.Name, q.Revision, q.Days); err != nil {
			fail(err.Error())
			return
		}
	case "removeVideo":
		if err := a.removeVideo(q.ID, q.Name, q.File, q.Revision); err != nil {
			fail(err.Error())
			return
		}
	case "providers":
		out = a.providerState()
	case "access":
		if a.prefs().Disabled["TV4 Play"] {
			fail("TV4 Play disabled")
			return
		}
		a.Lock()
		var test Video
		for _, c := range a.channels {
			for _, v := range c.Videos {
				if strings.HasPrefix(v.URL, tv4+"/video/") && v.Status != "DRM" {
					test = v
					break
				}
			}
		}
		a.Unlock()
		if test.ID == "" {
			fail("Add a TV4 title with an unprotected episode first")
			return
		}
		_, err := a.playback(r.Context(), test)
		if err != nil {
			a.recordCheck("Playback", err.Error())
		} else {
			a.recordCheck("Playback", "Access confirmed for "+test.Title)
		}
	case "provider":
		link := checkPages()[q.Name]
		if q.Name == "TVmaze" {
			link = "https://api.tvmaze.com/shows/1"
		}
		if link == "" {
			fail("Unknown provider")
			return
		}
		if _, e := request(r.Context(), link, nil, ""); e != nil {
			a.recordCheck(q.Name, "Unreachable")
			fail("Provider check failed")
			return
		}
		a.recordCheck(q.Name, "Reachable")
	case "port":
		if os.Getenv("PLAYARR_DSM") != "1" || !validPort(q.Name) {
			fail("Invalid DSM port")
			return
		}
		if err := setPort(a.config, os.Getenv("SYNOPKG_PKGDEST"), q.Name); err != nil {
			fail("Could not save this port. Check availability and launcher permissions.")
			return
		}
	case "rename":
		if e := a.applyNames(q.ID, q.Files, q.Folder, q.Name, q.Root); e != nil {
			fail(e.Error())
			return
		}
	case "save":
		if q.Pref.SetPermissions {
			if _, _, err := q.Pref.mediaMode(); err != nil {
				fail(err.Error())
				return
			}
		}
		if !q.Pref.valid() || !allowed(q.Pref.Hosts, r.Host) {
			fail("Check profile limits, intervals, URL base, timezone and allowed hosts. Include the current host.")
			return
		}
		a.Lock()
		defer a.Unlock()
		if !a.sys.Pref.sameAudioProfiles(q.Pref) {
			fail("Audio profiles are read-only.")
			return
		}
		for _, c := range a.channels {
			if q.Pref.profile(c.Profile).Name == "" {
				fail("Profile in use")
				return
			}
		}
		b, _ := json.Marshal(q.Pref)
		if _, e := a.db.Exec("INSERT OR REPLACE INTO prefs VALUES(1,?)", b); e != nil {
			fail("Save failed")
			return
		}
		a.sys.Pref = q.Pref
		q.Pref.setCooldown()
		q.Pref.Sources["YouTube"].applyLookups()
		a.schedule()
		a.event("Settings", "Info", "Preferences saved")
	case "item":
		a.Lock()
		defer a.Unlock()
		if a.sys.Pref.profile(q.Profile).Name == "" {
			fail("Unknown profile")
			return
		}
		for i := range a.channels {
			c := &a.channels[i]
			if c.ID != q.ID {
				continue
			}

			if !q.KeepMonitoring {
				switch q.Monitor {
				case "Off", "Future", "All", "Missing", "First season", "Pilot", "Recent", "Existing", "Latest season":
				default:
					fail("Invalid monitoring mode")
					return
				}
			}
			next := *c
			if (next.Kind == "Movies" || next.Kind == "TV Shows") && (q.IMDb != nil || q.TVDB != nil || q.TMDB != nil) {
				if err := editIDs(&next, q.IMDb, q.TVDB, q.TMDB, q.Year); err != nil {
					fail(err.Error())
					return
				}
			}
			if q.Filter != nil {
				if !q.Filter.valid() {
					fail("Invalid date, duration range or title pattern")
					return
				}
				next.Filter = *q.Filter
			}
			if q.Favorite != nil {
				next.Favorite = *q.Favorite
			}
			if q.NamingStyle != nil && next.Kind == "TV Shows" {
				next.NamingStyle = *q.NamingStyle
			}
			next.Tags = q.Tags
			if q.SeasonFolders != nil {
				next.SeasonFolders = q.SeasonFolders
			}
			next.Profile = q.Profile
			next.Videos = append([]Video(nil), c.Videos...)
			if !q.KeepMonitoring {
				next.Monitor = q.Monitor != "Off"
				next.Mode = q.Monitor
				next.Watch = q.Name
				if next.Monitor {
					if err := a.scan(&next, false); err != nil {
						fail(err.Error())
						return
					}
					a.queueUnique(&next, nil)
				}
			}
			if q.Root != "" && (q.Root != c.Base || q.Folder != c.Folder) {
				if err := a.moveItem(c, next, q.Root, q.Folder); err != nil {
					fail(err.Error())
					return
				}
			} else {
				*c = next
				if err := a.save(); err != nil {
					fail(err.Error())
					return
				}
			}
			a.event("Library", "Info", "Updated monitoring and profile for "+c.Title)
			json.NewEncoder(w).Encode(true)
			return
		}
		fail("Item unavailable")
		return
	case "run":
		if !a.run(q.Name) {
			fail("Task unavailable or running")
			return
		}
	case "backup":
		for _, name := range a.backups() {
			if name == q.File {
				w.Header().Set("Content-Disposition", "attachment; filename="+name)
				http.ServeFile(w, r, filepath.Join(a.config, "backups", name))
				return
			}
		}
		fail("Backup unavailable")
		return
	case "events":
		out = a.events()
	case "status":
		disks, issues := a.health()
		port, _ := savedPort(a.config)
		tools := map[string]string{}
		for _, name := range []string{"yt-dlp", "svtplay-dl", "ffmpeg", "ffprobe", "deno"} {
			if state := videoToolStatus(name); state != "" {
				tools[name] = state
				continue
			}
			arg := "--version"
			if strings.HasPrefix(name, "ff") {
				arg = "-version"
			}
			ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
			b, _ := exec.CommandContext(ctx, name, arg).Output()
			cancel()
			tools[name] = strings.Split(string(b), "\n")[0]
		}
		var sqlite string
		a.db.QueryRow("SELECT sqlite_version()").Scan(&sqlite)
		out = map[string]any{"Runtime": runtime.Version(), "Database": "SQLite " + sqlite, "Config": a.config, "Disks": disks, "Issues": issues, "Tools": tools, "Platform": runtime.GOOS + "/" + runtime.GOARCH, "Uptime": time.Since(a.sys.Started).Round(time.Second).String(), "DSM": os.Getenv("PLAYARR_DSM") == "1", "Port": port}
	case "updateProgress", "updateSource", "saveSource", "checkUpdates", "installBuild":
		result, e := a.releaseFeed(r.Context(), q.Action, q.ID)
		if e != nil {
			fail(e.Error())
			return
		}
		out = result
	case "get":
		a.Lock()
		defer a.Unlock()
		out = map[string]any{"Defaults": defaults(), "Pref": a.sys.Pref, "Tasks": a.sys.Tasks, "Backups": a.backups(), "Version": release}
	default:
		fail("Unknown operation")
		return
	}
	json.NewEncoder(w).Encode(out)
}
func allowed(list, host string) bool {
	if strings.TrimSpace(list) == "" {
		return true
	}
	if h, _, e := net.SplitHostPort(host); e == nil {
		host = h
	}
	for _, h := range strings.Split(list, ",") {
		if strings.EqualFold(strings.TrimSpace(h), host) {
			return true
		}
	}
	return false
}
func (a *App) session(r *http.Request) bool {
	c, e := r.Cookie(sessionCookie)
	if e != nil {
		return false
	}
	a.Lock()
	defer a.Unlock()
	return a.sys.Sessions[c.Value].Until.After(time.Now())
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	if r.Method == "POST" {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
	}
	if r.Method == "POST" && a.authenticate(r.FormValue("user"), r.FormValue("password")) {
		token := rand.Text()
		a.Lock()
		for k, v := range a.sys.Sessions {
			if time.Now().After(v.Until) {
				delete(a.sys.Sessions, k)
			}
		}
		a.sys.Sessions[token] = Session{Until: time.Now().Add(12 * time.Hour)}
		a.Unlock()
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteStrictMode, Path: "/"})
		http.Redirect(w, r, r.URL.Path, 303)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	message := ""
	if r.Method == "POST" {
		message = "<p role=alert>Check your username and password and try again.</p>"
	}
	fmt.Fprint(w, strings.Replace(loginPage, "FAIL", message, 1))
}

// Check upstream releases without replacing executables managed by DSM.
func downloaderVersions() string {
	var results []string
	for _, tool := range []string{"svtplay-dl", "yt-dlp"} {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		installed, err := exec.CommandContext(ctx, tool, "--version").CombinedOutput()
		current := strings.TrimPrefix(strings.TrimSpace(string(installed)), tool+" ")
		if err != nil || !regexp.MustCompile(`^[0-9.]+$`).MatchString(current) {
			current = "unknown"
		}
		link := "https://pypi.org/pypi/svtplay-dl/json"
		if tool == "yt-dlp" {
			link = "https://api.github.com/repos/yt-dlp/yt-dlp/releases/latest"
		}
		data, err := request(ctx, link, nil, "")
		cancel()
		var release struct {
			Info struct{ Version string }
			Tag  string `json:"tag_name"`
		}
		latest := "unavailable"
		if err == nil && json.Unmarshal(data, &release) == nil {
			if tool == "yt-dlp" {
				latest = release.Tag
			} else {
				latest = release.Info.Version
			}
			if !regexp.MustCompile(`^[0-9.]+$`).MatchString(latest) {
				latest = "unavailable"
			}
		}
		results = append(results, tool+" "+current+" (latest "+latest+")")
	}
	return strings.Join(results, " · ")
}

const loginPage = `<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Sign in · PlayArr</title><style>*{box-sizing:border-box}body{background:#141c27;color:#e3edf8;font:15px/1.5 system-ui;margin:0;padding:16px}form{max-width:380px;margin:12vh auto;background:#202b39;border:1px solid #344454;padding:28px;border-radius:14px}h1{margin-top:0;font-size:24px}input,button{width:100%;padding:12px;margin:6px 0 16px;border:1px solid #45576a;background:#101924;color:inherit;font:inherit;border-radius:8px}button{background:#65ddeb;color:#102030;font-weight:650;margin-bottom:0}p{color:#ffa89f}</style><form method="post"><h1>PlayArr</h1>FAIL<label>Username<input name="user" autocomplete="username" required autofocus></label><label>Password<input type="password" name="password" autocomplete="current-password" required></label><button>Sign in</button></form></html>`

// Only migrate unchanged factory profiles. A saved custom choice wins on subsequent starts.
func (p *Preferences) upgradeVideoDefaults() {
	if p.ResolutionDefaults {
		return
	}
	for _, preset := range defaults().Profiles {
		if preset.Container == "audio" {
			continue
		}
		legacy, avc := preset, preset
		legacy.Container = "mkv"
		avc.Codec = "h264"
		for i, profile := range p.Profiles {
			if profile == avc || (!p.CompatibilityDefaults && profile == legacy) {
				p.Profiles[i] = preset
			}
		}
	}
	p.ResolutionDefaults = true
	p.CompatibilityDefaults = true
}
