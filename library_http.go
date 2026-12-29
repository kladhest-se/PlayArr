package main

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"time"
)

// Legacy callers receive the full array. The UI can request only live queue
// fields until a committed library mutation changes the snapshot version.
type liveJob struct {
	Channel, ID, Stage, Waiting, DownloadQuality string
	Progress                                     float64
	Transfer                                     *TransferSize
}

func (a *App) serveLibrary(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var blocked []liveConversion
	if r.URL.Query().Has("since") {
		blocked = a.arr.blockedConversions()
	}
	a.Lock()
	if a.libraryVersion == "" {
		a.libraryVersion = rand.Text()
	}
	version := a.libraryVersion
	var payload any = a.channels
	if r.URL.Query().Has("since") {
		var full *[]Channel
		if r.URL.Query().Get("since") != version || a.saveErr != nil {
			full = &a.channels
		}
		warning := ""
		if a.saveErr != nil {
			warning = a.saveErr.Error()
		}
		var wanted map[string][]string
		if full != nil {
			wanted = make(map[string][]string)
			for i := range a.channels {
				c := &a.channels[i]
				c.eachWanted(nil, func(v *Video) { wanted[c.ID] = append(wanted[c.ID], v.ID) }, a.sys.Pref)
			}
		}
		var roots []string
		if full != nil && a.db != nil {
			if rows, e := a.db.Query("SELECT DISTINCT json_extract(CAST(data AS TEXT),'$.Local') FROM playback_maps"); e == nil {
				for rows.Next() {
					var root string
					if rows.Scan(&root) == nil {
						roots = append(roots, root)
					}
				}
				rows.Close()
			}
		}
		payload = struct {
			Wanted    map[string][]string `json:",omitempty"`
			SyncRoots []string
			Version   string
			Library   *[]Channel
			Blocked   []liveConversion
			Jobs      []liveJob
			Warning   string
		}{wanted, roots, version, full, blocked, a.liveJobs(), warning}
	}
	data, err := json.Marshal(payload)
	a.Unlock()
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	w.Write(data)
}

func (a *App) liveJobs() []liveJob {
	jobs := []liveJob{}
	p := a.sys.Pref
	now := time.Now()
	if z, e := time.LoadLocation(p.Zone); e == nil {
		now = now.In(z)
	}
	var nextYT *Video
	if now.Before(a.youtubeLast.Add(youtubeDelay(p.Sources["YouTube"].YouTubeDelay))) {
		_, nextYT = a.pickDownload(true)
	}
	running := map[string]int{}
	for _, c := range a.channels {
		for i := range c.Videos {
			v := &c.Videos[i]
			if v.Status == "Downloading" {
				running[videoSource(c, *v)]++
			}
		}
	}
	for _, c := range a.channels {
		for i := range c.Videos {
			v := &c.Videos[i]
			if v.Status != "Queued" && v.Status != "Downloading" {
				continue
			}
			j := liveJob{Channel: c.ID, ID: v.ID, Progress: v.Progress, Stage: v.Stage, DownloadQuality: v.DownloadQuality, Transfer: v.Transfer}
			if v.Status == "Queued" {
				source := videoSource(c, *v)
				rule := p.Sources[source]
				switch {
				case v.Hold:
					j.Waiting = "Paused"
				case a.saveErr != nil:
					j.Waiting = "Waiting for database recovery"
				case !a.storage.Ready:
					j.Waiting = "Finish storage setup"
				case p.Disabled[source]:
					j.Waiting = source + " disabled"
				case source == "YouTube" && a.ytGate.paused():
					j.Waiting = ytWait
				case v.NextTry > now.Unix():
					j.Waiting = "Retry scheduled"
				case !rule.allowedAt(now):
					j.Waiting = "Outside download hours"
				case now.Before(videoLimit(*v).paused()):
					j.Waiting = source + " cooldown"
				case source == "YouTube" && now.Before(a.youtubeLast.Add(youtubeDelay(rule.YouTubeDelay))):
					if v == nextYT {
						j.Waiting = youtubeWait(a.youtubeLast.Add(youtubeDelay(rule.YouTubeDelay)), now)
					} else {
						j.Waiting = "Waiting in line"
					}
				case source == "YouTube" && youtubeDelay(rule.YouTubeDelay) > 0 && running[source] > 0:
					j.Waiting = "Waiting for current YouTube download"
				case running[source] >= max(1, rule.Parallel):
					j.Waiting = "Waiting for a free " + source + " slot"
				default:
					j.Waiting = "Waiting for worker"
				}
			}
			jobs = append(jobs, j)
		}
	}
	return jobs
}

type liveConversion struct{ Channel, ID, State, Detail string }

func (q *arrQueue) blockedConversions() []liveConversion {
	q.Lock()
	defer q.Unlock()
	var blocked []liveConversion
	for _, j := range q.Jobs {
		if j.Target != "" && (j.State == "Failed" || j.State == "Cancelled") {
			blocked = append(blocked, liveConversion{j.Channel, j.Episode, j.State, j.Detail})
		}
	}
	return blocked
}
