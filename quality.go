package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (p Profile) args() []string {
	var args []string
	if p.Container == "audio" {
		args = []string{"-f", "bestaudio/best", "-x", "--audio-format", "m4a"}
	} else {
		filter := ""
		if p.Min > 0 {
			filter += fmt.Sprintf("[height>=%d]", p.Min)
		}
		if p.FPS > 0 {
			filter += fmt.Sprintf("[fps<=?%d]", p.FPS)
		}
		if p.Max > 0 {
			filter += fmt.Sprintf("[height<=%d]", p.Max)
		}
		selection := "bv*" + filter + "+ba/b" + filter
		if p.Codec == "h264" && p.HDR != "HDR" {
			avc := filter + "[ext=mp4][vcodec^=avc]"
			selection = "bv" + avc + "+ba[ext=m4a][acodec^=mp4a]/b" + avc + "[acodec^=mp4a]/bv" + avc + "+ba/" + selection
		}
		args = []string{"-f", selection, "--merge-output-format", p.Container, "--remux-video", p.Container}
	}
	sort := []string{"res"}
	if p.HDR == "SDR" {
		sort = append(sort, "hdr:sdr")
	} else if p.HDR == "HDR" {
		sort = append(sort, "hdr")
	}
	if p.Codec != "" {
		codec := map[string]string{"h264": "h264", "hevc": "h265", "vp9": "vp9", "av1": "av1"}[p.Codec]
		sort = append(sort, "vcodec:"+codec)
	}
	if p.Audio != "" {
		lang := "lang"
		if p.AudioScore > p.CodecScore {
			sort = append([]string{lang}, sort...)
		} else {
			sort = append(sort, lang)
		}
		for i, x := range args {
			if i > 0 && args[i-1] == "-f" {
				args[i] = strings.ReplaceAll(strings.ReplaceAll(x, "+ba", "+ba[language^="+p.Audio+"]"), "bestaudio", "bestaudio[language^="+p.Audio+"]") + "/" + x
			}
		}
	}
	if p.Size > 0 {
		args = append(args, "--max-filesize", strconv.Itoa(p.Size)+"M")
	}
	if p.Rate > 0 {
		args = append(args, "--limit-rate", strconv.Itoa(p.Rate)+"K")
	}
	if p.Subs != "" && p.Container != "audio" {
		args = append(args, "--write-subs", "--sub-langs", p.Subs)
		if p.External {
			args = append(args, "--convert-subs", "srt")
		} else {
			args = append(args, "--embed-subs")
		}
		if p.AutoSubs {
			args = append(args, "--write-auto-subs")
		}
	}
	// Source resolution takes priority over provider-specific format preferences.
	if p.Container != "audio" && p.Codec == "" {
		args = append(args, "--format-sort-force")
	}
	return append(args, "-S", strings.Join(sort, ","))
}
func seriesFolder(title string, d *ShowDetails) string {
	suffix := ""
	if date, err := time.Parse("2006-01-02", d.Premiered); err == nil && !strings.HasSuffix(title, "("+date.Format("2006")+")") {
		suffix += " (" + date.Format("2006") + ")"
	}
	if d.Externals.TheTVDB > 0 {
		suffix += fmt.Sprintf(" {tvdb-%d}", d.Externals.TheTVDB)
	}
	runes := []rune(title)
	if limit := 100 - len(suffix); len(runes) > limit {
		runes = runes[:limit]
	}
	for len(string(runes))+len(suffix) > 255 {
		runes = runes[:len(runes)-1]
	}
	title = strings.TrimRight(string(runes), " .")
	return title + suffix
}

var dotSeparators = regexp.MustCompile(`[^\p{L}\p{N}-]+`)

func dotted(s string) string {
	s = strings.NewReplacer("å", "a", "ä", "a", "ö", "o", "é", "e", "–", "-", "—", "-").Replace(strings.ToLower(s))
	return strings.Trim(dotSeparators.ReplaceAllString(s, "."), ".-")
}

func (p Preferences) filename(c Channel, v Video, ext string) string {
	if c.Kind == "Movies" && !c.Single || c.Kind == "TV Shows" && v.Season > 0 && v.Episode > 0 || (c.Kind == "Creators" || c.Kind == "") && (v.URL == "" || len(publicArgs(v.URL)) > 0) {
		return p.formatted(c, v, ext)
	}
	suffix := " [" + v.ID + "]" + ext
	title := v.Title
	if v.Season > 0 && v.Episode > 0 {
		title = fmt.Sprintf("%s - S%02dE%02d - %s", c.Title, v.Season, v.Episode, v.Title)
	}
	title = strings.Trim(badFilename.ReplaceAllString(title, "-"), " .")
	if len(title)+len(suffix) > 255 {
		title = strings.ToValidUTF8(title[:255-len(suffix)], "")
	}
	return title + suffix
}
func seasonFolder(folder string, n int) string {
	return filepath.Join(folder, fmt.Sprintf("Season %02d", n))
}

func probe(path string) (int, string) { return probeFile(path, nil) }
func probeFile(path string, file *os.File) (int, string) {
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-protocol_whitelist", "file,pipe", "-show_entries", "stream=codec_type,codec_name,height,channels", "-of", "json", path)
	if file != nil {
		cmd.ExtraFiles = []*os.File{file}
	}
	raw, e := cmd.Output()
	var info struct {
		Streams []struct {
			Type             string `json:"codec_type"`
			Codec            string `json:"codec_name"`
			Height, Channels int
		}
	}
	if e != nil || json.Unmarshal(raw, &info) != nil {
		return 0, ""
	}
	height := 0
	var parts []string
	for _, s := range info.Streams {
		if s.Type == "video" && s.Height > height {
			height = s.Height
			parts = append(parts, s.Codec)
		} else if s.Type == "audio" {
			parts = append(parts, fmt.Sprintf("%s %dch", s.Codec, s.Channels))
		}
	}
	return height, strings.Join(parts, " · ")
}
func (p Preferences) label(h int) string {
	if h <= 0 {
		return ""
	}
	name := strconv.Itoa(h) + "p"
	if s := p.Labels[name]; s != "" {
		return s
	}
	return name
}

func (p Preferences) downloadProfile(name string) Profile {
	x := p.profile(name)
	if p.DownloadSubtitles == nil {
		return x
	}
	if !*p.DownloadSubtitles || x.Container == "audio" {
		x.Subs = ""
		return x
	}
	x.External = true
	if p.SubtitleLanguages != "" {
		x.Subs = p.SubtitleLanguages
	}
	if x.Subs == "" {
		x.Subs = "sv,en"
	}
	return x
}

func (p Profile) svtArgs(id, link string) []string {
	container := p.Container
	if container != "mp4" {
		container = "mkv"
	}
	args := []string{"--output-format", container, "-o", "episode [" + id + "]"}
	if p.Max > 0 {
		args = append(args, "--resolution", "<="+strconv.Itoa(p.Max))
	}
	if p.Subs != "" && p.Container != "audio" {
		if p.External {
			args = append(args, "-S", "--all-subtitles")
		} else {
			args = append(args, "-M")
		}
	}
	return append(args, link)
}

func (p Profile) downloadLabel() string {
	if p.Container == "audio" {
		return p.Name + " · Audio only"
	}
	limit := "No resolution limit"
	if p.Max > 0 {
		limit = fmt.Sprintf("Up to %dp", p.Max)
	}
	codec := "Any codec"
	if p.Codec != "" {
		codec = strings.ToUpper(p.Codec) + " preferred"
	}
	return strings.Join([]string{p.Name, limit, codec}, " · ")
}
