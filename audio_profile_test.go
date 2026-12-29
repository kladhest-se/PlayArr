package main

import "testing"

func TestReadOnlyAudioProfiles(t *testing.T) {
	p := defaults()
	q := p
	q.Profiles = append([]Profile(nil), p.Profiles...)
	q.Profiles[0].Max = 1080
	if !p.sameAudioProfiles(q) {
		t.Fatal("video edit blocked")
	}
	for i, x := range q.Profiles {
		if x.Container == "audio" {
			q.Profiles[i].Name = "Legacy"
		}
	}
	if p.sameAudioProfiles(q) {
		t.Fatal("rename allowed")
	}
	q.ensureAudioProfile()
	if len(q.Profiles) != len(p.Profiles) {
		t.Fatal("duplicated legacy audio")
	}
	q.Profiles = append(q.Profiles, Profile{Name: "Extra", Container: "audio"})
	if p.sameAudioProfiles(q) {
		t.Fatal("extra audio allowed")
	}
}
