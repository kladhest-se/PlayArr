package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"fmt"

	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	_ "modernc.org/sqlite"
	"net/http"
	"net/url"
	"os"
	"os/exec"

	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var templatePage string

//go:embed app.css
var stylesheet string

//go:embed app.js
var application string

//go:embed presentation.js
var presentation string

//go:embed arr-ui.css
var sharedCSS string

//go:embed arr-ui.js
var sharedJS string

var page = strings.NewReplacer("__app.css__", stylesheet+"\n"+sharedCSS, "__app.js__", sharedJS+"\n;"+application, "__presentation.js__", presentation).Replace(templatePage)

type Video struct {
	staged                   string
	WatchState               playbackMark
	WatchRevision            string
	WatchChanged             int64
	RecycleAfter             int64  `json:",omitempty"`
	ScheduledRevision        string `json:",omitempty"`
	DownloadSeconds          int64
	StreamOnly               bool   `json:",omitempty"`
	Tab                      string `json:",omitempty"`
	Hold, Locked, Missing    bool
	Attempts                 int
	Rank, NextTry            int64
	DownloadQuality          string        `json:",omitempty"`
	Stage                    string        `json:",omitempty"`
	Transfer                 *TransferSize `json:",omitempty"`
	AirStamp                 string
	Replacing, Skipped       bool
	LocalPath, LocalRevision string
	Upgrade                  int
	Height                   int
	Technical                string
	Bytes                    int64
	SeasonName               string
	SVTID                    string
	Expires                  string
	Finished                 int64
	Summary, AirDate, Thumb  string
	Season, Episode          int
	URL                      string
	ID                       string
	Title                    string
	Duration                 float64
	Status                   string
	Progress                 float64
	Error                    string
}
type Channel struct {
	InitialScan             string `json:",omitempty"`
	NamingStyle             string
	Playlists               []Playlist `json:",omitempty"`
	Subscribers             int64
	Avatar                  string
	Bin                     []RemovedFile `json:",omitempty"`
	Favorite                bool
	Added                   int64
	Filter                  MonitorFilter
	Mode                    string
	Files                   []localFile `json:"-"`
	Profile, Tags, Watch    string
	SeasonFolders           *bool
	Details                 *ShowDetails
	Imported                bool
	Overview                string
	Guide                   int
	Art                     string
	Source, Kind            string
	Single                  bool
	ID, Title, Folder, Base string
	Monitor                 bool
	Videos                  []Video
}
type App struct {
	ytGate         ytAccess
	youtubeLast    time.Time
	arr            arrQueue
	playbackCache  videoCache
	adds           addQueue
	syncWorker     playbackWorker
	libraryVersion string
	saveErr        error
	retrySave      time.Time
	transfers      map[[2]string]*os.Process
	stops          map[[2]string]context.CancelFunc
	hashes         map[string][32]byte
	speeds         map[[2]string]string
	checks         map[string]string
	sys            System
	links          Connections
	account        *account
	loginDisabled  bool
	storage        Storage
	sync.Mutex
	db               *sql.DB
	root             *os.Root
	config, password string
	plexSessions     map[string]plexLogin
	channels         []Channel
}

var channelID = regexp.MustCompile("^UC[A-Za-z0-9_-]{22}$")
var videoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")
var handle = regexp.MustCompile("^@[[:alnum:]_.\\-\\p{L}]{1,100}$")
var folderRE = regexp.MustCompile("^[[:alnum:]_(){} .\\-\\p{L}]{1,100}$")

func source(s string) (string, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "https://") {
		u, e := url.Parse(s)
		if e != nil || (u.Host != "www.youtube.com" && u.Host != "youtube.com" && u.Host != "m.youtube.com") || u.User != nil {
			return "", errors.New("Use a YouTube channel URL")
		}
		s = strings.Trim(u.Path, "/")
		if base, tab, ok := strings.Cut(s, "/"); ok && handle.MatchString(base) && (tab == "videos" || tab == "shorts" || tab == "streams" || tab == "featured" || tab == "about" || tab == "playlists" || tab == "community") {
			s = base
		} else if strings.HasPrefix(s, "channel/") {
			parts := strings.Split(s, "/")
			if len(parts) == 3 && channelID.MatchString(parts[1]) {
				s = "channel/" + parts[1]
			}
		}
	}
	if channelID.MatchString(s) {
		s = "channel/" + s
	}
	if !handle.MatchString(s) && !(strings.HasPrefix(s, "channel/") && channelID.MatchString(strings.TrimPrefix(s, "channel/"))) {
		return "", errors.New("Enter @handle or a YouTube channel URL")
	}
	return "https://www.youtube.com/" + s + "/videos", nil
}

const recentUploads = 50

const playlistPrefix = "https://www.youtube.com/playlist?list="

