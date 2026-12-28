package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type Storage struct {
	Extra                                       *map[string][]string
	YouTube, TV, SVTMovies, TV4Shows, TV4Movies string
	Media, Temp                                 string
	Ready                                       bool
}

func suggestions(legacy string, existing bool) Storage {
	media, _ := filepath.Abs(legacy)
	if !existing && os.Getenv("PLAYARR_DSM") == "1" {
		return dsmDefaults(dsmShare())
	}
	return Storage{Media: media, Temp: filepath.Join(media, ".incomplete")}
}

func dsmShare() string {
	const name = "download-playarr"
	if p, err := filepath.EvalSymlinks("/var/packages/" + packageName + "/shares/" + name); err == nil && filepath.Base(p) == name {
		return p
	}
	paths, _ := filepath.Glob("/volume[0-9]*/" + name)
	if len(paths) == 1 {
		return paths[0]
	}
	return "/volume1/" + name
}

func dsmDefaults(root string) Storage {
	tv := filepath.Join(root, "tv-shows")
	movies := filepath.Join(root, "movies")
	return Storage{Media: root, Temp: filepath.Join(root, "incomplete"), TV: tv, TV4Shows: tv, SVTMovies: movies, TV4Movies: movies, YouTube: filepath.Join(root, "content creators")}
}

func (a *App) provisionShare(s Storage) error {
	// Only DSM creates the shared folder. Never follow pre-existing child links.
	for _, p := range []string{s.Media, s.Temp, s.TV, s.SVTMovies, s.YouTube} {
		fi, err := os.Lstat(p)
		if p != s.Media && os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !fi.IsDir() {
			return fmt.Errorf("expected a directory at %s", p)
		}
	}
	return a.configure(s)
}
func (a *App) loadStorage() {
	if _, e := a.db.Exec("CREATE TABLE IF NOT EXISTS storage (id INTEGER PRIMARY KEY, media TEXT, temp TEXT)"); e != nil {
		log.Fatal(e)
	}
	if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS extra_roots(id INTEGER PRIMARY KEY,data TEXT)"); err != nil {
		log.Fatal(err)
	}
	existing := len(a.channels) > 0 || os.Getenv("PLAYARR_CUSTOM_MEDIA") == "1"
	a.storage = suggestions(a.root.Name(), true)
	e := a.db.QueryRow("SELECT media,temp FROM storage WHERE id=1").Scan(&a.storage.Media, &a.storage.Temp)
	if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS destinations(id INTEGER PRIMARY KEY,youtube TEXT,tv TEXT)"); err != nil {
		log.Fatal(err)
	}
	if _, err := a.db.Exec("CREATE TABLE IF NOT EXISTS providers(id INTEGER PRIMARY KEY,svtmovies TEXT,tv4shows TEXT,tv4movies TEXT)"); err != nil {
		log.Fatal(err)
	}
	if e == nil {
		if err := a.db.QueryRow("SELECT svtmovies,tv4shows,tv4movies FROM providers WHERE id=1").Scan(&a.storage.SVTMovies, &a.storage.TV4Shows, &a.storage.TV4Movies); err != nil && err != sql.ErrNoRows {
			log.Fatal(err)
		}
		if err := a.db.QueryRow("SELECT youtube,tv FROM destinations WHERE id=1").Scan(&a.storage.YouTube, &a.storage.TV); err != nil && err != sql.ErrNoRows {
			log.Fatal(err)
		}
		var raw string
		if a.db.QueryRow("SELECT data FROM extra_roots WHERE id=1").Scan(&raw) == nil {
			if err := json.Unmarshal([]byte(raw), &a.storage.Extra); err != nil {
				log.Fatal(err)
			}
		}
		a.storage.Ready = true
		if os.Getenv("PLAYARR_DSM") == "1" {
			if err := a.upgradeTemp(dsmShare()); err != nil {
				log.Printf("Keeping saved temporary path: %v", err)
			}
		}
	} else if e != sql.ErrNoRows {
		log.Fatal(e)
	} else if !existing && os.Getenv("PLAYARR_DSM") == "1" {
		a.storage = suggestions(a.root.Name(), false)
		if err := a.provisionShare(a.storage); err != nil {
			log.Printf("Choose root folders during setup: %v", err)
		}
	}
	for i := range a.channels {
		if a.channels[i].Base == "" {
			a.channels[i].Base, _ = filepath.Abs(a.root.Name())
		}
	}
}
func (a *App) upgradeTemp(root string) error {
	s := a.storage
	if s.Temp != root && s.Temp != filepath.Join(root, ".incomplete") && s.Temp != "/volume1/downloads/PlayArr/.incomplete" {
		return nil
	}
	next := filepath.Join(root, "incomplete")
	for _, dir := range []string{s.Media, s.TV, s.YouTube, s.SVTMovies, s.TV4Movies} {
		if dir != "" && inside(next, dir) {
			return fmt.Errorf("temporary path overlaps library %s", dir)
		}
	}
	for _, c := range a.channels {
		if inside(next, filepath.Join(c.Base, c.Folder)) {
			return errors.New("temporary path overlaps a library item")
		}
	}
	fi, err := os.Lstat(root)
	if err != nil || !fi.IsDir() {
		return errors.New("DSM share unavailable")
	}
	if fi, err = os.Lstat(next); err == nil && !fi.IsDir() {
		return errors.New("incomplete must be a directory")
	}
	if err = checkPath(next, false); err != nil {
		return err
	}
	if _, err = a.db.Exec("UPDATE storage SET temp=? WHERE id=1", next); err != nil {
		return err
	}
	a.storage.Temp = next
	return nil
}

