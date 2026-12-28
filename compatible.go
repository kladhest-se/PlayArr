package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// Keep one seekable copy. Each open range request retains its own descriptor.
type videoCache struct {
	sync.Mutex
	id, path    string
	busy        bool
	failedUntil time.Time
	timer       *time.Timer
}

func (cache *videoCache) open(id string, input *os.File, dir string, prepare bool) (*os.File, int) {
	cache.Lock()
	defer cache.Unlock()
	if cache.id == id && cache.path != "" {
		if f, err := os.Open(cache.path); err == nil {
			cache.timer.Reset(time.Hour)
			return f, 200
		}
	}
	if !prepare {
		return nil, 404
	}
	if cache.busy {
		if cache.id == id {
			return nil, 202
		}
		return nil, 409
	}
	if cache.id == id && time.Now().Before(cache.failedUntil) {
		return nil, 422
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, 503
	}
	if cache.timer != nil {
		cache.timer.Stop()
	}
	if cache.path != "" {
		os.Remove(cache.path)
	}
	cache.id, cache.path, cache.busy = id, "", true
	cache.failedUntil = time.Time{}
	go func() {
		defer input.Close()
		path := browserCopy(input, dir)
		cache.Lock()
		defer cache.Unlock()
		cache.busy = false
		if path == "" {
			cache.failedUntil = time.Now().Add(time.Minute)
			return
		}
		cache.path = path
		cache.timer = time.AfterFunc(time.Hour, func() {
			cache.Lock()
			defer cache.Unlock()
			if cache.path == path {
				os.Remove(path)
				cache.path = ""
			}
		})
	}()
	return nil, 201
}

func browserCopy(input *os.File, dir string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	tmp, err := os.CreateTemp(dir, ".browser-*.mp4")
	if err != nil {
		return ""
	}
	path := tmp.Name()
	tmp.Close()
	// Use the verified descriptor and restrict input to local media containers.
	args := []string{"-v", "error", "-protocol_whitelist", "fd", "-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,mpegts", "-i", "fd:"}
	probe := exec.CommandContext(ctx, "ffprobe", append([]string{"-show_entries", "stream=codec_name,codec_type,channels", "-of", "json"}, args...)...)
	probe.Stdin = input
	data, _ := probe.Output()
	var metadata struct {
		Streams []struct {
			Codec    string `json:"codec_name"`
			Type     string `json:"codec_type"`
			Channels int
		}
	}
	var video, audio string
	if json.Unmarshal(data, &metadata) == nil {
		for _, stream := range metadata.Streams {
			if stream.Type == "video" && video == "" {
				video = stream.Codec
			}
			if stream.Type == "audio" && audio == "" {
				audio = "aac"
				if stream.Codec == "aac" && stream.Channels > 0 && stream.Channels <= 2 {
					audio = "copy"
				}
			}
		}
	}
	if _, err = input.Seek(0, io.SeekStart); err != nil {
		os.Remove(path)
		return ""
	}
	args = append(args, "-map", "0:v:0", "-map", "0:a:0?")
	if audio == "copy" {
		args = append(args, "-c:a", "copy")
	} else {
		args = append(args, "-c:a", "aac", "-ac", "2")
	}
	if video == "h264" {
		args = append(args, "-c:v", "copy")
	} else {
		args = append(args, "-c:v", "libx264", "-preset", "veryfast", "-threads", "2", "-pix_fmt", "yuv420p")
	}
	cmd := exec.CommandContext(ctx, "ffmpeg", append(args, "-movflags", "+faststart", "-y", path)...)
	cmd.Stdin = input
	if cmd.Run() != nil {
		os.Remove(path)
		return ""
	}
	return filepath.Clean(path)
}

func (a *App) compatibleVideo(w http.ResponseWriter, r *http.Request, f *os.File, id string) {
	prepare := r.Method == "HEAD" && r.Header.Get("X-PlayArr") == "1"
	copyFile, status := a.playbackCache.open(id, f, a.config, prepare)
	if status == 201 {
		w.WriteHeader(202)
		return
	}
	f.Close()
	if copyFile == nil {
		w.WriteHeader(status)
		return
	}
	defer copyFile.Close()
	info, err := copyFile.Stat()
	if err != nil {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	http.ServeContent(w, r, "video.mp4", info.ModTime(), copyFile)
}