func youtubeList(raw string) string {
	u, e := url.Parse(raw)
	if e != nil || u.User != nil || u.Scheme != "https" {
		return ""
	}
	switch strings.ToLower(u.Host) {
	case "youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be":
	default:
		return ""
	}
	id := u.Query().Get("list")
	if !playlistID.MatchString(id) {
		return ""
	}
	return id
}
func preview(ctx context.Context, s string, full bool) (Channel, error) {
	var c Channel
	list := youtubeList(s)
	link, e := source(s)
	if list != "" {
		link = playlistPrefix + list
		e = nil
	}
	if e != nil {
		return c, e
	}
	timeout := time.Minute
	if full {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	args := []string{"--ignore-config", "--flat-playlist", "--dump-single-json"}
	if list != "" {
		args = append(args, "--playlist-end", "5000")
	} else if !full {
		args = append(args, "--playlist-end", strconv.Itoa(recentUploads))
	}
	raw, e := youtubeMetadata(ctx, append(args, link)...)
	if e != nil {
		if ctx.Err() != nil {
			return c, ctx.Err()
		}
		if errors.Is(e, cooling) {
			return c, e
		}
		if list != "" {
			return c, errors.New("Could not read the public playlist. Check the URL and yt-dlp installation.")
		}
		return c, errors.New("Channel lookup failed. Check the URL, network and yt-dlp installation.")
	}
	return decodeUploads(raw, list)
}
func decodeUploads(raw []byte, list string) (Channel, error) {
	var c Channel
	var d struct {
		Description string
		Playlist    string "json:\"id\""
		Title       string
		Subscribers int64 `json:"channel_follower_count"`
		Thumbnails  []struct{ URL, ID string }
		ID          string `json:"channel_id"`
		Channel     string
		Entries     []struct {
			Description  string
			Timestamp    int64
			ID, Title    string
			Duration     float64
			Live         string `json:"live_status"`
			Availability string
		}
	}
	if json.Unmarshal(raw, &d) != nil || list == "" && !channelID.MatchString(d.ID) {
		return c, errors.New("No channel metadata")
	}
	c.Overview = d.Description
	c.ID = d.ID
	c.Subscribers = d.Subscribers
	for _, t := range d.Thumbnails {
		if strings.HasPrefix(t.URL, "//") {
			t.URL = "https:" + t.URL
		}
		if strings.HasPrefix(t.URL, "https://yt3.googleusercontent.com/") || strings.HasPrefix(t.URL, "https://yt3.ggpht.com/") {
			if strings.Contains(t.ID, "banner") {
				c.Art = t.URL
			} else if strings.Contains(t.ID, "avatar") {
				c.Avatar = t.URL
			}
		}
	}
	c.Title = d.Channel
	if list != "" {
		if !playlistID.MatchString(list) || d.Playlist != list {
			return c, errors.New("Playlist ID changed")
		}
		c.Source = playlistPrefix + list
		c.ID = "playlist_" + key(c.Source)
		c.Kind = "Creators"
		c.Title = d.Title
		c.Subscribers = 0
	}
	if c.Title == "" {
		c.Title = c.ID
	}
	c.Folder = strings.TrimSpace(regexp.MustCompile("[^[:alnum:]_() .\\-\\p{L}]").ReplaceAllString(c.Title, "-"))
	if !validFolder(c.Folder) {
		c.Folder = c.ID
	}
	seen := map[string]bool{}
	for _, v := range d.Entries {
		if v.Title == "[Private video]" || v.Title == "[Deleted video]" || seen[v.ID] || !videoID.MatchString(v.ID) || v.Live == "is_live" || v.Live == "is_upcoming" || (v.Availability != "" && v.Availability != "public") {
			continue
		}
		seen[v.ID] = true
		date := ""
		if v.Timestamp > 0 {
			date = time.Unix(v.Timestamp, 0).UTC().Format(time.DateOnly)
		}
		if list != "" && c.Art == "" {
			c.Art = "https://i.ytimg.com/vi/" + v.ID + "/hqdefault.jpg"
		}
		c.Videos = append(c.Videos, Video{Summary: v.Description, AirDate: date, ID: v.ID, Title: v.Title, Duration: v.Duration, Status: "Available"})
	}
	if len(c.Videos) == 0 {
		return c, errors.New("No public uploads found")
	}
	return c, nil
}
func validFolder(f string) bool { return folderRE.MatchString(f) && strings.Trim(f, " .") == f }
func (a *App) scan(c *Channel, create bool) error {
	if (!c.Imported && !validFolder(c.Folder)) || (c.Imported && !importName(c.Folder)) {
		return errors.New("Choose one folder name without slashes or leading dots")
	}
	root, err := os.OpenRoot(c.Base)
	if err != nil {
		return err
	}
	defer root.Close()
	if (create || a.sys.Pref.Recreate) && !c.Imported {
		if e := root.Mkdir(c.Folder, 0755); e == nil {
			a.applyMediaMode(a.sys.Pref, root, c.Folder)
		} else if !errors.Is(e, os.ErrExist) {
			return e
		}
	}
	fi, e := root.Lstat(c.Folder)
	// A deleted title under a reachable root is an empty inventory.
	var files []localFile
	if e == nil {
		if !fi.IsDir() {
			return errors.New("Destination must be a real directory")
		}
		if create && c.Imported {
			a.applyMediaMode(a.sys.Pref, root, c.Folder)
		}
		if !create && a.sys.Pref.CleanSeasons {
			cleanEmptySeasons(root, c)
		}
		files, e = localVideos(root, c)
		if e != nil {
			return e
		}
	} else if create || !errors.Is(e, os.ErrNotExist) {
		return e
	}
	cache := map[string]localFile{}
	for _, f := range c.Files {
		cache[f.Current] = f
	}
	for i, f := range files {
		if old := cache[f.Current]; old.Revision == f.Revision {
			files[i].Height = old.Height
			files[i].Codec = old.Codec
		}
	}
	c.Files = files
	found := map[string]bool{}
	byID := map[string]*Video{}
	for i := range c.Videos {
		v := &c.Videos[i]
		byID[v.ID] = v
	}
	for i := range files {
		f := &files[i]
		if v := byID[f.id]; v != nil {
			if found[f.id] {
				v.LocalPath = ""
				continue
			}
			if v.LocalRevision != "" && v.LocalRevision != f.Revision {
				v.Height = 0
				v.Technical = ""
				v.Upgrade = 0
			}
			if create && c.Imported {
				a.applyMediaMode(a.sys.Pref, root, filepath.Join(c.Folder, f.Current))
			}
			v.LocalPath = f.Current
			v.LocalRevision = f.Revision
			f.Height = v.Height
			f.Codec = v.Technical
			found[f.id] = true
		}
	}

	for i := range c.Videos {
		v := &c.Videos[i]
		if found[v.ID] && v.Status != "Processing" && v.Status != "Downloading" && !v.Replacing {
			v.Missing = false
			v.Status = "Downloaded"
			v.Progress = 100
			v.Error = ""
		} else if !found[v.ID] && (v.Status == "Downloaded" || (v.Status == "Queued" && v.Replacing)) {
			if v.Status == "Downloaded" {
				v.Status = "Available"
				if v.StreamOnly {
					v.Status = "Streaming only"
				}
				if a.sys.Pref.UnmonitorDeleted {
					v.Skipped = true
				}
			}
			v.Missing = true
			v.Replacing = false
			v.Bytes, v.Finished, v.Upgrade = 0, 0, 0
			v.Transfer, v.Error, v.Stage = nil, "", ""
			v.LocalPath = ""
			v.LocalRevision = ""
			v.Height = 0
			v.Technical = ""
			v.Progress = 0
		}
	}
	return nil
}
func open(config, media string) *App {
	for _, dir := range []string{config, media} {
		if e := os.MkdirAll(dir, 0750); e != nil {
			log.Fatal(e)
		}
	}
	root, e := os.OpenRoot(media)
	if e != nil {
		log.Fatal(e)
	}
	if err := restore(config); err != nil {
		log.Fatal(err)
	}
	db, e := sql.Open("sqlite", filepath.Join(config, "library.db"))
	if e != nil {
		log.Fatal(e)
	}
	db.SetMaxOpenConns(1)
	if _, e = db.Exec("CREATE TABLE IF NOT EXISTS library(id INTEGER PRIMARY KEY, data BLOB)"); e != nil {
		log.Fatal(e)
	}
	// Discard temporary playback copies left by a previous process.
	if entries, err := os.ReadDir(config); err == nil {
		for _, entry := range entries {
			if ok, _ := filepath.Match(".browser-*.mp4", entry.Name()); ok && entry.Type().IsRegular() {
				os.Remove(filepath.Join(config, entry.Name()))
			}
		}
	}
	a := &App{db: db, root: root, config: config, channels: []Channel{}}
	if _, err := developmentGuard(db, buildRef); err != nil {
		log.Fatal(err)
	}
	if err := a.loadLibrary(); err != nil {
		log.Fatal(err)
	}
	for j := range a.channels {
		c := &a.channels[j]
		if c.InitialScan != "" {
			c.InitialScan = "failed"
		}

		if isKurtCalendar(*c) && !c.Single {
			calendarGuide(c)
		}
		for i := range c.Videos {
			v := &c.Videos[i]
			if v.Status == "Downloading" {
				v.Status = "Queued"
				v.Hold = false
				v.Stage = ""
				v.Transfer = nil
				v.Progress = 0
			}
		}
	}
	a.loadStorage()
	a.initSystem()
	a.repairPendingShows()
	return a
}
func (c *Channel) setAddMode(auto bool) error {
	if c.Single {
		c.Mode = "Off"
	} else if c.Mode == "" {
		if auto {
			c.Mode = "Future"
		} else {
			c.Mode = "Off"
		}
	}
	switch c.Mode {
	case "Off", "Future", "All", "Missing":
	case "Recent":
		if c.Kind == "Movies" {
			return errors.New("Recent requires a series or creator")
		}
	case "Pilot", "First season", "Latest season":
		if c.Kind != "TV Shows" {
			return errors.New("Season monitoring requires a TV show")
		}
	default:
		return errors.New("Invalid monitoring mode")
	}
	c.Monitor = c.Mode != "Off"
	return nil
}

func (a *App) change(action string, c Channel, id string, auto bool) error {
	return a.changeAtRoot(action, c, id, auto, nil)
}
func (a *App) changeAtRoot(action string, c Channel, id string, auto bool, root *Storage) error {
	a.Lock()
	defer a.Unlock()
	if root != nil && root.destination(c) != a.storage.destination(c) {
		return errors.New("Library folder changed. Add again.")
	}
	if action == "add" && c.Profile == "" && !c.Imported {
		c.Profile = a.sys.Pref.Provider[serviceName(c)]
	}
	if _, page := publicPage(c.Source); action == "add" && page != "" && a.sys.Pref.profile(c.Profile).Container == "audio" {
		return errors.New("Select a video profile for this service")
	}
	if action == "add" && a.sys.Pref.profile(c.Profile).Name == "" {
		return errors.New("Unknown profile")
	}
	if c.Imported && action == "add" {
		if err := a.validateImport(c); err != nil {
			return err
		}
		auto = false
	} else if action == "add" && c.Base != "" {
		if !a.storage.acceptRoot(c, c.Base) {
			return errors.New("Unknown library root")
		}
	} else {
		c.Base = a.storage.destination(c)
	}
	for i := range a.channels {
		old := &a.channels[i]
		if old.ID != c.ID {
			if action == "add" && old.Base == c.Base && strings.EqualFold(old.Folder, c.Folder) {
				return errors.New("Folder already assigned")
			}
			continue
		}
		if action == "complete" || (action == "refresh" && old.InitialScan != "") {
			if old.InitialScan == "" || (action == "complete" && (root == nil || old.InitialScan != id)) {
				return errors.New("Library entry changed")
			}
			if action == "refresh" && old.InitialScan != "failed" {
				return errors.New("Already refreshing metadata")
			}
			if c.Folder == "" {
				c.Folder = old.Folder
			}
			for _, other := range a.channels {
				if other.ID != old.ID && other.Base == old.Base && strings.EqualFold(other.Folder, c.Folder) {
					return errors.New("Folder already assigned")
				}
			}
			c.Added, c.Base, c.Profile, c.Mode, c.Monitor = old.Added, old.Base, old.Profile, old.Mode, old.Monitor
			c.Tags, c.SeasonFolders, c.Favorite, c.Filter = old.Tags, old.SeasonFolders, old.Favorite, old.Filter
			if err := a.scan(&c, true); err != nil {
				return err
			}
			a.queueUnique(&c, nil)
			prior := *old
			*old = c
			if err := a.save(); err != nil {
				*old = prior
				return err
			}
			a.plexChanged(c, "Add")
			return nil
		}
		switch action {
		case "delete":
			if len(old.Bin) > 0 {
				return errors.New("Restore recycled files or wait for retention to expire before deleting this title")
			}
			for _, v := range old.Videos {
				if v.Status == "Processing" || v.Status == "Downloading" || v.Status == "Queued" {
					return errors.New("Wait for active jobs and cancel queued videos first")
				}
			}
			removed := *old
			a.channels = append(a.channels[:i], a.channels[i+1:]...)
			a.plexChanged(removed, "Delete")
		case "monitor":
			old.Monitor = !old.Monitor
			old.Mode = "Future"
		case "scan":
			if err := a.scan(old, false); err != nil {
				return err
			}
		case "refresh", "metadata":
			a.event("Refresh", "Info", c.Title+" · "+strconv.Itoa(len(c.Videos))+" provider videos")
			next := *old
			if c.Subscribers > 0 {
				next.Subscribers = c.Subscribers
			}
			if c.Avatar != "" {
				next.Avatar = c.Avatar
			}
			if c.Details != nil {
				next.Details = refreshedDetails(old.Details, c.Details)
			}
			if c.Overview != "" {
				next.Overview = c.Overview
			}
			if c.Guide > 0 {
				next.Guide = c.Guide
			}
			if c.Art != "" {
				next.Art = c.Art
			}
			next.Videos = append([]Video(nil), old.Videos...)
			known := map[string]int{}
			for i, v := range old.Videos {
				known[v.ID] = i
			}
			var added, older []Video
			// YouTube lists newest first. Backfilling history must not trigger Future monitoring.
			creator := channelID.MatchString(c.ID) || next.Kind == "Creators" && youtubeList(next.Source) == ""
			seenKnown := false
			fresh := map[string]bool{}
			for position, v := range c.Videos {
				if i, ok := known[v.ID]; ok {
					seenKnown = true
					updateEpisode(&next.Videos[i], v)
				} else {
					if fresh[v.ID] {
						continue
					}
					if action == "metadata" {
						continue
					}
					fresh[v.ID] = true
					if creator && (seenKnown || position >= recentUploads) {
						older = append(older, v)
					} else {
						added = append(added, v)
					}
				}
			}
			next.Videos = append(added, next.Videos...)
			next.Videos = append(next.Videos, older...)
			if next.Mode == "" || next.Mode == "Future" {
				for _, v := range older {
					delete(fresh, v.ID)
				}
			}
			if e := a.scan(&next, false); e != nil {
				return e
			}
			if action == "refresh" {
				a.queueUnique(&next, fresh)
			}
			*old = next
		case "queue", "cancel":
			for j := range old.Videos {
				v := &old.Videos[j]
				if v.ID == id {
					if action == "cancel" && v.Status == "Queued" {
						v.Hold = false
						v.NextTry = 0
						v.Error = ""
						v.Rank = 0
						v.Attempts = 0
						v.Status = "Available"
						v.Skipped = true
						if v.Replacing {
							v.Replacing = false
							v.Status = "Downloaded"
						}
					} else if action == "queue" && (v.Status == "Available" || v.Status == "Failed") {
						if a.sys.Pref.Disabled[videoSource(*old, *v)] {
							return errors.New("Enable this source under Settings → Services")
						}
						v.Status = "Queued"
						v.Attempts = 0
						v.NextTry = 0
						v.Hold = false
						v.Rank = 0
						v.Skipped = false
						v.Progress = 0
						v.Error = ""
					} else {
						return errors.New("Video state changed")
					}
					return a.save()
				}
			}
			return errors.New("Unknown video")
		default:
			return errors.New("Channel already in Library")
		}
		return a.save()
	}
	if action != "add" {
		return errors.New("Channel no longer in Library")
	}
	c.Added = time.Now().Unix()
	if err := c.setAddMode(auto); err != nil {
		return err
	}
	if c.Single {
		c.Videos[0].Status = "Queued"
	}
	if c.InitialScan != "" {
		a.channels = append(a.channels, c)
		if err := a.save(); err != nil {
			a.channels = a.channels[:len(a.channels)-1]
			return err
		}
		return nil
	}
	if e := a.scan(&c, true); e != nil {
		return e
	}
	a.queueUnique(&c, nil)
	a.event("Library", "Info", "Added "+c.Title)
	a.channels = append(a.channels, c)
	if err := a.save(); err != nil {
		return err
	}
	if !c.Single {
		if c.Imported && len(c.Files) > 0 {
			a.plexChanged(c, "Add", "Import", "Complete")
		} else {
			a.plexChanged(c, "Add")
		}
	}
	return nil
}
func (a *App) download(temp string, item Channel, video *Video, progress func(float64)) error {
	// Imported titles keep their original directory even if the default root changes.
	base, folder := item.Base, item.Folder
	root, err := os.OpenRoot(base)
	if err != nil {
		return err
	}
	defer root.Close()
	p := a.prefs()
	profile := p.downloadProfile(item.Profile)
	originalProfile := profile
	video.DownloadQuality = profile.downloadLabel()
	progress(0)
	if disk(base).Free < uint64(p.Reserve)<<30 || disk(temp).Free < uint64(p.Reserve)<<30 {
		return errors.New("Low free space")
	}
	if (!item.Imported && !validFolder(folder)) || (item.Imported && !importName(folder)) {
		return errors.New("Invalid library folder")
	}
	if e := root.Mkdir(folder, 0755); e == nil {
		a.applyMediaMode(p, root, folder)
	} else if errors.Is(e, os.ErrPermission) {
		return fmt.Errorf("Cannot create %s. Grant the PlayArr package account read/write access to the parent share in DSM and retry: %w", filepath.Join(base, folder), e)
	} else if !errors.Is(e, os.ErrExist) {
		return e
	}
	if d, e := root.Lstat(folder); e != nil || !d.IsDir() {
		return errors.New("Library folder missing")
	}
	tmp, e := os.MkdirTemp(temp, "job-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	tmp, e = filepath.Abs(tmp)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Hour)
	defer cancel()
	id := video.ID
	link, err := a.playback(ctx, *video)
	if err != nil {
		return err
	}
	template := "%(title).120B [" + id + "].%(ext)s"
	extra := publicArgs(link)
	if len(extra) > 0 && profile.Container == "audio" {
		return errors.New("Choose a video quality profile for this source")
	}
	creator := (video.URL == "" || len(extra) > 0) && (item.Kind == "Creators" || item.Kind == "")
	if creator {
		template = "%(upload_date>%Y-%m-%d)s " + template
	}
	if strings.HasPrefix(video.URL, tv4) {
		template = strings.Trim(regexp.MustCompile(`[^[:alnum:] _().\p{L}-]`).ReplaceAllString(video.Title, "-"), " .") + " [" + id + "].%(ext)s"
	}
	args := []string{"--ignore-config", "--no-playlist", "--newline", "--progress", "--progress-template", "download:%(progress._percent_str)s|%(progress._speed_str)s|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s|%(progress.speed)s|%(progress.eta)s", "--no-colors", "--no-simulate"}
	if rate := p.Sources[videoSource(item, *video)].RateKiB; rate > 0 {
		if profile.Rate == 0 || rate < profile.Rate {
			profile.Rate = rate
		}
	}
	args = append(args, extra...)
	now := time.Now()
	if zone, err := time.LoadLocation(p.Zone); err == nil {
		now = now.In(zone)
	}
	profile.Rate = peakLimit(profile.Rate, p.PeakRate, p.PeakStart, p.PeakEnd, now.Hour())
	args = append(args, profile.args()...)
	args = append(args, "-o", template, "--", link)
	var signal rateSignal
	limit := videoLimit(*video)
	var cmd *exec.Cmd
	tool := "yt-dlp"
	isSVT := strings.HasPrefix(link, svt+"/video/")
	if isSVT {
		if !safeID.MatchString(id) {
			return badLink
		}
		tool = "svtplay-dl"
		if e = limit.start(ctx); e != nil {
			return e
		}
		limit.finish() // Pace starts without locking the provider for the entire transfer.
		cmd = exec.CommandContext(ctx, tool, profile.svtArgs(id, link)...)
		cmd.Stderr = io.MultiWriter(&signal, &svtCounter{report: svtSizeProgress(tmp, video, progress)})
	} else {
		cmd, e = pacedTool(ctx, limit, &signal, args...)
	}
	if e != nil {
		return e
	}
	cleanup, sessionErr := ytAttach(cmd, a.config, link)
	if sessionErr != nil {
		return sessionErr
	}
	defer cleanup()
	cmd.Dir = tmp
	out, e := cmd.StdoutPipe()
	if e != nil {
		return e
	}
	if e = cmd.Start(); e != nil {
		return e
	}
	key := [2]string{item.ID, id}
	a.Lock()
	if a.stops == nil {
		a.stops = map[[2]string]context.CancelFunc{}
	}
	if a.transfers == nil {
		a.transfers = map[[2]string]*os.Process{}
	}
	a.transfers[key] = cmd.Process
	a.stops[key] = cancel
	a.Unlock()
	var last string
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 65536), 2<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[Merger]") {
			video.Stage = "Merging"
			progress(99)
		}
		if strings.HasPrefix(line, "[SubtitlesConvertor]") {
			video.Stage = "Subtitles"
			progress(99)
		}
		if strings.Contains(strings.ToLower(line), "error") {
			last = diagnostic(line)
		}
		if percent, speed, ok := strings.Cut(line, "|"); ok && (strings.HasSuffix(percent, "%") || percent == "NA" || percent == "Unknown") {
			speed, fields, _ := strings.Cut(speed, "|")
			video.Transfer = streamSize(fields)
			if !strings.HasSuffix(percent, "%") {
				progress(0)
			}
			line = percent
			a.Lock()
			if a.speeds == nil {
				a.speeds = map[[2]string]string{}
			}
			a.speeds[[2]string{item.ID, id}] = videoSource(item, *video) + " · " + strings.TrimSpace(speed)
			a.Unlock()
		}
		if strings.HasSuffix(line, "%") {
			if p, e := strconv.ParseFloat(strings.TrimSuffix(line, "%"), 64); e == nil && p >= 0 && p <= 100 {
				progress(min(p, 99))
			}
		}
	}
	e = cmd.Wait()
	a.Lock()
	delete(a.transfers, key)
	delete(a.stops, key)
	a.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil && strings.HasPrefix(link, ytPrefix) && ytChallenge(signal.tail+" "+last) {
		return ytBlocked
	}
	if signal.limited {
		limit.response(429, "")
		if e != nil {
			return cooling
		}
	}
	if e != nil {
		return fmt.Errorf("%s failed (%v) %s", tool, e, strings.TrimSpace(last+" "+diagnostic(signal.tail)))
	}
	if isSVT && profile.Container == "audio" {
		base := filepath.Join(tmp, "episode ["+id+"]")
		if err := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-i", base+".mkv", "-vn", "-c:a", "aac", base+".m4a").Run(); err != nil {
			return errors.New("FFmpeg could not extract SVT audio")
		}
	}
	video.Stage = "Checking download"
	video.Transfer = nil
	progress(99)
	files, e := os.ReadDir(tmp)
	if e != nil {
		return e
	}
	for _, f := range files {
		name := f.Name()
		if isSVT {
			ext := profile.Container
			if ext == "audio" {
				ext = "m4a"
			}
			if name != "episode ["+id+"]."+ext {
				continue
			}
		}
		if !regexp.MustCompile(`(?i)\.(mkv|mp4|mov|webm|m4a|opus|mp3)$`).MatchString(name) {
			continue
		}
		if !strings.HasSuffix(strings.TrimSuffix(name, filepath.Ext(name)), "["+id+"]") || !f.Type().IsRegular() {
			continue
		}
		in, e := os.Open(filepath.Join(tmp, name))
		if e != nil {
			return e
		}
		defer in.Close()
		oldHeight := video.Height
		video.Height, video.Technical = probe(filepath.Join(tmp, name))
		if stat, e := in.Stat(); e == nil {
			video.Bytes = stat.Size()
		}
		if video.Bytes < int64(p.MinMiB)<<20 {
			return errors.New("Output below minimum file size")
		}
		if (p.VerifyOutput || len(extra) > 0) && profile.Container != "audio" && video.Height == 0 {
			return errors.New("ffprobe could not verify a video stream")
		}
		if profile.Container != "audio" && (video.Height < profile.Min || profile.Max > 0 && video.Height > profile.Max) {
			return errors.New("Output does not meet the selected resolution limits")
		}
		if profile.Size > 0 {
			if stat, e := in.Stat(); e != nil || stat.Size() > int64(profile.Size)<<20 {
				return errors.New("File exceeds profile limit")
			}
		}
		if creator {
			if date, _, _ := strings.Cut(name, " "); len(date) == 10 {
				if _, err := time.Parse("2006-01-02", date); err == nil {
					video.AirDate = date
				}
			}
		}
		if (creator || isSVT || item.Kind == "Movies") && !video.Replacing {
			name = p.filename(item, *video, filepath.Ext(name))
		}
		if !video.Replacing && item.Kind != "Movies" && video.Season > 0 && video.Episode > 0 {
			name = p.filename(item, *video, filepath.Ext(name))
			if (item.SeasonFolders == nil && p.Seasons) || (item.SeasonFolders != nil && *item.SeasonFolders) {
				folder = seasonFolder(folder, video.Season)
				if e := root.Mkdir(folder, 0755); e == nil {
					a.applyMediaMode(p, root, folder)
				} else if !errors.Is(e, os.ErrExist) {
					return e
				}
				if d, e := root.Lstat(folder); e != nil || !d.IsDir() {
					return errors.New("Invalid season folder")
				}
			}
		}
		workDir := folder
		if !video.Replacing {
			video.staged = a.arr.stagePath(filepath.Join(folder, name))
			if video.staged != "" {
				if err := ensureStage(root); err != nil {
					return err
				}
				workDir = arrStageDir
			}
		}
		video.Stage = "Importing"
		if video.staged != "" {
			video.Stage = "Staging"
		}
		progress(99)
		partial := filepath.Join(workDir, "."+rand.Text()+".part")
		dest, e := root.OpenFile(partial, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if e != nil {
			return e
		}
		defer root.Remove(partial)
		n, e := io.Copy(dest, in)
		if e == nil {
			if err := p.setMediaMode(dest); err != nil {
				a.event("Permissions", "Error", name+" · "+err.Error())
			}
		}
		closeErr := dest.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if n == 0 {
			return errors.New("Empty output")
		}
		if video.Replacing {
			if a.prefs().downloadProfile(item.Profile) != originalProfile {
				return errors.New("Upgrade profile changed")
			}
			if err := replaceUpgrade(root, folder, partial, filepath.Ext(name), *video, oldHeight, profile); err != nil {
				return err
			}
			folder = filepath.Dir(filepath.Join(folder, video.LocalPath))
			name = filepath.Base(video.LocalPath)
		} else if video.staged != "" {
			if e := root.Link(partial, video.staged); e != nil {
				return e
			}
		} else if e := root.Link(partial, filepath.Join(folder, name)); e != nil {
			return e
		}
		source := filepath.Join(folder, name)
		if video.staged != "" {
			source = video.staged
		}
		if fi, err := root.Lstat(source); err == nil {
			video.Bytes = fi.Size()
			video.LocalRevision = revision(fi)
			video.LocalPath, _ = filepath.Rel(item.Folder, filepath.Join(folder, name))
		} else {
			return err
		}
		if p.SaveArt {
			libraryArt(ctx, root, item, *video, p)
		}
		if p.WriteNFO && !video.Replacing {
			if err := writeNFO(root, folder, name, item, *video, p); err != nil {
				a.event("Metadata", "Error", "Could not write NFO for "+name)
			}
		}
		if profile.External && profile.Subs != "" {
			if e := externalSubs(root, folder, name, tmp, f.Name(), files, p); e != nil {
				a.event("Subtitles", "Error", "Could not save subtitles for "+name)
			}
		}
		return nil
	}
	return errors.New(tool + " returned no finished file. Check availability, format and FFmpeg.")
}
func (a *App) job() bool {
	run := a.claimDownload()
	if run == nil {
		return false
	}
	run()
	return true
}

