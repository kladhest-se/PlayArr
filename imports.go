package main

import (
	"errors"

	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type importRoot struct {
	Kind, Path, Problem string
	Folders             []string
}

func (s Storage) importRoots() []importRoot {
	var roots []importRoot
	for _, r := range []importRoot{{Kind: "TV Shows", Path: s.TV}, {Kind: "Movies", Path: s.SVTMovies}, {Kind: "Content Creators", Path: s.YouTube}} {
		if r.Path == "" {
			r.Path = s.Media
		}
		r.Path = filepath.Clean(r.Path)
		roots = append(roots, r)
	}
	if s.Extra != nil {
		for _, kind := range []string{"TV Shows", "Movies", "Content Creators"} {
			for _, dir := range (*s.Extra)[kind] {
				roots = append(roots, importRoot{Kind: kind, Path: dir})
			}
		}
	}
	return roots
}
func importName(name string) bool {
	return allowedName(name) && filepath.IsLocal(name) && filepath.Base(name) == name
}
func (s Storage) candidate(base, name string, channels []Channel) bool {
	if !importName(name) {
		return false
	}
	path := filepath.Join(base, name)
	reserved := []string{s.Temp, s.Media, s.TV, s.SVTMovies, s.TV4Shows, s.TV4Movies, s.YouTube}
	for _, r := range s.importRoots() {
		reserved = append(reserved, r.Path)
	}
	for _, c := range channels {
		reserved = append(reserved, filepath.Join(c.Base, c.Folder))
	}
	for _, p := range reserved {
		if p != "" && (strings.EqualFold(filepath.Clean(p), path) || strings.HasPrefix(filepath.Clean(p), path+"/")) {
			return false
		}
	}
	return true
}
func (a *App) availableRoots() []importRoot {
	return a.scanRoots("", "")
}
func (a *App) scanRoots(kind, path string) []importRoot {
	a.Lock()
	s := a.storage
	channels := append([]Channel(nil), a.channels...)
	a.Unlock()
	roots := []importRoot{}
	for _, r := range s.importRoots() {
		if (kind == "" || r.Kind == kind) && (path == "" || r.Path == path) {
			roots = append(roots, r)
			if kind != "" {
				break
			}
		}
	}
	for i := range roots {
		r := &roots[i]
		entries, err := os.ReadDir(r.Path)
		if err != nil {
			r.Problem = err.Error()
			continue
		}
		for _, d := range entries {
			if d.IsDir() && s.candidate(r.Path, d.Name(), channels) {
				r.Folders = append(r.Folders, d.Name())
			}
		}
	}
	return roots
}
func (a *App) validateImport(c Channel) error {
	kind := c.Kind
	if c.Source == "" || c.Kind == "Creators" {
		kind = "Content Creators"
	}
	for _, r := range a.storage.importRoots() {
		if r.Kind == kind && r.Path == c.Base && a.storage.candidate(c.Base, c.Folder, a.channels) {
			return nil
		}
	}
	return errors.New("Check the selected media type and reload the root folder. This folder may already be assigned")
}

var episodeFile = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])s([0-9]{1,4})e([0-9]{1,4})(?:$|[^a-z0-9])`)

func localVideos(root *os.Root, c *Channel) ([]localFile, error) {
	dir, err := root.OpenRoot(c.Folder)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	var files []localFile
	locked := map[string]Video{}
	ids := map[string]bool{}
	episodes := map[[2]int]string{}
	for _, v := range c.Videos {
		ids[v.ID] = true
		if v.LocalPath != "" && v.Locked {
			locked[v.LocalPath] = v
		}
		if v.Season > 0 && v.Episode > 0 {
			k := [2]int{v.Season, v.Episode}
			if _, exists := episodes[k]; exists {
				episodes[k] = ""
			} else {
				episodes[k] = v.ID
			}
		}
	}

	err = fs.WalkDir(dir.FS(), ".", func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if path == "." {
			return nil
		}
		if d.IsDir() {
			if (!c.Imported && !strings.HasPrefix(d.Name(), "Season ")) || strings.Contains(path, "/") || !allowedName(d.Name()) || strings.EqualFold(d.Name(), "sample") {
				return fs.SkipDir
			}
			return nil
		}
		if !allowedName(d.Name()) || !d.Type().IsRegular() {
			return nil
		}
		ext := filepath.Ext(d.Name())
		switch strings.ToLower(ext) {
		case ".mp4", ".mkv", ".webm", ".mov", ".m4a", ".mp3", ".opus":
		default:
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil
		}
		name := strings.TrimSuffix(d.Name(), ext)
		if strings.EqualFold(name, "sample") {
			return nil
		}
		files = append(files, localFile{Current: path, Revision: revision(info), Location: key(c.Base + "/" + c.Folder)})
		file := &files[len(files)-1]
		if v, ok := locked[path]; ok && v.LocalRevision == file.Revision {
			file.id = v.ID
			return nil
		}
		if n := strings.LastIndex(name, "["); n >= 0 && strings.HasSuffix(name, "]") {
			id := name[n+1 : len(name)-1]
			if ids[id] {
				file.id = id
				return nil
			}
		}
		if m := episodeFile.FindStringSubmatch(name); m != nil {
			s, _ := strconv.Atoi(m[1])
			ep, _ := strconv.Atoi(m[2])
			if s == 1 && isKurtCalendar(*c) && episodes[[2]int{1990, ep}] != "" {
				s = 1990
			}
			if id := episodes[[2]int{s, ep}]; id != "" {
				file.id = id
			}
		}
		return nil
	})
	if len(files) == 1 && c.Kind == "Movies" && len(c.Videos) == 1 {
		files[0].id = c.Videos[0].ID
	}
	return files, err
}

type localFile struct {
	Height                                      int
	Codec                                       string
	Current, Proposed, Note, Revision, Location string
	id                                          string
}

var badFilename = regexp.MustCompile(`[[:cntrl:]<>:"/\\|?*]`)

func (a *App) renamePreview(id string) ([]localFile, error) {
	a.Lock()
	var c Channel
	for _, item := range a.channels {
		if item.ID == id {
			c = item
			c.Videos = append([]Video(nil), item.Videos...)
			break
		}
	}
	a.Unlock()
	if !importName(c.Folder) {
		return nil, errors.New("Unknown library folder")
	}
	root, e := os.OpenRoot(c.Base)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	if d, err := root.Lstat(c.Folder); err != nil || !d.IsDir() {
		return nil, errors.New("Library folder unavailable")
	}
	files, e := localVideos(root, &c)
	if e != nil {
		return nil, e
	}
	lookup := map[string]Video{}
	for _, v := range c.Videos {
		lookup[v.ID] = v
	}
	prefs := a.prefs()
	targets := map[string]int{}
	for i := range files {
		f := &files[i]
		v, ok := lookup[f.id]
		if !ok {
			f.Note = "No match · skipped"
			continue
		}
		f.Proposed = filepath.Join(filepath.Dir(f.Current), prefs.filename(c, v, filepath.Ext(f.Current)))
		targets[strings.ToLower(f.Proposed)]++
	}
	// Match a sidecar to the longest exact media stem in its directory.
	stems := map[string]localFile{}
	for _, f := range files {
		key := strings.TrimSuffix(f.Current, filepath.Ext(f.Current))
		if _, exists := stems[key]; exists {
			stems[key] = localFile{}
		} else {
			stems[key] = f
		}
	}
	sidecar := regexp.MustCompile("(?i)^([.][a-z0-9_-]+)*[.](srt|vtt|ass|ttml|sub|sup|nfo)$")
	scanned := map[string]bool{}
	for stem := range stems {
		parent := filepath.Dir(stem)
		if scanned[parent] {
			continue
		}
		scanned[parent] = true
		entries, err := fs.ReadDir(root.FS(), filepath.Join(c.Folder, parent))
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				continue
			}
			path := filepath.Join(parent, entry.Name())
			for base := strings.TrimSuffix(path, filepath.Ext(path)); base != path; {
				if f, ok := stems[base]; ok {
					tail := strings.TrimPrefix(path, base)
					if f.Proposed != "" && sidecar.MatchString(tail) {
						info, e := entry.Info()
						if e != nil {
							return nil, e
						}
						proposed := strings.TrimSuffix(f.Proposed, filepath.Ext(f.Proposed)) + tail
						files = append(files, localFile{Current: path, Proposed: proposed, Revision: revision(info), Location: f.Location})
						targets[strings.ToLower(proposed)]++
					}
					break
				}
				ext := filepath.Ext(base)
				if ext == "" {
					break
				}
				base = strings.TrimSuffix(base, ext)
			}
		}
	}
	for i := range files {
		f := &files[i]
		if f.Proposed == "" {
			continue
		}
		if f.Current == f.Proposed {
			f.Note = "Unchanged"
			continue
		}
		if _, err := root.Lstat(filepath.Join(c.Folder, f.Proposed)); !errors.Is(err, os.ErrNotExist) || targets[strings.ToLower(f.Proposed)] > 1 {
			f.Note = "Conflict · skipped"
		}
	}
	return files, nil
}

