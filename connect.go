package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type ConnectionRule struct {
	Triggers                           []string
	Name                               string
	Disabled, SkipDownload, SkipFailed bool
}
type Connections struct {
	Webhooks                                                                                                   map[string]string
	PlexID                                                                                                     string
	Rules                                                                                                      map[string]ConnectionRule
	FullAccess                                                                                                 bool
	Open                                                                                                       bool
	OMDb, Key, Plex, Section, Token, TV4Token, Discord, Slack, Webhook, Ntfy, Gotify, Telegram, Jellyfin, Emby string
}
type Event struct {
	EventType, Channel, Video, Title string
}

func (a *App) loadConnections() error {
	path := filepath.Join(a.config, "connections.json")
	b, e := os.ReadFile(path)
	if os.IsNotExist(e) {
		a.links.PlexID = rand.Text()
		a.links.Key = rand.Text()
		return writePrivate(path, a.links)
	}
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &a.links); e != nil {
		return e
	}
	// Mirror Open for older builds that still read FullAccess.
	a.links.FullAccess = a.links.Open
	if a.links.PlexID == "" {
		a.links.PlexID = key("plex:" + a.links.Key)
	}
	if a.links.Key == "" {
		return errors.New("missing API key")
	}
	return nil
}
func (a *App) connections() Connections { a.Lock(); defer a.Unlock(); return a.links }

