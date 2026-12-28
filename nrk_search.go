package main

import (
	"context"
	"errors"
	"html"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var nrkAnchor = regexp.MustCompile(`<a\b[^>]*\bhref="(/serie/[a-zA-Z0-9_-]+)"[^>]*>([^<]+)</a>`)
var nrkGate = make(chan struct{}, 1)

func nrkWords(title string) []string {
	return strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}
func nrkIndex(raw []byte) []Hit {
	var hits []Hit
	seen := map[string]bool{}
	for _, m := range nrkAnchor.FindAllSubmatch(raw, -1) {
		path := string(m[1])
		if !seen[path] {
			hits = append(hits, Hit{html.UnescapeString(string(m[2])), "https://tv.nrk.no" + path})
			seen[path] = true
		}
	}
	return hits
}
func nrkMatches(hits []Hit, q []string) []Hit {
	var exact, partial []Hit
	for _, h := range hits {
		title := nrkWords(h.Title)
		if len(title) < len(q) {
			continue
		}
		match := true
		for i, w := range q {
			// Match plural variations across languages, e.g. Vikings and Vikinger.
			stem := strings.TrimSuffix(w, "s")
			if w == title[i] || len(stem) >= 4 && len(stem) < len(w) && title[i] == stem+"er" {
				continue
			}
			if i == len(q)-1 && strings.HasPrefix(title[i], w) {
				continue
			}
			match = false
			break
		}
		if match {
			if len(q) == len(title) && q[len(q)-1] == title[len(q)-1] {
				exact = append(exact, h)
			} else {
				partial = append(partial, h)
			}
		}
	}
	result := append(exact, partial...)
	return result[:min(20, len(result))]
}
func searchNRK(ctx context.Context, query string) ([]Hit, error) {
	q := nrkWords(query)
	if len(q) == 0 {
		return nil, nil
	}
	letter := strings.ToUpper(string([]rune(q[0])[0]))
	switch letter {
	case "Æ":
		letter = "AE"
	case "Ø":
		letter = "OE"
	case "Å":
		letter = "AA"
	default:
		if letter >= "0" && letter <= "9" {
			letter = "0-9"
		} else if letter < "A" || letter > "Z" {
			return nil, nil
		}
	}
	k := "NRK TV/" + letter
	select {
	case nrkGate <- struct{}{}:
		defer func() { <-nrkGate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	value, _ := catalogue.Load(k)
	snap, _ := value.(snapshot)
	if time.Since(snap.at) > time.Hour {
		b, err := request(ctx, "https://tv.nrk.no/alle-programmer/"+letter, nil, "")
		if err != nil {
			return nil, err
		}
		hits := nrkIndex(b)
		if len(hits) == 0 && !strings.Contains(string(b), "programs-and-series-list") {
			return nil, errors.New("NRK programme index unavailable")
		}
		snap = snapshot{at: time.Now(), items: hits}
		catalogue.Store(k, snap)
	}
	return nrkMatches(snap.items, q), nil
}