// Recompute all proposed paths. Never accept a destination supplied only by the browser.
func (a *App) applyNames(id string, selected []localFile, folder ...string) (result error) {
	move := len(folder) == 3 && folder[0] != ""
	if len(selected) == 0 && !move {
		return errors.New("Select a file first")
	}
	current, err := a.renamePreview(id)
	if err != nil {
		return err
	}
	a.Lock()
	defer a.Unlock()
	for _, c := range a.channels {
		if c.ID != id {
			continue
		}
		for _, v := range c.Videos {
			if v.Status == "Downloading" || v.Status == "Queued" {
				return errors.New("Wait for active jobs")
			}
		}
		if move && (folder[0] != a.sys.Pref.folderProposal(c) || folder[1] != c.Folder || folder[2] != c.Base) {
			return errors.New("Folder preview changed. Review again")
		}
		base, e := os.OpenRoot(c.Base)
		if e != nil {
			return e
		}
		defer base.Close()
		if d, e := base.Lstat(c.Folder); e != nil || !d.IsDir() {
			return errors.New("Library folder changed")
		}
		dir, e := base.OpenRoot(c.Folder)
		if e != nil {
			return e
		}
		defer dir.Close()
		if move {
			if _, e := base.Lstat(folder[0]); !os.IsNotExist(e) {
				return errors.New("Destination folder already exists or is inaccessible")
			}
		}
		valid := map[string]localFile{}
		for _, f := range current {
			if f.Note == "" && f.Proposed != "" {
				valid[f.Current] = f
			}
		}
		for _, f := range selected {
			x, ok := valid[f.Current]
			if !ok || x.Proposed != f.Proposed || x.Revision != f.Revision || x.Location != key(c.Base+"/"+c.Folder) {
				return errors.New("Preview changed. Review again")
			}
			delete(valid, f.Current)
		}
		renamed := false
		defer func() {
			if renamed {
				for i := range a.channels {
					if a.channels[i].ID == c.ID {
						err := a.scan(&a.channels[i], false)
						if err == nil {
							err = a.save()
						}
						result = errors.Join(result, err)
						break
					}
				}
				a.syncWorker.dirty.Store(true)
				a.plexChanged(c, "Rename")
			}
		}()
		for _, f := range selected {
			parent := filepath.Dir(f.Current)
			if d, e := dir.Lstat(parent); e != nil || !d.IsDir() {
				return errors.New("Directory changed")
			}
			old, e := dir.Lstat(f.Current)
			if e != nil || !old.Mode().IsRegular() || revision(old) != f.Revision {
				return errors.New("Source changed")
			}
			if e = dir.Link(f.Current, f.Proposed); e != nil {
				return e
			}
			target, e := dir.Lstat(f.Proposed)
			if e != nil || !os.SameFile(old, target) {
				return errors.New("Target changed. Check both names")
			}
			source, e := dir.Lstat(f.Current)
			if e != nil || !os.SameFile(old, source) {
				return errors.New("Source changed. Check both names")
			}
			if e = dir.Remove(f.Current); e != nil {
				return e
			}
			a.applyMediaMode(a.sys.Pref, dir, f.Proposed)
			renamed = true
			a.event("Rename", "Info", f.Current+" → "+f.Proposed)
		}
		if move {
			for i := range a.channels {
				if a.channels[i].ID == id {
					if err := a.moveItem(&a.channels[i], c, c.Base, folder[0]); err != nil {
						if renamed {
							return errors.Join(errors.New("Files renamed, folder unchanged"), err)
						}
						return err
					}
					break
				}
			}
		}
		return nil
	}
	return errors.New("Unknown library item")
}
func revision(info os.FileInfo) string {
	return strconv.FormatInt(info.ModTime().UnixNano(), 10) + "-" + strconv.FormatInt(info.Size(), 10)
}