// Reserve capacity and mark the video under the same lock. Download outside it.
func (a *App) claimDownload() func() {
	if switching.Load() || a.syncWorker.until.Load() > time.Now().Unix() {
		return nil
	}
	a.Lock()
	defer a.Unlock()
	if a.saveErr != nil && (time.Now().Before(a.retrySave) || a.save() != nil) {
		return nil
	}
	if !a.storage.Ready {
		return nil
	}
	temp := a.storage.Temp
	item, pick := a.pickDownload(false)
	if pick == nil {
		return nil
	}
	before := *pick
	pick.Error = ""
	pick.DownloadQuality = ""
	pick.Stage = "Downloading"
	pick.NextTry = 0
	pick.Rank = 0
	pick.Transfer = nil
	selected := *pick
	pick.Progress = 0
	pick.Status = "Downloading"
	if a.save() != nil {
		*pick = before
		return nil
	}
	return func() { a.runDownload(temp, item, selected) }
}

func (a *App) runDownload(temp string, item Channel, selected Video) {
	started := time.Now()
	ch, id := item.ID, selected.ID
	update := func(p float64, done bool, err error) {
		a.Lock()
		defer a.Unlock()
		for ci, c := range a.channels {
			if c.ID == ch {
				for i := range c.Videos {
					v := &c.Videos[i]
					if v.ID == id {
						if done {
							v.Hold = false
							v.Stage = ""
							v.Transfer = nil
							delete(a.speeds, [2]string{ch, id})
							if errors.Is(err, context.Canceled) {
								v.Status = "Available"
								if selected.Replacing {
									v.Status = "Downloaded"
								}
								v.Skipped = true
								v.Replacing = false
								v.Progress = 0
								a.save()
								return
							}
							rule := a.sys.Pref.Sources[videoSource(c, *v)]
							if errors.Is(err, ytBlocked) || errors.Is(err, ytInvalid) {
								a.ytGate.hold(a.config, v.ID)
								v.Status = "Queued"
								v.Progress = 0
								v.Error = err.Error()
								a.save()
								return
							}
							if err != nil && !errors.Is(err, cooling) && v.Attempts < rule.Retries && !selected.Replacing && selected.Stage == "Downloading" {
								v.Attempts++
								v.NextTry = time.Now().Add(time.Duration(max(1, rule.RetryMinutes)) * time.Minute).Unix()
								v.Status = "Queued"
								v.Progress = 0
								v.Error = err.Error()
								a.save()
								return
							}
							if errors.Is(err, cooling) {
								v.Status = "Queued"
								v.Progress = 0
								a.save()
								return
							}
							v.Attempts = 0
							v.Error = ""
							v.Status = "Downloaded"
							v.Progress = 100
							if err != nil {
								v.Status = "Failed"
								v.Progress = 0
								v.Error = err.Error()
								if selected.Replacing {
									v.Status = "Downloaded"
									v.Progress = 100
									v.Skipped = true
								}
							}
							v.Replacing = false
							kind := "Download"
							if err != nil {
								kind = "Failed"
							}
							if err == nil {
								v.Missing = false
								v.AirDate = selected.AirDate
								v.LocalPath = selected.LocalPath
								v.LocalRevision = selected.LocalRevision
								a.syncWorker.dirty.Store(true)
								v.Upgrade = 0
								v.Height = selected.Height
								v.Technical = selected.Technical
								v.DownloadSeconds = max(int64(1), int64(time.Since(started).Seconds()))
								v.Bytes = selected.Bytes
								if selected.staged != "" {
									v.Status = "Processing"
									var modified, size int64
									fmt.Sscanf(v.LocalRevision, "%d-%d", &modified, &size)
									a.arr.enqueueDownload(arrItem{c.ID, v.ID, c.Title + " · " + v.Title, c.Base, selected.staged, size, modified}, filepath.Join(c.Folder, v.LocalPath), selected.DownloadQuality, selected.Height)
								} else {
									a.channels[ci].recordLocal(*v)
									if selected.Replacing {
										go a.arrNew(c.ID, v.ID)
									}
								}
							}
							v.Finished = time.Now().Unix()
							a.save()
							level := "Info"
							if err != nil {
								level = "Error"
							}
							message := kind + " · " + c.Title + " · " + v.Title
							if err != nil {
								message += " · " + v.Error
							}
							a.event("Download", level, message)
							other := a.links
							other.Plex = ""
							if err != nil || selected.staged == "" {
								go other.notify(Event{kind, c.Title, v.ID, v.Title})
							}
							if err == nil && selected.staged == "" {
								events := []string{"Import"}
								if selected.Replacing {
									events = []string{"Upgrade", "UpgradeDelete"}
								}
								done := true
								for _, job := range c.Videos {
									if job.Status == "Queued" || job.Status == "Downloading" {
										done = false
										break
									}
								}
								if done {
									events = append(events, "Complete")
								}
								a.plexChanged(c, events...)
							}
						} else {
							v.DownloadQuality = selected.DownloadQuality
							v.Stage = selected.Stage
							v.Transfer = selected.Transfer
							v.Progress = p
						}
						return
					}
				}
			}
		}
	}
	e := a.download(temp, item, &selected, func(p float64) { update(p, false, nil) })
	if videoSource(item, selected) == "YouTube" {
		a.Lock()
		a.youtubeLast = time.Now()
		a.Unlock()
	}
	update(100, true, e)
}
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Arr-Version", "0.1-0099")
	build := buildRef
	if build == "" {
		build = w.Header().Get("X-Arr-Version")
	}
	w.Header().Set("X-Arr-Build", build)
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; media-src 'self' blob:; img-src data: https://yt3.googleusercontent.com https://yt3.ggpht.com https://m.media-amazon.com https://static.tvmaze.com https://i.ytimg.com https://www.svtstatic.se https://imageproxy.a2d.tv https://*.nrk.no https://*.dr.dk https://*.yle.fi https://*.vimeocdn.com https://*.ttvnw.net https://*.jtvnw.net https://*.twitchcdn.net; frame-ancestors 'none'; base-uri 'none'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	prefs := a.prefs()
	if !allowed(prefs.Hosts, r.Host) {
		http.Error(w, "Host not allowed", 403)
		return
	}
	if prefs.Base != "" && r.URL.Path == prefs.Base {
		http.Redirect(w, r, prefs.Base+"/", http.StatusTemporaryRedirect)
		return
	}
	if prefs.Base != "" && strings.HasPrefix(r.URL.Path, prefs.Base+"/") {
		r.URL.Path = strings.TrimPrefix(r.URL.Path, prefs.Base)
	}
	if r.URL.Path == "/playarr" || r.URL.Path == "/playarr/" {
		http.Redirect(w, r, prefs.Base+"/", http.StatusTemporaryRedirect)
		return
	}
	if r.URL.Path == "/logout" && r.Method == "POST" {
		if c, e := r.Cookie(sessionCookie); e == nil {
			a.Lock()
			delete(a.sys.Sessions, c.Value)
			a.Unlock()
		}
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/v1/") {
		a.automation(w, r)
		return
	}
	links := a.connections()
	openWeb := a.loginDisabled || links.Open
	if !openWeb {
		user, pw, ok := r.BasicAuth()
		if !a.session(r) && (!ok || !a.authenticate(user, pw)) {
			if r.URL.Path == "/" && strings.Contains(r.Header.Get("Accept"), "text/html") {
				a.login(w, r)
				return
			}
			// Never challenge background requests with a browser password dialog.
			http.Error(w, "Sign in", 401)
			return
		}
	}
	if r.URL.Path == "/api/youtubeSession" {
		manageYTSession(w, r, a.config)
		return
	}
	if r.URL.Path == "/api/youtubeStatus" || r.URL.Path == "/api/youtubeTest" {
		if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" {
			http.Error(w, "Invalid request", 403)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(a.ytGate.status(r.Context(), a.config, r.URL.Path == "/api/youtubeTest"))
		return
	}
	if r.URL.Path == "/api/transcoder" {
		var c arrCommand
		if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&c) != nil {
			http.Error(w, "Invalid transcoder request", 403)
			return
		}
		a.arrAction(w, r, c)
		return
	}
	if r.URL.Path == "/api/play" && (r.Method == "GET" || r.Method == "HEAD") {
		a.serveVideo(w, r)
		return
	}
	if r.URL.Path == "/api/profile-list" && r.Method == "GET" {
		var names []string
		for _, p := range prefs.Profiles {
			names = append(names, p.Name)
		}
		json.NewEncoder(w).Encode(names)
		return
	}
	if r.URL.Path == "/api/tools" {
		a.toolsAPI(w, r)
		return
	}
	if r.URL.Path == "/api/system" {
		a.system(w, r)
		return
	}
	if r.URL.Path == "/api/folders" && r.Method == "GET" {
		a.folders(w, r)
		return
	}
	if r.URL.Path == "/api/playback-sync" {
		var req struct {
			Seed bool
			syncRequest
			File playbackFile
			Mark playbackMark
		}
		if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&req) != nil {
			http.Error(w, "Invalid input", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Op {
		case "overview", "capacity", "audit", "timer", "cache", "clearCache", "reports", "folders", "restoreSnapshot":
			result, err := a.hub(r.Context(), req.syncRequest)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(result)
			return
		}
		if req.Op == "mark" {
			if req.Mark.MS < 0 || req.Mark.MS > 31536000000 {
				http.Error(w, "Invalid position", 400)
				return
			}
			if e := a.setWatch(req.File, req.Mark, false, req.Seed); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(true)
			return
		}
		result, e := a.managePlayback(r.Context(), req.syncRequest)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		if req.Op == "enable" || req.Op == "remove" {
			a.Lock()
			a.libraryVersion = ""
			a.Unlock()
		}
		json.NewEncoder(w).Encode(result)
		return
	}
	if r.URL.Path == "/api/media-index" {
		var q libraryQuery
		if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&q) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		cfg := a.connections()
		if cfg.Rules[q.Server].Disabled {
			http.Error(w, "connection disabled", 400)
			return
		}
		addr, key := cfg.Plex, cfg.Token
		if q.Server == "Jellyfin" {
			addr, key = cfg.Jellyfin, ""
		}
		result, err := q.lookup(r.Context(), addr, key)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
		return
	}
	if r.URL.Path == "/api/connect" {
		a.manage(w, r)
		return
	}
	if r.URL.Path == "/api/storage" {
		a.storageAPI(w, r)
		return
	}
	if r.Method == "GET" && (r.URL.Path == "/" || r.URL.Path == "/playarr" || r.URL.Path == "/playarr/") {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		htmlPage := strings.Replace(page, "__ARR_BUILD__", html.EscapeString(build), 1)
		htmlPage = strings.Replace(htmlPage, "__NO_LOGIN__", strconv.FormatBool(a.loginDisabled), 1)
		mode := "protected"
		if openWeb {
			mode = "open"
		}
		htmlPage = strings.Replace(htmlPage, "__ACCESS_MODE__", mode, 1)
		htmlPage = strings.ReplaceAll(htmlPage, "__INSTANCE__", html.EscapeString(prefs.Name))
		htmlPage = strings.ReplaceAll(htmlPage, "__DENSITY__", map[bool]string{true: "compact"}[prefs.Compact])
		htmlPage = strings.ReplaceAll(htmlPage, "__EXPIRY__", strconv.Itoa(prefs.ExpiryDays))
		htmlPage = strings.ReplaceAll(htmlPage, "__ZONE__", html.EscapeString(prefs.Zone))
		display, _ := json.Marshal([]any{prefs.DateFormat, prefs.TwelveHour, prefs.RelativeDates})
		htmlPage = strings.ReplaceAll(htmlPage, "__DISPLAY_PREFS__", string(display))
		w.Write([]byte(htmlPage))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "GET" && r.URL.Path == "/api/library" {
		a.serveLibrary(w, r)
		return
	}
	if r.Method != "POST" || r.Header.Get("X-PlayArr") != "1" || !strings.HasPrefix(r.URL.Path, "/api/") {
		http.Error(w, "Invalid request", 400)
		return
	}
	a.command(w, r, strings.TrimPrefix(r.URL.Path, "/api/"))
}
func (a *App) command(w http.ResponseWriter, r *http.Request, action string) {
	a.Lock()
	ready := a.storage.Ready
	a.Unlock()
	if !ready {
		http.Error(w, "Complete storage setup first", 409)
		return
	}

	var req struct {
		Title, Artwork                                                                    string
		Background                                                                        bool
		Detailed                                                                          bool
		IMDb, Year, Profile, Root, URL, Folder, Channel, Video, Service, Kind, Tags, Mode string
		SeasonFolders                                                                     *bool
		Monitor                                                                           bool
	}
	req.Monitor = action == "add" || action == "import"
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&req) != nil {
		http.Error(w, "Invalid input", 400)
		return
	}
	c := Channel{ID: req.Channel}
	var e error
	if action == "rename-preview" {
		files, err := a.renamePreview(req.Channel)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if req.Detailed {
			a.Lock()
			defer a.Unlock()
			for _, item := range a.channels {
				if item.ID == req.Channel {
					json.NewEncoder(w).Encode(map[string]any{"Files": files, "Folder": a.sys.Pref.folderProposal(item), "Base": item.Base, "Current": item.Folder})
					return
				}
			}
			http.Error(w, "Title missing", 404)
			return
		}
		json.NewEncoder(w).Encode(files)
		return
	}
	if action == "roots" {
		json.NewEncoder(w).Encode(a.scanRoots(req.Kind, req.Root))
		return
	}
	prefs := a.prefs()
	service := req.Service
	if service == "SVT Movies" {
		service = "SVT Play"
	}
	if service == "YouTube videos" {
		service = "YouTube"
	}
	if (action == "search" || action == "discover") && (prefs.Disabled[service] || prefs.Sources[service].NoSearch) || (action == "import" || action == "add" || action == "single" || action == "preview") && prefs.Disabled[serviceName(Channel{Source: req.URL})] {
		http.Error(w, "Source disabled in Settings → Services", 400)
		return
	}
	if action == "import" {
		c, e = providerWithHistory(withFolder(r.Context(), req.Folder), req.URL, req.Kind, false, true)
		if e == nil {
			kind := c.Kind
			if c.Source == "" || c.Kind == "Creators" {
				kind = "Content Creators"
			}
			if kind != req.Kind {
				http.Error(w, "Choose a result matching the root folder type", 400)
				return
			}
			if c.Kind == "Movies" {
				_ = a.movieInfo(r.Context(), &c, "", "")
			}
			c.Imported = true
			c.Folder = req.Folder
			c.Base = req.Root
			e = a.change("add", c, "", req.Monitor)
		}
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(c.ID)
		return
	}
	if action == "discover" {
		hits, err := discoveryHits(r.Context(), req.Service, req.Kind, req.URL, time.Now())
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(hits)
		return
	}
	if action == "search" {
		if req.Service == "YouTube" && (req.Kind == "Movies" || req.Kind == "TV Shows") {
			req.Service = "YouTube videos"
		}
		if req.Service == "SVT Play" && req.Kind == "Movies" {
			req.Service = "SVT Movies"
		}
		hits, err := searchCatalogue(r.Context(), req.Service, req.URL, req.Kind)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(hits)
		return
	}
	if action == "add-status" {
		json.NewEncoder(w).Encode(a.adds.status(req.Channel))
		return
	}
	var root *Storage
	run := func(ctx context.Context, token string) (Channel, error) {
		action, req, c, e := action, req, c, e
		if action == "preview" || action == "add" || action == "refresh" || action == "single" {
			var priorMovie *ShowDetails
			if action == "refresh" {
				a.Lock()
				for _, item := range a.channels {
					if item.ID == req.Channel {
						req.URL = item.Source
						req.Folder = item.Folder
						req.Kind = item.Kind
						if item.Kind == "Movies" && item.Details != nil {
							req.IMDb = item.Details.Externals.IMDB
							req.Year = item.Details.Premiered
							d := *item.Details
							priorMovie = &d
						}
						break
					}
				}
				a.Unlock()
			}
			if req.URL == "" {
				req.URL = req.Channel
			}
			if a.prefs().Disabled[serviceName(Channel{Source: req.URL})] {
				return c, errors.New("Source disabled")
			}
			if action == "add" {
				req.Folder = ""
			}
			c, e = providerWithHistory(withFolder(ctx, req.Folder), req.URL, req.Kind, action == "single", action == "add" || action == "refresh")
			if e == nil && c.Kind == "Movies" && action != "single" {
				c.Details = priorMovie
				e = a.movieInfo(ctx, &c, req.IMDb, req.Year)
				if action == "preview" {
					c.Folder = movieName(c, nil)
				}
			}
			if e == nil && (action == "preview" || action == "add") {
				if folder := a.prefs().folderProposal(c); folder != "" {
					c.Folder = folder
				}
			}
			if e == nil && action != "preview" && action != "single" && c.ID != req.Channel {
				e = errors.New("Source changed")
			}
			if action == "add" || action == "single" {
				c.Profile = req.Profile
			}
			if action == "add" {
				c.Mode = req.Mode
				if req.Mode != "" {
					req.Monitor = req.Mode != "Off"
				}
				c.Base = ""
				c.Tags = req.Tags
				c.SeasonFolders = req.SeasonFolders
			}
			if action == "single" && e == nil {
				action = "add"
				req.Monitor = false
				c.Folder = "Single " + key(c.Source)
			}
		}
		if e == nil && action != "preview" {
			if token != "" {
				action = "complete"
				req.Video = token
			}
			e = a.changeAtRoot(action, c, req.Video, req.Monitor, root)
		}
		return c, e
	}
	if action == "add" && req.Background {
		a.Lock()
		snapshot := a.storage
		a.Unlock()
		root = &snapshot
		prepare := func(token string) (string, error) {
			if !strings.HasPrefix(req.URL, "https://") && !handle.MatchString(req.URL) {
				return "", errors.New("Invalid source URL")
			}
			if !regexp.MustCompile(`^[a-zA-Z0-9_-]{1,160}$`).MatchString(req.Channel) {
				return "", errors.New("Invalid channel ID")
			}
			title := strings.TrimSpace(req.Title)
			if title == "" {
				title = req.Channel
			}
			seed := Channel{ID: req.Channel, Title: title, Source: req.URL, Kind: req.Kind, Profile: req.Profile, Tags: req.Tags, SeasonFolders: req.SeasonFolders, Mode: req.Mode, InitialScan: token, Videos: []Video{}}
			seed.Folder = a.prefs().folderProposal(seed)
			if seed.Folder == "" {
				seed.Folder = req.Channel
			}
			if strings.HasPrefix(req.Artwork, "https://") {
				seed.Art = req.Artwork
			}
			return seed.ID, a.changeAtRoot("add", seed, "", req.Monitor, root)
		}
		job, err := a.adds.submit("add:"+req.Channel, prepare, func(token string) (Channel, error) {
			item, err := run(context.Background(), token)
			if err != nil {
				a.markScanFailed(token)
			}
			return item, err
		})
		if err != nil {
			http.Error(w, err.Error(), 429)
			return
		}
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(job)
		return
	}
	c, e = run(r.Context(), "")
	if e != nil {
		http.Error(w, e.Error(), 400)
		return
	}
	json.NewEncoder(w).Encode(c)
}
func env(k, d string) string {
	if x := os.Getenv(k); x != "" {
		return x
	}
	return d
}
func main() {
	launchUpdate(os.Getenv("PLAYARR_CONFIG"))
	if len(os.Args) == 2 && os.Args[1] == "init-dsm" {
		if err := install(os.Getenv("PLAYARR_CONFIG")); err != nil {
			log.Fatal(err)
		}
		return
	}
	a := open(env("PLAYARR_CONFIG", "config"), env("PLAYARR_MEDIA", "media"))
	a.password = os.Getenv("PLAYARR_PASSWORD")
	if os.Getenv("PLAYARR_DSM") == "1" {
		a.initDSM()
	}
	updateAllowed = deployment() != "Standalone"
	if !a.loginDisabled && a.account == nil && len(a.password) == 0 {
		log.Fatal("Set a nonempty PLAYARR_PASSWORD")
	}
	a.ytGate.restore(a.config)
	if os.Getenv("PLAYARR_DSM") == "1" {
		startVideoTools(a.config)
	}
	go a.exportPlex()
	a.startArr(a.config)
	if e := a.loadConnections(); e != nil {
		log.Fatal(e)
	}
	go func() {
		for {
			if run := a.claimDownload(); run != nil {
				go run()
			} else {
				time.Sleep(time.Second)
			}
		}
	}()
	a.Lock()
	var missing []Channel
	for _, c := range a.channels {
		if c.Kind == "TV Shows" && strings.HasPrefix(c.Source, svt+"/") {
			for _, v := range c.Videos {
				if v.Season == 0 && v.SeasonName == "" {
					missing = append(missing, Channel{ID: c.ID, Source: c.Source, Kind: c.Kind})
					break
				}
			}
		}
	}
	a.Unlock()
	go func() {
		for _, c := range missing {
			if b, e := request(context.Background(), c.Source, nil, ""); e == nil {
				fresh := Channel{ID: c.ID, Source: c.Source, Kind: c.Kind}
				if svtProgramme(b, &fresh) == nil && len(fresh.Videos) > 0 {
					a.change("metadata", fresh, "", false)
				}
			}
		}
	}()
	a.restoreHold()
	a.reporting()
	go a.playbackLoop()
	go a.tick()
	if os.Getenv("PLAYARR_DSM") == "1" {
		go func() {
			for range time.Tick(time.Hour) {
				a.checkTools("all")
			}
		}()
	}
	server := http.Server{Addr: env("PLAYARR_ADDR", "127.0.0.1:"+loopbackPort), Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 150 * time.Second}
	if os.Getenv("PLAYARR_DSM") == "1" {
		startDSM(a)
	}
	log.Print("PlayArr listening on ", server.Addr)
	log.Fatal(server.ListenAndServe())
}

