package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestYoutubeLibrarySearch(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
echo '{"entries":[{"channel_id":"UC1234567890123456789012","channel":"Creator","id":"abcdefghijk","title":"Film"},{"id":"bcdefghijkl","availability":"private"},{"id":"abcdefghijk"}]}'
`
	if err := os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for service, want := range map[string]string{"YouTube": "Creator", "YouTube videos": "Film"} {
		hits, err := search(context.Background(), service, "test")
		if err != nil || len(hits) != 1 || hits[0].Title != want {
			t.Fatal(service, hits, err)
		}
	}
	s := Storage{YouTube: "creators", TV: "tv", SVTMovies: "movies"}
	for kind, want := range map[string]string{"Movies": "movies", "TV Shows": "tv"} {
		if got := s.destination(Channel{Kind: kind, Source: yt + "abcdefghijk"}); got != want {
			t.Fatal(got)
		}
	}
}
