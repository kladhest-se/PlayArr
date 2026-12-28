package main

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var cooling = errors.New("Provider temporarily paused. See Settings → Services")

type limiter struct {
	cooldown    time.Duration
	slot        chan struct{}
	interval    time.Duration
	mu          sync.Mutex
	last, until time.Time
	failures    int
}

func newLimiter(interval time.Duration) *limiter {
	return &limiter{slot: make(chan struct{}, 1), interval: interval}
}

var limits = map[string]*limiter{
	"SVT Play": newLimiter(time.Second),
	"TV4 Play": newLimiter(time.Second),
	"TVmaze":   newLimiter(time.Second),
	"YouTube":  newLimiter(2 * time.Second),
}

func providerName(host string) string {
	for _, s := range publicSources {
		if host == s.host || host == "psapi.nrk.no" && s.name == "NRK TV" {
			return s.name
		}
	}
	for domain, name := range map[string]string{"svt.se": "SVT Play", "svtplay.se": "SVT Play", "tv4play.se": "TV4 Play", "a2d.tv": "TV4 Play", "tvmaze.com": "TVmaze", "youtube.com": "YouTube"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return name
		}
	}
	return ""
}
func videoLimit(v Video) *limiter {
	if src, page := publicPage(v.URL); page != "" {
		return limits[src.name]
	}
	if strings.HasPrefix(v.URL, svt+"/") {
		return limits["SVT Play"]
	}
	if strings.HasPrefix(v.URL, tv4+"/") {
		return limits["TV4 Play"]
	}
	return limits["YouTube"]
}
func (l *limiter) paused() time.Time { l.mu.Lock(); defer l.mu.Unlock(); return l.until }
func (l *limiter) start(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case l.slot <- struct{}{}:
	}
	if err := l.space(ctx); err != nil {
		l.finish()
		return err
	}
	return nil
}
func (l *limiter) finish() { <-l.slot }
func (l *limiter) spacing() time.Duration {
	if l == limits["YouTube"] {
		return currentPolicy().gap
	}
	return l.interval
}
func (l *limiter) space(ctx context.Context) error {
	if time.Now().Before(l.paused()) {
		return cooling
	}
	if delay := time.Until(l.last.Add(l.spacing())); delay > 0 {
		t := time.NewTimer(delay)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	if e := ctx.Err(); e != nil {
		return e
	}
	if time.Now().Before(l.paused()) {
		return cooling
	}
	l.last = time.Now()
	return nil
}
func (l *limiter) response(code int, retry string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if code >= 200 && code < 300 {
		if !now.Before(l.until) {
			l.failures = 0
		}
		return
	}
	if code != 429 && code != 503 && code != 403 {
		return
	}
	until := now.Add(max(l.cooldown, time.Minute<<min(l.failures, 4)))
	l.failures++
	if secs, e := strconv.ParseUint(strings.TrimSpace(retry), 10, 32); e == nil {
		until = later(until, now.Add(time.Duration(secs)*time.Second))
	} else if date, e := http.ParseTime(retry); e == nil {
		until = later(until, date)
	}
	l.until = later(l.until, until)
}
func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func pacingStatus() map[string]string {
	result := map[string]string{}
	for name, l := range limits {
		msg := "One request every " + l.spacing().String()
		if l.spacing() == 0 {
			msg = "No lookup delay"
		}
		if until := l.paused(); time.Now().Before(until) {
			msg = "Paused until " + until.UTC().Format(time.RFC3339)
		}
		result[name] = msg
	}
	return result
}

// Only retain a short tail for split error messages. Never log downloader URLs.
type rateSignal struct {
	tail    string
	limited bool
}

func (s *rateSignal) Write(data []byte) (int, error) {
	x := s.tail + string(data)
	if strings.Contains(x, "HTTP Error 429") || strings.Contains(x, "Too Many Requests") {
		s.limited = true
	}
	s.tail = x[max(0, len(x)-2048):]
	return len(data), nil
}
func pacedTool(ctx context.Context, l *limiter, signal *rateSignal, args ...string) (*exec.Cmd, error) {
	if err := l.start(ctx); err != nil {
		return nil, err
	}
	defer l.finish()
	flags := []string{"--sleep-requests", "1", "--sleep-interval", "2", "--sleep-subtitles", "1", "--concurrent-fragments", "1", "--retries", "2", "--fragment-retries", "2", "--retry-sleep", "http:exp=5:30", "--retry-sleep", "fragment:exp=5:30"}
	cmd := exec.CommandContext(ctx, "yt-dlp", append(flags, args...)...)
	cmd.Stderr = signal
	return cmd, nil
}
func toolOutput(ctx context.Context, l *limiter, args ...string) ([]byte, error) {
	var signal rateSignal
	cmd, err := pacedTool(ctx, l, &signal, args...)
	if err != nil {
		return nil, err
	}
	b, err := cmd.Output()
	if signal.limited {
		l.response(429, "")
		if err != nil {
			return nil, cooling
		}
	}
	return b, err
}

func youtubeMetadata(ctx context.Context, args ...string) ([]byte, error) {
	policy := currentPolicy()
	ttl := policy.search
	if slices.Contains(args, "--dump-single-json") {
		ttl = policy.preview
	}
	return discoveryCache.load(ctx, strings.Join(args, "\x00"), ttl, func() ([]byte, error) {
		return toolOutput(ctx, limits["YouTube"], args...)
	})
}
