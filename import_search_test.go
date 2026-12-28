package main

import (
	"context"
	"testing"
	"time"
)

func TestImportExactAfterResultLimit(t *testing.T) {
	const service = "TV4 Play"
	snap := snapshot{at: time.Now()}
	for i := 0; i < 40; i++ {
		snap.items = append(snap.items, Hit{Title: "Solsidan extra"})
		snap.titles = append(snap.titles, "solsidan extra")
	}
	snap.items = append(snap.items, Hit{Title: "Solsidan"})
	snap.titles = append(snap.titles, "solsidan")
	old, ok := catalogue.Load(service)
	defer func() {
		if ok {
			catalogue.Store(service, old)
		} else {
			catalogue.Delete(service)
		}
	}()
	catalogue.Store(service, snap)
	hits, err := search(context.Background(), service, "SOLSIDAN")
	if err != nil || len(hits) != 40 || hits[0].Title != "Solsidan" {
		t.Fatalf("expected exact result first, got %v, %v", hits, err)
	}
}