// Caller holds the library lock. Preview skips only the inter-download delay.
func (a *App) pickDownload(preview bool) (Channel, *Video) {
	running := map[string]int{}
	inFlight := map[[2]string]bool{}
	for _, c := range a.channels {
		for i := range c.Videos {
			if v := &c.Videos[i]; v.Status == "Downloading" {
				if v.URL != "" || videoID.MatchString(v.ID) {
					inFlight[[2]string{v.ID, v.URL}] = true
				}
				running[videoSource(c, *v)]++
			}
		}
	}

	var item Channel
	var pick *Video
	now := time.Now()
	if z, e := time.LoadLocation(a.sys.Pref.Zone); e == nil {
		now = now.In(z)
	}
	for _, c := range a.channels {
		for i := range c.Videos {
			v := &c.Videos[i]
			p := a.sys.Pref
			if v.Status != "Queued" {
				continue
			}
			if inFlight[[2]string{v.ID, v.URL}] {
				continue
			}
			source := videoSource(c, *v)
			if videoToolError(source) != nil {
				continue
			}
			if preview && source != "YouTube" {
				continue
			}
			if source == "YouTube" && a.ytGate.paused() {
				continue
			}
			if source == "YouTube" && youtubeDelay(p.Sources[source].YouTubeDelay) > 0 && (running[source] > 0 || !preview && now.Before(a.youtubeLast.Add(youtubeDelay(p.Sources[source].YouTubeDelay)))) {
				continue
			}
			if v.Hold || v.NextTry > now.Unix() || !p.Sources[source].allowedAt(now) || running[source] >= max(1, p.Sources[source].Parallel) || p.Disabled[source] || now.Before(videoLimit(*v).paused()) {
				continue
			}
			better := pick == nil
			if pick != nil {
				urgent, previous := p.urgent(*v, now), p.urgent(*pick, now)
				switch {
				case v.Rank != pick.Rank:
					better = v.Rank > pick.Rank
				case urgent != previous:
					better = urgent
				case urgent && v.Expires != pick.Expires:
					better = v.Expires < pick.Expires
				default:
					better = p.priority(c, *v) < p.priority(item, *pick)
				}
			}
			if better {
				pick = v
				item = c
			}
		}
	}
	return item, pick
}