func (c Connections) destinations() map[string]string {
	out := map[string]string{"Plex": c.Plex, "Discord": c.Discord, "Slack": c.Slack, "Webhook": c.Webhook, "Ntfy": c.Ntfy, "Gotify": c.Gotify, "Telegram": c.Telegram, "Jellyfin": c.Jellyfin, "Emby": c.Emby}
	for id, url := range c.Webhooks {
		if strings.HasPrefix(id, "Webhook-") {
			out[id] = url
		}
	}
	return out
}
func (c Connections) validate() error {
	for name, raw := range c.destinations() {
		if raw == "" {
			continue
		}
		u, e := url.Parse(raw)
		if e != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") {
			return fmt.Errorf("invalid %s URL", name)
		}
		switch name {
		case "Telegram":
			if u.Scheme != "https" || u.Host != "api.telegram.org" || !strings.HasSuffix(u.Path, "/sendMessage") || u.Query().Get("chat_id") == "" {
				return errors.New("Enter a Telegram bot sendMessage URL with chat_id")
			}
		case "Jellyfin", "Emby":
			if u.Query().Get("api_key") == "" {
				return errors.New("Include api_key in the server URL")
			}
		case "Plex":
			if u.RawQuery != "" || c.Token == "" || (c.Section != "" && !regexp.MustCompile("^[0-9]+$").MatchString(c.Section)) {
				return errors.New("Sign in and select a Plex server")
			}
		case "Discord":
			if u.Scheme != "https" || u.Host != "discord.com" || !strings.HasPrefix(u.Path, "/api/webhooks/") {
				return errors.New("use a Discord HTTPS webhook URL")
			}
		case "Slack":
			if u.Scheme != "https" || u.Host != "hooks.slack.com" || !strings.HasPrefix(u.Path, "/services/") {
				return errors.New("use a Slack HTTPS webhook URL")
			}
		}
	}
	return nil
}
func (c Connections) deliver(agent string, event Event) error {
	dest := c.destinations()[agent]
	if dest == "" {
		return errors.New("configure and save this connection first")
	}
	msg := "PlayArr · " + event.EventType + " · " + event.Channel + " · " + event.Title
	var body any = event
	method := "POST"
	var mediaKey string
	switch agent {
	case "Jellyfin", "Emby":
		if event.EventType != "Download" && event.EventType != "Test" {
			return nil
		}
		u, _ := url.Parse(dest)
		mediaKey = u.Query().Get("api_key")
		u.RawQuery = ""
		path := "/Library/Refresh"
		if event.EventType == "Test" {
			method = "GET"
			path = "/System/Info"
		}
		dest = strings.TrimRight(u.String(), "/") + path
		body = nil
	case "Telegram", "Gotify":
		body = map[string]string{"message": msg}
		if agent == "Telegram" {
			body = map[string]string{"text": msg}
		}
	case "Plex":
		if c.Section == "" {
			if event.EventType != "Test" {
				return errors.New("Plex refresh requires a media folder")
			}
			_, err := c.sections(context.Background())
			return err
		}
		method = "GET"
		dest = strings.TrimRight(dest, "/") + "/library/sections/" + c.Section
		if event.EventType != "Test" {
			dest += "/refresh"
		}
	case "Discord":
		body = map[string]any{"content": msg, "allowed_mentions": map[string]any{"parse": []string{}}}
	case "Slack":
		body = map[string]any{"text": strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(msg), "mrkdwn": false}
	}
	var data []byte
	if method == "POST" {
		if agent == "Ntfy" {
			data = []byte(msg)
		} else if body != nil {
			data, _ = json.Marshal(body)
		}
	}
	req, e := http.NewRequest(method, dest, bytes.NewReader(data))
	if e != nil {
		return errors.New("invalid URL")
	}
	if mediaKey != "" {
		req.Header.Set("X-Emby-Token", mediaKey)
	} else if agent == "Ntfy" {
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	} else if agent == "Plex" {
		req.Header.Set("X-Plex-Token", c.Token)
		req.Header.Set("X-Plex-Client-Identifier", c.PlexID)
		req.Header.Set("X-Plex-Product", "PlayArr")
		req.Header.Set("X-Plex-Version", "0.1")
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := client.Do(req)
	if e != nil {
		return errors.New("connection failed, check address and TLS")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s returned HTTP %d", agent, res.StatusCode)
	}
	return nil
}
func (c Connections) notify(event Event) {
	for name, dest := range c.destinations() {
		rule := c.Rules[name]
		if rule.Disabled || (event.EventType == "Download" && rule.SkipDownload) || (event.EventType == "Failed" && rule.SkipFailed) {
			continue
		}
		if dest == "" || (name == "Plex" && event.EventType != "Download") {
			continue
		}
		if e := c.deliver(name, event); e != nil {
			log.Print(name, " delivery: ", e)
		}
	}
}
func (a *App) manage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "POST" && r.Header.Get("X-PlayArr") == "1" {
		var p struct {
			Rule                                                                                                  *ConnectionRule
			Action, Agent, Session                                                                                string
			FullAccess                                                                                            bool
			Open                                                                                                  bool
			OMDb, Plex, Section, Token, TV4Token, Discord, Slack, Webhook, Ntfy, Gotify, Telegram, Jellyfin, Emby *string
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&p) != nil {
			http.Error(w, "Invalid input", 400)
			return
		}
		if p.Action == "plexLibraries" && p.Plex != nil {
			list, e := a.plexChoices(r.Context(), p.Session, *p.Plex)
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(list)
			return
		}
		if p.Action == "plexStart" || p.Action == "plexPoll" {
			result, err := a.plexAuth(r.Context(), p.Action == "plexStart", p.Session)
			if err != nil {
				http.Error(w, err.Error(), 400)
				return
			}
			json.NewEncoder(w).Encode(result)
			return
		}
		a.Lock()
		if p.Session != "" {
			login := a.plexSessions[p.Session]
			if p.Agent != "Plex" || p.Plex == nil || login.servers[*p.Plex] == "" || time.Now().After(login.expires) {
				a.Unlock()
				http.Error(w, "Sign in again and select a Plex server", 400)
				return
			}
			token := login.servers[*p.Plex]
			p.Token = &token
		}
		c := a.links
		switch p.Action {
		case "rotate":
			c.Key = rand.Text()
		case "access":
			c.Open = p.Open
			c.FullAccess = p.Open
		case "save", "test":
			if strings.HasPrefix(p.Agent, "Webhook-") {
				id := p.Agent
				if id == "Webhook-new" && p.Webhook != nil && strings.TrimSpace(*p.Webhook) != "" {
					id = "Webhook-" + rand.Text()
					p.Agent = id
				} else if c.Webhooks[id] == "" {
					a.Unlock()
					http.Error(w, "Choose an existing webhook or enter a URL", 400)
					return
				}
				c.Webhooks = maps.Clone(c.Webhooks)
				if c.Webhooks == nil {
					c.Webhooks = map[string]string{}
				}
				if p.Webhook != nil {
					dest := strings.TrimSpace(*p.Webhook)
					if dest == "" {
						delete(c.Webhooks, id)
					} else {
						c.Webhooks[id] = dest
					}
					p.Webhook = nil
				}
				c.Rules = maps.Clone(c.Rules)
				if c.Rules == nil {
					c.Rules = map[string]ConnectionRule{}
				}
				if c.Webhooks[id] == "" {
					delete(c.Rules, id)
				} else if p.Rule != nil {
					c.Rules[id] = *p.Rule
				}
				p.Rule = nil
			}
			if p.Rule != nil {
				switch p.Agent {
				case "Plex", "Discord", "Slack", "Webhook", "Ntfy", "Gotify", "Telegram", "Jellyfin", "Emby":
					c.Rules = maps.Clone(c.Rules)
					if c.Rules == nil {
						c.Rules = make(map[string]ConnectionRule)
					}
					c.Rules[p.Agent] = *p.Rule
				default:
					a.Unlock()
					http.Error(w, "Unknown connection", 400)
					return
				}
			}
			for dst, src := range map[*string]*string{&c.OMDb: p.OMDb, &c.Plex: p.Plex, &c.Section: p.Section, &c.Token: p.Token, &c.TV4Token: p.TV4Token, &c.Discord: p.Discord, &c.Slack: p.Slack, &c.Webhook: p.Webhook, &c.Ntfy: p.Ntfy, &c.Gotify: p.Gotify, &c.Telegram: p.Telegram, &c.Jellyfin: p.Jellyfin, &c.Emby: p.Emby} {
				if src != nil {
					*dst = strings.TrimSpace(*src)
				}
			}
			if c.Plex != a.links.Plex && p.Token == nil {
				a.Unlock()
				http.Error(w, "Sign in to change Plex servers", 400)
				return
			}
			if c.Plex == "" {
				c.Token = ""
				c.Section = ""
			}
		default:
			a.Unlock()
			http.Error(w, "Unknown action", 400)
			return
		}
		if e := c.validate(); e != nil {
			a.Unlock()
			http.Error(w, e.Error(), 400)
			return
		}
		if p.Action == "test" {
			a.Unlock()
			if e := c.deliver(p.Agent, Event{EventType: "Test", Channel: "PlayArr", Title: "Test notification"}); e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			fmt.Fprint(w, "{}")
			return
		}
		if e := writePrivate(filepath.Join(a.config, "connections.json"), c); e != nil {
			a.Unlock()
			http.Error(w, "Cannot save settings", 500)
			return
		}
		if p.Action == "access" {
			clear(a.sys.Sessions)
		}
		a.links = c
		delete(a.plexSessions, p.Session)
		a.Unlock()
	} else if r.Method != "GET" {
		http.Error(w, "Invalid request", 400)
		return
	}
	c := a.connections()
	json.NewEncoder(w).Encode(map[string]any{"Webhooks": slices.Sorted(maps.Keys(c.Webhooks)), "Rules": c.Rules, "Open": c.Open, "FullAccess": c.Open && c.FullAccess, "Key": c.Key, "Plex": c.Plex, "Section": c.Section, "Token": c.Token != "", "OMDb": c.OMDb != "", "TV4Token": c.TV4Token != "", "Discord": c.Discord != "", "Slack": c.Slack != "", "Webhook": c.Webhook != "", "Ntfy": c.Ntfy != "", "Gotify": c.Gotify != "", "Telegram": c.Telegram != "", "Jellyfin": c.Jellyfin != "", "Emby": c.Emby != ""})
}
func (a *App) automation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	key := a.connections().Key
	if key == "" || subtle.ConstantTimeCompare([]byte(key), []byte(r.Header.Get("X-Api-Key"))) != 1 {
		http.Error(w, `{"error":"API key required"}`, 401)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/api/v1/")
	if r.Method == "GET" {
		a.Lock()
		defer a.Unlock()
		switch action {
		case "recent.rss":
			scheme := "https"
			if r.TLS == nil {
				scheme = "http"
			}
			feed := recentFeed(a.channels, scheme+"://"+r.Host+"/")
			w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
			xml.NewEncoder(w).Encode(feed)
		case "system/status":
			json.NewEncoder(w).Encode(map[string]any{"appName": "PlayArr", "version": release, "ready": a.storage.Ready, "channels": len(a.channels)})
		case "library":
			json.NewEncoder(w).Encode(a.channels)
		case "queue", "history":
			items := []any{}
			for _, c := range a.channels {
				for _, v := range c.Videos {
					if (action == "queue" && (v.Status == "Queued" || v.Status == "Downloading")) || (action == "history" && (v.Status == "Downloaded" || v.Status == "Failed")) {
						items = append(items, struct {
							Channel string
							Video
						}{c.ID, v})
					}
				}
			}
			json.NewEncoder(w).Encode(items)
		default:
			http.NotFound(w, r)
		}
		return
	}
	switch action {
	case "preview", "add", "refresh", "monitor", "queue", "cancel", "delete":
		if r.Method == "POST" {
			a.command(w, r, action)
			return
		}
	}
	http.Error(w, `{"error":"unknown operation"}`, 404)
}
