package main

import (
	"crypto/rand"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"errors"
)

type activityPoint struct{ At, Bytes int64 }
type taskEntry struct {
	At, Elapsed   int64
	Name, Outcome string
}
type snapshotEntry struct {
	Kind      string
	Name      string
	Bytes, At int64
}

func (a *App) reportTables() error {
	_, err := a.db.Exec(`CREATE TABLE IF NOT EXISTS storage_samples(at INTEGER PRIMARY KEY,bytes INTEGER);
 CREATE TABLE IF NOT EXISTS activity_log(id INTEGER PRIMARY KEY,at INTEGER,elapsed INTEGER,name TEXT,outcome TEXT);
 CREATE TABLE IF NOT EXISTS build_log(id INTEGER PRIMARY KEY,at INTEGER,version TEXT,channel TEXT)`)
	return err
}
func (a *App) recordTask(name string, started time.Time, failed bool) {
	if a.db == nil {
		return
	}
	outcome := "Completed"
	if failed {
		outcome = "Failed"
	}
	if _, e := a.db.Exec("INSERT INTO activity_log(at,elapsed,name,outcome) VALUES(?,?,?,?)", time.Now().Unix(), time.Since(started).Milliseconds(), name, outcome); e == nil {
		a.db.Exec("DELETE FROM activity_log WHERE id <= (SELECT max(id) FROM activity_log)-200")
	}
}
func (a *App) recordStorage() {
	var total int64
	a.Lock()
	for _, c := range a.channels {
		for _, v := range c.Videos {
			if v.Status == "Downloaded" {
				total += v.Bytes
			}
		}
	}
	a.Unlock()
	day := time.Now().UTC().Truncate(24 * time.Hour).Unix()
	a.db.Exec("INSERT OR REPLACE INTO storage_samples VALUES(?,?)", day, total)
	a.db.Exec("DELETE FROM storage_samples WHERE at<?", day-365*86400)
}
func (a *App) reporting() {
	if a.reportTables() != nil {
		return
	}
	v := buildRef
	channel := "Package"
	if v == "" {
		v = "0.1-0052"
	} else {
		channel = "stable"
		a.db.QueryRow("SELECT target FROM update_source WHERE id=1").Scan(&channel)
	}
	a.db.Exec("INSERT INTO build_log(at,version,channel) SELECT ?,?,? WHERE NOT EXISTS (SELECT 1 FROM build_log WHERE id=(SELECT MAX(id) FROM build_log) AND version=?)", time.Now().Unix(), v, channel, v)
	a.recordStorage()
	go func() {
		for range time.NewTicker(time.Hour).C {
			a.recordStorage()
		}
	}()
}
func (a *App) reports(q syncRequest) (hubResult, error) {
	var h hubResult
	if q.Op == "folders" {
		a.Lock()
		paths := []string{a.storage.Media, a.storage.TV, a.storage.SVTMovies, a.storage.YouTube, a.storage.Temp}
		a.Unlock()
		seen := map[string]bool{}
		for _, dir := range paths {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			f, e := os.CreateTemp(dir, ".arr-check-")
			if e != nil {
				h.Findings = append(h.Findings, "Check write access · "+dir)
				continue
			}
			f.Close()
			if os.Remove(f.Name()) != nil {
				h.Findings = append(h.Findings, "Check delete access · "+dir)
			}
		}
		if len(seen) == 0 {
			return h, errors.New("Set up your library folders first")
		}
		return h, nil
	}
	if q.Op == "restoreSnapshot" {
		return h, stageRestore(a.config, q.Key)
	}
	if e := a.reportTables(); e != nil {
		return h, e
	}
	a.recordStorage()
	rows, e := a.db.Query("SELECT at,bytes FROM storage_samples ORDER BY at DESC LIMIT 90")
	if e != nil {
		return h, e
	}
	for rows.Next() {
		var p activityPoint
		if rows.Scan(&p.At, &p.Bytes) == nil {
			h.Samples = append(h.Samples, p)
		}
	}
	rows.Close()
	for i, query := range []string{"SELECT at,elapsed,name,outcome FROM activity_log ORDER BY id DESC LIMIT 40", "SELECT at,0,version,channel FROM build_log ORDER BY id DESC LIMIT 30"} {
		rows, e = a.db.Query(query)
		if e != nil {
			return h, e
		}
		for rows.Next() {
			var t taskEntry
			if rows.Scan(&t.At, &t.Elapsed, &t.Name, &t.Outcome) == nil {
				if i == 0 {
					h.Tasks = append(h.Tasks, t)
				} else {
					h.Builds = append(h.Builds, t)
				}
			}
		}
		rows.Close()
	}
	files, _ := os.ReadDir(filepath.Join(a.config, "backups"))
	for i := len(files) - 1; i >= 0; i-- {
		f := files[i]
		if !f.Type().IsRegular() || !backupName.MatchString(f.Name()) {
			continue
		}
		if info, e := f.Info(); e == nil {
			kind := "Backup"
			for _, marker := range []struct{ suffix, label string }{{".daily", "Automatic"}, {".manual", "Manual"}, {".update", "Pre-update"}, {".restore", "Pre-restore"}} {
				if _, err := os.Lstat(filepath.Join(filepath.Join(a.config, "backups"), f.Name()+marker.suffix)); err == nil {
					kind = marker.label
					break
				}
			}
			h.Snapshots = append(h.Snapshots, snapshotEntry{kind, f.Name(), info.Size(), info.ModTime().Unix()})
		}
	}
	return h, nil
}

