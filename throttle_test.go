package main

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestThrottle(t *testing.T) {
	if limits[providerName("www.svtplay.se")] != limits[providerName("api.svt.se")] || providerName("playback2.a2d.tv") != "TV4 Play" || providerName("notyoutube.com") != "" {
		t.Fatal("provider grouping")
	}
	l := newLimiter(20 * time.Millisecond)
	ctx := context.Background()
	if l.start(ctx) != nil {
		t.Fatal("first")
	}
	start := time.Now()
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if l.start(cancelCtx) == nil {
		t.Fatal("concurrent")
	}
	l.finish()
	if l.start(ctx) != nil || time.Since(start) < 18*time.Millisecond {
		t.Fatal("not spaced")
	}
	l.finish()
	l.response(429, "125")
	if time.Until(l.paused()) < 124*time.Second || l.start(ctx) != cooling {
		t.Fatal("seconds")
	}
	date := time.Now().UTC().Add(10 * time.Minute).Truncate(time.Second)
	l.response(503, date.Format(http.TimeFormat))
	if !l.paused().Equal(date) {
		t.Fatal("date")
	}
	var s rateSignal
	s.Write([]byte("HTTP Error "))
	s.Write([]byte("429"))
	if !s.limited {
		t.Fatal("downloader rate limit")
	}
}
