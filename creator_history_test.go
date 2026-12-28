package main

import "testing"

func TestCreatorHistoryFuture(t *testing.T) {
	a := open(t.TempDir(), t.TempDir())
	defer a.root.Close()
	defer a.db.Close()
	if err := a.configure(a.storage); err != nil {
		t.Fatal(err)
	}
	c := Channel{ID: "UC0fDG3byEcMtbOqPMymDNbw", Title: "Test", Folder: "Test", Videos: []Video{{ID: "abcdefghijk", Status: "Available"}}}
	if err := a.change("add", c, "", true); err != nil {
		t.Fatal(err)
	}
	a.channels[0].Mode = "Future"
	c.Videos = []Video{{ID: "12345678901", Status: "Available"}, c.Videos[0], {ID: "Ev7FqNa5rD0", Status: "Available"}}
	for range 2 {
		if err := a.change("refresh", c, "", false); err != nil {
			t.Fatal(err)
		}
		v := a.channels[0].Videos
		if len(v) != 3 || v[0].Status != "Queued" || v[1].Status != "Available" || v[2].ID != "Ev7FqNa5rD0" || v[2].Status != "Available" {
			t.Fatalf("unexpected uploads %+v", v)
		}
	}
}
