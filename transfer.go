package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type TransferSize struct {
	Received, Total int64
	Speed, ETA      int64
	Estimated       bool
	Stream          bool
}

func streamSize(fields string) *TransferSize {
	parts := strings.Split(fields, "|")
	if len(parts) != 5 && len(parts) != 3 {
		return nil
	}
	number := func(value string) int64 {
		n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || !(n > 0 && n < 1<<63) {
			return 0
		}
		return int64(n)
	}
	s := TransferSize{Received: number(parts[0]), Total: number(parts[1]), Stream: true}
	if len(parts) == 5 {
		s.Speed = number(parts[3])
		s.ETA = number(parts[4])
	}
	if s.Total == 0 {
		s.Total = number(parts[2])
		s.Estimated = s.Total > 0
	}
	if s.Total < s.Received {
		s.Total = 0
		s.Estimated = false
	}
	if s.Total == 0 && s.Received == 0 {
		return nil
	}
	return &s
}

// svtplay-dl reports segment counts. Sample the job directory for bytes written.
func svtSizeProgress(dir string, video *Video, progress func(float64)) func(float64) {
	var next time.Time
	return func(p float64) {
		if now := time.Now(); now.After(next) {
			next = now.Add(time.Second)
			entries, _ := os.ReadDir(dir)
			var largest int64
			for _, entry := range entries {
				if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
					largest = max(largest, info.Size())
				}
			}
			if largest > 0 {
				video.Transfer = &TransferSize{Received: largest}
			}
		}
		progress(p)
	}
}
