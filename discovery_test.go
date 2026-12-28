package main

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func TestDiscoverySelection(t *testing.T) {
	s := snapshot{items: []Hit{{"Film", svt + "/video/id/film"}, {"Film", svt + "/film"}, {"Show", svt + "/show"}, {"Show", svt + "/show"}}, titles: []string{"film", "film", "show", "show"}}
	before := append([]Hit{}, s.items...)
	for range 2 {
		if got := dailySelection(s, "SVT Play", 123); !reflect.DeepEqual(got, []Hit{s.items[2]}) {
			t.Fatal(got)
		}
	}
	if !reflect.DeepEqual(before, s.items) {
		t.Fatal("modified shared catalogue")
	}
}

func TestDiscoveryMovies(t *testing.T) {
	const name = "SVT Movies"
	previous, exists := catalogue.Load(name)
	defer func() {
		if exists {
			catalogue.Store(name, previous)
		} else {
			catalogue.Delete(name)
		}
	}()
	catalogue.Store(name, snapshot{at: time.Now(), items: []Hit{{"Film", svt + "/video/id/film"}}, titles: []string{"film"}})
	for _, q := range []string{"", "film"} {
		got, err := discoveryHits(context.Background(), "SVT Play", "Movies", q, time.Now())
		if err != nil || len(got) != 1 || got[0].Title != "Film" {
			t.Fatal(got, err)
		}
	}
}
