package main

import "testing"

func TestTransferSizes(t *testing.T) {
	for raw, want := range map[string]TransferSize{
		"512|1024|2048": {512, 1024, 0, 0, false, true},
		"512|NA|1024.5": {512, 1024, 0, 0, true, true},
		"512|NA|NA":     {512, 0, 0, 0, false, true},
		"512|NA|100":    {512, 0, 0, 0, false, true},
	} {
		if got := streamSize(raw); got == nil || *got != want {
			t.Errorf("%s: %+v", raw, got)
		}
	}
	if streamSize("NA|NA|NA") != nil {
		t.Fatal("unknown size")
	}
}
