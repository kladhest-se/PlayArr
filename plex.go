package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type plexLogin struct {
	code    string
	id      int64
	expires time.Time
	servers map[string]string
}

func plexAPI(ctx context.Context, method, path, client, token string, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, "https://plex.tv/api/v2/"+path, nil)
	if e != nil {
		return e
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Product", "PlayArr")
	req.Header.Set("X-Plex-Version", "0.1")
	req.Header.Set("X-Plex-Client-Identifier", client)
	if token != "" {
		req.Header.Set("X-Plex-Token", token)
	}
	h := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := h.Do(req)
	if e != nil {
		return errors.New("Cannot reach Plex")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 || json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(out) != nil {
		return errors.New("Plex sign-in failed. Please retry.")
	}
	return nil
}

func (a *App) plexAuth(ctx context.Context, start bool, session string) (any, error) {
	client := a.connections().PlexID
	var pin struct {
		ID              int64
		Code, AuthToken string
	}
	expired := errors.New("Plex sign-in expired. Sign in again.")
	if start {
		if e := plexAPI(ctx, "POST", "pins?strong=true", client, "", &pin); e != nil {
			return nil, e
		}
		if pin.ID <= 0 || pin.Code == "" {
			return nil, expired
		}
		session = rand.Text()
		a.Lock()
		a.plexSessions = map[string]plexLogin{session: {id: pin.ID, code: pin.Code, expires: time.Now().Add(5 * time.Minute)}}
		a.Unlock()
		time.AfterFunc(5*time.Minute, func() { a.Lock(); delete(a.plexSessions, session); a.Unlock() })
		return map[string]string{"Session": session, "URL": "https://app.plex.tv/auth#?clientID=" + url.QueryEscape(client) + "&code=" + url.QueryEscape(pin.Code) + "&context%5Bdevice%5D%5Bproduct%5D=PlayArr"}, nil
	}
	a.Lock()
	login, ok := a.plexSessions[session]
	a.Unlock()
	if !ok || time.Now().After(login.expires) {
		return nil, expired
	}
	if e := plexAPI(ctx, "GET", "pins/"+strconv.FormatInt(login.id, 10)+"?code="+url.QueryEscape(login.code), client, "", &pin); e != nil {
		return nil, e
	}
	if pin.AuthToken == "" {
		return map[string]bool{"Pending": true}, nil
	}
	var devices []struct {
		Name, Provides, AccessToken string
		Owned                       bool
		Connections                 []struct {
			URI          string
			Local, Relay bool
		}
	}
	if e := plexAPI(ctx, "GET", "resources?includeHttps=1&includeRelay=0", client, pin.AuthToken, &devices); e != nil {
		return nil, e
	}
	login.servers = map[string]string{}
	var servers []map[string]string
	for _, d := range devices {
		if !strings.Contains(d.Provides, "server") || d.AccessToken == "" {
			continue
		}
		for _, conn := range d.Connections {
			u, e := url.Parse(conn.URI)
			if e != nil || conn.Relay || u.Scheme != "https" || u.User != nil || !strings.HasSuffix(u.Hostname(), ".plex.direct") || u.RawQuery != "" || u.Fragment != "" {
				continue
			}
			addr := "https://" + u.Host
			login.servers[addr] = d.AccessToken
			name := d.Name
			if !d.Owned {
				name += " (shared)"
			}
			label := name + " · Remote"
			if conn.Local {
				label = name + " · Local"
			}
			servers = append(servers, map[string]string{"URL": addr, "Name": label})
		}
	}
	if len(servers) == 0 {
		return nil, errors.New("No accessible Plex servers with secure connections found. Check Plex server settings.")
	}
	a.Lock()
	defer a.Unlock()
	if _, ok := a.plexSessions[session]; !ok {
		return nil, expired
	}
	a.plexSessions[session] = login
	return map[string]any{"Servers": servers}, nil
}

type plexSection struct {
	Key, Type string
	Location  []struct{ Path string }
}
type plexTarget struct{ section, folder string }

func (c Connections) plexRequest(ctx context.Context, route string, out any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(c.Plex, "/")+"/library/sections"+route, nil)
	if e != nil {
		return errors.New("Invalid Plex address")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Plex-Token", c.Token)
	req.Header.Set("X-Plex-Client-Identifier", c.PlexID)
	req.Header.Set("X-Plex-Product", "PlayArr")
	req.Header.Set("X-Plex-Version", "0.1")
	h := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := h.Do(req)
	if e != nil {
		return errors.New("Cannot reach Plex. Check the server address and TLS.")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return errors.New("Plex returned " + res.Status)
	}
	if out != nil && json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(out) != nil {
		return errors.New("Invalid Plex library response")
	}
	return nil
}
func (c Connections) sections(ctx context.Context) ([]plexSection, error) {
	var data struct {
		MediaContainer struct{ Directory []plexSection }
	}
	if e := c.plexRequest(ctx, "", &data); e != nil {
		return nil, e
	}
	var valid []plexSection
	for _, s := range data.MediaContainer.Directory {
		if _, e := strconv.ParseUint(s.Key, 10, 64); e != nil || len(s.Location) == 0 || (s.Type != "movie" && s.Type != "show") {
			continue
		}
		valid = append(valid, s)
	}
	if len(valid) == 0 {
		return nil, errors.New("No accessible Plex video libraries found")
	}
	return valid, nil
}
func plexTargets(sections []plexSection, item Channel) map[plexTarget]bool {
	matches, fallback := map[plexTarget]bool{}, map[plexTarget]bool{}
	if !importName(item.Folder) || strings.Contains(item.Folder, "\\") {
		return matches
	}
	full := filepath.Join(item.Base, item.Folder)
	for _, s := range sections {
		for _, l := range s.Location {
			if l.Path == "" {
				continue
			}
			root := strings.TrimRight(l.Path, "/\\")
			sep := "/"
			if strings.Contains(l.Path, "\\") {
				sep = "\\"
			}
			if full == root || strings.HasPrefix(full, root+sep) {
				matches[plexTarget{s.Key, full}] = true
			} else if item.Kind == "Movies" && s.Type == "movie" || item.Kind == "TV Shows" && s.Type == "show" || item.Kind == "Creators" || item.Kind == "" {
				fallback[plexTarget{s.Key, root + sep + item.Folder}] = true
			}
		}
	}
	if len(matches) > 0 {
		return matches
	}
	return fallback
}
func (c Connections) scanPlex(item Channel) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if c.Section != "" {
		if _, err := strconv.ParseUint(c.Section, 10, 64); err != nil {
			return errors.New("Invalid Plex section")
		}
		return c.plexRequest(ctx, "/"+c.Section+"/refresh", nil)
	}
	sections, e := c.sections(ctx)
	if e != nil {
		return e
	}
	targets := plexTargets(sections, item)
	if len(targets) == 0 {
		return errors.New("No matching Plex library for " + item.Title)
	}
	var problem error
	for t := range targets {
		if err := c.plexRequest(ctx, "/"+t.section+"/refresh?path="+url.QueryEscape(t.folder), nil); err != nil {
			problem = err
		}
	}
	return problem
}
func (r ConnectionRule) wantsPlex(events ...string) bool {
	if r.Disabled {
		return false
	}
	for _, event := range events {
		if r.Triggers == nil {
			if !r.SkipDownload && (event == "Import" || event == "Upgrade" || event == "Delete" || event == "Rename" || event == "FileDelete" || event == "UpgradeDelete") {
				return true
			}
		} else if slices.Contains(r.Triggers, event) {
			return true
		}
	}
	return false
}

// Called under the app lock. Only copy the folder identity into the background job.
func (a *App) plexChanged(c Channel, events ...string) {
	links := a.links
	if links.Plex == "" || !links.Rules["Plex"].wantsPlex(events...) {
		return
	}
	item := Channel{Base: c.Base, Folder: c.Folder, Kind: c.Kind, Title: c.Title}
	go func() {
		if e := links.scanPlex(item); e != nil {
			a.event("Plex", "Error", e.Error())
		}
	}()
}
