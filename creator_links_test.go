package main

import (
	"net/url"
	"testing"
)

func TestCreatorLinks(t *testing.T) {
	for link, want := range map[string]string{
		"https://www.youtube.com/watch?v=eH6mUTHZ5C4&list=example": "eH6mUTHZ5C4",
		"https://youtu.be/eH6mUTHZ5C4?si=example":                  "eH6mUTHZ5C4",
		"https://m.youtube.com/shorts/eH6mUTHZ5C4":                 "eH6mUTHZ5C4",
		"https://youtube.com/live/eH6mUTHZ5C4":                     "eH6mUTHZ5C4",
		"https://youtube.com.invalid/watch?v=eH6mUTHZ5C4":          "",
		"https://youtube.com/watch?v=short":                        "",
		"https://youtube.com/playlist?list=x":                      "",
	} {
		u, err := url.Parse(link)
		if err != nil || creatorVideoID(u) != want {
			t.Error(link)
		}
	}
	for _, tab := range []string{"shorts", "streams", "videos", "featured"} {
		got, err := source("https://m.youtube.com/@NASA/" + tab + "?si=share")
		if err != nil || got != "https://www.youtube.com/@NASA/videos" {
			t.Error(got, err)
		}
	}
}

func TestPlaylistIdentityAndEntries(t *testing.T) {
	const id = "PL_PCVNzWaozJPwHqi-_g26mDH_Jwx70Gp"
	if youtubeList("https://youtu.be/eH6mUTHZ5C4?list="+id) != id || youtubeList("https://example.org/?list="+id) != "" {
		t.Fatal("playlist link validation")
	}
	raw := []byte(`{"id":"PL_PCVNzWaozJPwHqi-_g26mDH_Jwx70Gp","channel_id":"UCBHGZpDF2fsqPIPi0pNyuTg","title":"Pivot","entries":[{"id":"eH6mUTHZ5C4"},{"id":"eH6mUTHZ5C4"},{"id":"abcdefghijk","title":"[Private video]"}]}`)
	c, err := decodeUploads(raw, id)
	if err != nil || c.Source != playlistPrefix+id || c.ID != "playlist_"+key(c.Source) || c.Title != "Pivot" || len(c.Videos) != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := decodeUploads(raw, id+"1"); err == nil {
		t.Fatal("accepted different playlist")
	}
}
