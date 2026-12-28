package main

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestNoEmbeddedWordMatch(t *testing.T) {
	const name = "SVT Play"
	prior, ok := catalogue.Load(name)
	defer func() {
		if ok {
			catalogue.Store(name, prior)
		} else {
			catalogue.Delete(name)
		}
	}()
	catalogue.Store(name, snapshot{at: time.Now(), items: []Hit{{Title: "trollslandornas varld"}}, titles: []string{"trollslandornas varld"}})
	h, e := search(context.Background(), name, "Andor")
	if e != nil || len(h) != 0 {
		t.Fatal(h, e)
	}
}
func TestUnavailableSVTCover(t *testing.T) {
	page := []byte(`<title>Berättelsen om Killinggänget | SVT Play</title><meta name="description" content="Tre små filmer om Killinggänget"><meta property="og:image" content="https://www.svtstatic.se/image/custom/1144/50904672/1702463177?format=auto&amp;quality=85"><p>Inga avsnitt finns tillgängliga just nu.</p>`)
	if f := os.Getenv("PLAYARR_SVT_FIXTURE"); f != "" {
		var e error
		page, e = os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
	}
	c := Channel{Source: svt + "/berattelsen-om-killingganget", Art: artwork(page)}
	if e := svtProgramme(page, &c); e != nil || c.Art == "" || c.Title != "Berättelsen om Killinggänget" || len(c.Videos) != 0 || c.Overview == "" {
		t.Fatal(c, e)
	}
}