var backupName = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}\.sqlite$`)

func stageRestore(dir, name string) error {
	if !backupName.MatchString(name) {
		return errors.New("Select a local backup")
	}
	src := filepath.Join(dir, "backups", name)
	f, e := os.Lstat(src)
	if e != nil || !f.Mode().IsRegular() {
		return errors.New("Missing backup")
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	db, e := sql.Open("sqlite", u.String())
	if e != nil {
		return e
	}
	defer db.Close()
	if err := validateSnapshot(db); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "restore-"+rand.Text()+".tmp")
	defer os.Remove(tmp)
	if _, e = db.Exec("VACUUM INTO ?", tmp); e != nil {
		return e
	}
	return os.Link(tmp, filepath.Join(dir, "restore.pending"))
}
func restore(dir string) error {
	src := filepath.Join(dir, "restore.pending")
	if _, e := os.Stat(src); os.IsNotExist(e) {
		return nil
	} else if e != nil {
		return e
	}
	if info, err := os.Lstat(src); err != nil || !info.Mode().IsRegular() {
		return errors.New("Invalid restore file")
	}
	u := url.URL{Scheme: "file", Path: src, RawQuery: "mode=ro"}
	pending, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	err = validateSnapshot(pending)
	pending.Close()
	if err != nil {
		return err
	}
	target := filepath.Join(dir, "library.db")
	if e := os.MkdirAll(filepath.Join(dir, "backups"), 0700); e != nil {
		return e
	}
	db, e := sql.Open("sqlite", target)
	if e != nil {
		return e
	}
	at := time.Now()
	for {
		name := filepath.Join(dir, "backups", at.UTC().Format("20060102-150405")+".sqlite")
		if _, err := os.Lstat(name); os.IsNotExist(err) {
			_, e = db.Exec("VACUUM INTO ?", name)
			if e == nil {
				_ = os.WriteFile(name+".restore", nil, 0600)
			}
			break
		} else if err != nil {
			e = err
			break
		}
		at = at.Add(time.Second)
	}
	db.Close()
	if e != nil {
		return e
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, e = os.Stat(target + suffix); !os.IsNotExist(e) {
			return errors.New("database still busy")
		}
	}
	return os.Rename(src, target)
}

func validateSnapshot(db *sql.DB) error {
	var check string
	var n int
	if db.QueryRow("PRAGMA integrity_check").Scan(&check) != nil || check != "ok" || db.QueryRow("SELECT count(*) FROM migrations WHERE name='episodes-v1'").Scan(&n) != nil || n != 1 || db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('episodes','shows')").Scan(&n) != nil || n != 2 {
		return errors.New("Invalid library backup")
	}
	return nil
}
