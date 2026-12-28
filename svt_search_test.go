package main

import (
	"context"
	"testing"
	"time"
)

func TestSVTMovieEditionsInAddNew(t *testing.T) {
	series := snapshot{at: time.Now()}
	movies := snapshot{at: time.Now()}
	for _, slug := range []string{"bamse", "bamse-och-vulkanon", "bamse-och-tjuvstaden", "bamse-och-havets-hemlighet-1", "bamse-4"} {
		series.items = append(series.items, Hit{slug, svt + "/" + slug})
		series.titles = append(series.titles, words(slug))
	}
	for _, slug := range []string{"bamse-och-vulkanon-langfilmen", "bamse-och-tjuvstaden-1", "bamse-och-havets-hemlighet", "bamse-3"} {
		movies.items = append(movies.items, Hit{slug, svt + "/video/id/" + slug})
		movies.titles = append(movies.titles, words(slug))
	}
	series.items = append(series.items, movies.items...)
	series.titles = append(series.titles, movies.titles...)
	for key, s := range map[string]snapshot{"SVT Play": series, "SVT Movies": movies} {
		old, ok := catalogue.Swap(key, s)
		defer func(k string) {
			if ok {
				catalogue.Store(k, old)
			} else {
				catalogue.Delete(k)
			}
		}(key)
	}
	tv, err := searchCatalogue(context.Background(), "SVT Play", "bamse", "TV Shows")
	if err != nil || len(tv) != 2 || tv[0].Title != "bamse" || tv[1].Title != "bamse-4" {
		t.Fatalf("TV %v %v", tv, err)
	}
	films, err := searchCatalogue(context.Background(), "SVT Movies", "bamse", "Movies")
	if err != nil || len(films) != 4 {
		t.Fatalf("movies %v %v", films, err)
	}
	all, err := search(context.Background(), "SVT Play", "bamse")
	if err != nil || len(all) != 9 {
		t.Fatalf("combined %v %v", all, err)
	}
}