func (p Preferences) folderProposal(c Channel) string {
	if c.Single {
		return ""
	}
	folder := strings.Trim(regexp.MustCompile("[^[:alnum:]_() .\\-\\p{L}]").ReplaceAllString(c.Title, "-"), " .")
	if c.Kind == "Movies" {
		folder = movieName(c, nil)
	} else if c.Kind == "TV Shows" && c.Details != nil {
		folder = seriesFolder(folder, c.Details)
	}
	pattern := p.CreatorDirectory
	switch c.Kind {
	case "TV Shows":
		pattern = p.SeriesDirectory
	case "Movies":
		pattern = p.MovieDirectory
	}
	if pattern != "" {
		year, tvdb, imdb, tmdb := "", "", "", ""
		if d := c.Details; d != nil {
			if len(d.Premiered) >= 4 && movieYear.MatchString(d.Premiered[:4]) {
				year = d.Premiered[:4]
			}
			if d.Externals.TheTVDB > 0 {
				tvdb = strconv.Itoa(d.Externals.TheTVDB)
			}
			if d.Externals.TMDB > 0 {
				tmdb = strconv.Itoa(d.Externals.TMDB)
			}
			imdb = d.Externals.IMDB
		}
		for token, value := range map[string]string{"{year}": year, "{tvdb}": tvdb, "{imdb}": imdb, "{tmdb}": tmdb} {
			if value == "" {
				pattern = strings.ReplaceAll(pattern, "("+token+")", "")
			}
			pattern = strings.ReplaceAll(pattern, token, value)
		}
		folder = strings.Trim(regexp.MustCompile("[^[:alnum:]_() .\\-\\p{L}]").ReplaceAllString(strings.ReplaceAll(pattern, "{title}", c.Title), "-"), " .")
		folder = strings.Join(strings.Fields(folder), " ")
	}
	if !validFolder(folder) || folder == c.Folder {
		return ""
	}
	return folder
}
