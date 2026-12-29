package main

import (
	"testing"
	"time"
)

func TestAddMonitoring(t *testing.T) {
	for mode, want := range map[string]string{"": "", "Future": "", "Off": "", "All": "ab", "Missing": "ab", "Recent": "b", "Pilot": "a", "First season": "a", "Latest season": "b"} {
		c := Channel{Mode: mode, Kind: "TV Shows", Videos: []Video{{ID: "a", Season: 1, Episode: 1, Status: "Available"}, {ID: "b", Season: 2, Episode: 1, AirDate: time.Now().UTC().Format(time.DateOnly), Status: "Available"}}}
		if err := c.setAddMode(true); err != nil {
			t.Fatal(err)
		}
		c.queueMissing(nil, Preferences{})
		got := ""
		for _, v := range c.Videos {
			if v.Status == "Queued" {
				got += v.ID
			}
		}
		if got != want || c.Monitor != (mode != "Off") || mode == "" && c.Mode != "Future" {
			t.Errorf("%s queued %q, wanted %q", mode, got, want)
		}
	}
	c := Channel{Mode: "Pilot", Kind: "Movies"}
	if c.setAddMode(true) == nil {
		t.Fatal("accepted Pilot for a movie")
	}
	c = Channel{}
	if c.setAddMode(false) != nil || c.Monitor {
		t.Fatal("ignored explicit off")
	}
}

func TestWantedSnapshot(t *testing.T) {
	c := Channel{Monitor: true, Mode: "Future", Videos: []Video{{ID: "archive", Status: "Available"}, {ID: "skip", Status: "Available", Skipped: true}, {ID: "new", Status: "Available"}}}
	for mode, want := range map[string]int{"Future": 0, "": 0, "Off": 0, "All": 2, "Missing": 2} {
		c.Mode = mode
		count := 0
		c.eachWanted(nil, func(v *Video) {
			count++
			if v.Skipped {
				t.Fatal("skipped video")
			}
		}, Preferences{})
		if count != want {
			t.Fatalf("%q got %d wanted, expected %d", mode, count, want)
		}
	}
	c.Mode = "Future"
	c.queueMissing(map[string]bool{"new": true}, Preferences{})
	if c.Videos[0].Status != "Available" || c.Videos[2].Status != "Queued" {
		t.Fatal(c.Videos)
	}
}