func inside(parent, path string) bool {
	rel, e := filepath.Rel(parent, path)
	return e == nil && (rel == "." || filepath.IsLocal(rel))
}
func checkPath(path string, media bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || path == "/" || strings.ContainsAny(path, "\r\n\x00") {
		return errors.New("Enter an absolute folder path without .. or trailing slashes")
	}
	if os.Getenv("PLAYARR_DSM") == "1" && strings.HasPrefix(path, "/volume") {
		parts := strings.Split(path, "/")
		if len(parts) < 3 {
			return errors.New("Choose a shared folder on the volume")
		}
		if fi, e := os.Stat(filepath.Join("/", parts[1], parts[2])); e != nil || !fi.IsDir() {
			return errors.New("Share unavailable. Check the path and grant PlayArr read/write permission in DSM.")
		}
	}
	if e := os.MkdirAll(path, 0750); e != nil {
		return e
	}
	// Shared folders can permit files but deny creation of show or job directories.
	probe, e := os.MkdirTemp(path, ".playarr-folder-")
	if e != nil {
		return fmt.Errorf("cannot create a subfolder in %s. Check the PlayArr account's create-folder permission: %w", path, e)
	}
	if e = os.Remove(probe); e != nil {
		return fmt.Errorf("cannot remove folder probe: %w", e)
	}
	f, e := os.CreateTemp(path, ".playarr-write-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if e = f.Close(); e != nil {
		return e
	}
	if media {
		if e = os.Link(name, name+".link"); e != nil {
			return fmt.Errorf("folder must support hard links: %w", e)
		}
		return os.Remove(name + ".link")
	}
	return nil
}
func (a *App) configure(s Storage) error {
	a.Lock()
	defer a.Unlock()
	s.Media = strings.TrimSpace(s.Media)
	s.Temp = strings.TrimSpace(s.Temp)
	if os.Getenv("PLAYARR_DSM") == "1" && s.Temp == dsmShare() {
		s.Temp = filepath.Join(s.Temp, "incomplete")
		if fi, err := os.Lstat(s.Temp); err == nil && !fi.IsDir() {
			return errors.New("incomplete must be a directory")
		}
	}
	if inside(s.Temp, s.Media) {
		return errors.New("Choose separate folders. Temporary files can go in a subfolder of Downloads.")
	}
	if e := checkPath(s.Media, true); e != nil {
		return fmt.Errorf("Downloads — %w", e)
	}
	if e := checkPath(s.Temp, false); e != nil {
		return fmt.Errorf("Temporary files — %w", e)
	}
	m, e := filepath.EvalSymlinks(s.Media)
	if e != nil {
		return e
	}
	t, e := filepath.EvalSymlinks(s.Temp)
	if e != nil {
		return e
	}
	if inside(t, m) {
		return errors.New("Temporary files must be separate from the library")
	}
	s.YouTube = strings.TrimSpace(s.YouTube)
	s.TV = strings.TrimSpace(s.TV)
	for _, folder := range []string{s.YouTube, s.TV, s.SVTMovies, s.TV4Shows, s.TV4Movies} {
		if folder == "" {
			continue
		}
		if err := checkPath(folder, true); err != nil {
			return fmt.Errorf("Library folder %s — %w", folder, err)
		}
		dest, err := filepath.EvalSymlinks(folder)
		if err != nil {
			return err
		}
		if inside(t, dest) {
			return errors.New("Choose a library outside the temporary directory")
		}
	}
	if s.Extra != nil {
		for kind, paths := range *s.Extra {
			if kind != "Movies" && kind != "TV Shows" && kind != "Content Creators" {
				return errors.New("Invalid library type")
			}
			seen := map[string]bool{}
			for _, dir := range paths {
				if seen[dir] || inside(t, dir) {
					return errors.New("Duplicate or temporary root")
				}
				seen[dir] = true
				if err := checkPath(dir, true); err != nil {
					return err
				}
				real, err := filepath.EvalSymlinks(dir)
				if err != nil || inside(t, real) {
					return errors.New("Invalid library root")
				}
				for _, c := range a.channels {
					if inside(filepath.Join(c.Base, c.Folder), dir) {
						return errors.New("Root inside a library item")
					}
				}
			}
		}
	}
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if _, e = tx.Exec("INSERT OR REPLACE INTO storage VALUES(1,?,?)", s.Media, s.Temp); e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT OR REPLACE INTO destinations VALUES(1,?,?)", s.YouTube, s.TV); e != nil {
		return e
	}
	if _, e = tx.Exec("INSERT OR REPLACE INTO providers VALUES(1,?,?,?)", s.SVTMovies, s.TV4Shows, s.TV4Movies); e != nil {
		return e
	}
	raw, _ := json.Marshal(s.Extra)
	if _, e = tx.Exec("INSERT OR REPLACE INTO extra_roots VALUES(1,?)", raw); e != nil {
		return e
	}
	e = a.commitRoots(tx, func(c Channel) (string, string) {
		return a.storage.destination(c), s.destination(c)
	})
	if e == nil {
		s.Ready = true
		a.storage = s
	}
	return e
}
func (a *App) storageAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "POST" && r.Header.Get("X-PlayArr") == "1" {
		var s Storage
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&s) != nil {
			http.Error(w, "Invalid input", 400)
			return
		}
		s.TV, s.SVTMovies, s.YouTube = strings.TrimSpace(s.TV), strings.TrimSpace(s.SVTMovies), strings.TrimSpace(s.YouTube)
		if s.TV == "" || s.SVTMovies == "" || s.YouTube == "" {
			http.Error(w, "Choose a root folder for each media type", 400)
			return
		}
		// Keep the legacy storage columns compatible with older builds.
		s.Media, s.TV4Shows, s.TV4Movies, s.Extra = s.TV, s.TV, s.SVTMovies, nil
		if e := a.configure(s); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
	} else if r.Method != "GET" {
		http.Error(w, "Invalid request", 400)
		return
	}
	a.Lock()
	defer a.Unlock()
	json.NewEncoder(w).Encode(struct {
		Storage
		Disabled map[string]bool
		Sources  map[string]SourceRule
	}{a.storage, a.sys.Pref.Disabled, a.sys.Pref.Sources})
}
