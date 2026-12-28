package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"path/filepath"
	"time"
)

// Keep the legacy library row as a pre-migration snapshot. The marker also
// distinguishes an intentionally emptied library from a first launch.
func (a *App) loadLibrary() error {
	_, err := a.db.Exec(`
 CREATE TABLE IF NOT EXISTS migrations(name TEXT PRIMARY KEY);
 CREATE TABLE IF NOT EXISTS shows(id TEXT PRIMARY KEY, title TEXT, position INTEGER, data BLOB);
 CREATE TABLE IF NOT EXISTS seasons(show_id TEXT, number INTEGER, PRIMARY KEY(show_id,number));
 CREATE TABLE IF NOT EXISTS episodes(show_id TEXT,id TEXT,season INTEGER,episode INTEGER,status TEXT,position INTEGER,data BLOB,PRIMARY KEY(show_id,id));
 CREATE INDEX IF NOT EXISTS episode_status ON episodes(status,show_id);
 CREATE TABLE IF NOT EXISTS local_files(show_id TEXT,path TEXT,episode_id TEXT,revision TEXT,height INTEGER,codec TEXT,PRIMARY KEY(show_id,path));
 CREATE TABLE IF NOT EXISTS availability(root TEXT,folder TEXT,service TEXT,url TEXT,checked INTEGER,PRIMARY KEY(root,folder,service));
 CREATE TABLE IF NOT EXISTS alerts(kind TEXT,key TEXT,PRIMARY KEY(kind,key));`)
	if err != nil {
		return err
	}
	a.hashes = map[string][32]byte{}
	var migrated int
	if err = a.db.QueryRow("SELECT count(*) FROM migrations WHERE name='episodes-v1'").Scan(&migrated); err != nil {
		return err
	}
	if migrated == 0 {
		var b []byte
		err = a.db.QueryRow("SELECT data FROM library WHERE id=1").Scan(&b)
		if err == nil {
			if err = json.Unmarshal(b, &a.channels); err != nil {
				return err
			}
		} else if err != sql.ErrNoRows {
			return err
		}
		return a.writeLibrary()
	}
	rows, err := a.db.Query("SELECT data FROM shows ORDER BY position")
	if err != nil {
		return err
	}
	defer rows.Close()
	index := map[string]int{}
	for rows.Next() {
		var c Channel
		var b []byte
		if err = rows.Scan(&b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &c); err != nil {
			return err
		}
		index[c.ID] = len(a.channels)
		a.channels = append(a.channels, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows, err = a.db.Query("SELECT show_id,data FROM episodes ORDER BY show_id,position")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var b []byte
		var v Video
		if err = rows.Scan(&id, &b); err != nil {
			return err
		}
		if err = json.Unmarshal(b, &v); err != nil {
			return err
		}
		i, ok := index[id]
		if !ok {
			return fmt.Errorf("orphaned episode %s", v.ID)
		}
		a.channels[i].Videos = append(a.channels[i].Videos, v)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	rows, err = a.db.Query("SELECT show_id,path,episode_id,revision,height,codec FROM local_files ORDER BY show_id,path")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var f localFile
		if err = rows.Scan(&id, &f.Current, &f.id, &f.Revision, &f.Height, &f.Codec); err != nil {
			return err
		}
		if i, ok := index[id]; ok {
			a.channels[i].Files = append(a.channels[i].Files, f)
		}
	}
	if err = rows.Err(); err != nil {
		return err
	}
	for _, c := range a.channels {
		h, err := fingerprint(c)
		if err != nil {
			return err
		}
		a.hashes[c.ID] = h
	}
	return nil
}
func fingerprint(c Channel) ([32]byte, error) {
	b, e := json.Marshal(c)
	if e != nil {
		return [32]byte{}, e
	}
	for _, f := range c.Files {
		raw, _ := json.Marshal(f)
		b = append(b, raw...)
		b = append(b, f.id...)
	}
	return sha256.Sum256(b), nil
}
func (a *App) save() error {
	if err := a.writeLibrary(); err != nil {
		if a.saveErr == nil {
			log.Printf("Library save failed: %v", err)
		}
		a.saveErr = fmt.Errorf("Library changes are in memory only. Check config storage and permissions. Retrying automatically: %w", err)
		a.retrySave = time.Now().Add(10 * time.Second)
		return a.saveErr
	}
	return nil
}
func (a *App) writeLibrary() error {
	tx, e := a.db.Begin()
	if e != nil {
		return e
	}
	defer tx.Rollback()
	return a.commitLibrary(tx, a.channels)
}

// Caller holds the library lock. Publish the new list only after both
// settings and library rows have committed. No media paths are modified.
func (a *App) commitRoots(tx *sql.Tx, roots func(Channel) (string, string)) error {
	kept := make([]Channel, 0, len(a.channels))
	for _, c := range a.channels {
		old, next := roots(c)
		if filepath.Clean(old) == filepath.Clean(next) {
			kept = append(kept, c)
			continue
		}
		if len(c.Bin) > 0 {
			return fmt.Errorf("Restore recycled files for %s or wait for retention to expire before changing the root folder", c.Title)
		}
		for _, v := range c.Videos {
			if v.Status == "Downloading" {
				return fmt.Errorf("Wait for the download in %s to finish or stop it before changing the root folder", c.Title)
			}
		}
	}
	if len(kept) == len(a.channels) {
		return tx.Commit()
	}
	if err := a.commitLibrary(tx, kept); err != nil {
		return err
	}
	a.channels = kept
	return nil
}

func (a *App) commitLibrary(tx *sql.Tx, channels []Channel) error {
	var e error
	next := map[string][32]byte{}
	for pos, c := range channels {
		h, err := fingerprint(c)
		if err != nil {
			return err
		}
		next[c.ID] = h
		if a.hashes[c.ID] == h {
			if _, e = tx.Exec("UPDATE shows SET position=? WHERE id=? AND position<>?", pos, c.ID, pos); e != nil {
				return e
			}
			continue
		}
		videos := c.Videos
		c.Videos = nil
		files := c.Files
		c.Files = nil
		b, e := json.Marshal(c)
		if e != nil {
			return e
		}
		if _, e = tx.Exec("INSERT OR REPLACE INTO shows VALUES(?,?,?,?)", c.ID, c.Title, pos, b); e != nil {
			return e
		}
		for _, table := range []string{"seasons", "local_files"} {
			if _, e = tx.Exec("DELETE FROM "+table+" WHERE show_id=?", c.ID); e != nil {
				return e
			}
		}
		// Keep unchanged episode rows intact, including during progress and metadata edits.
		ids := make([]string, len(videos))
		seen := make(map[string]bool, len(videos))
		for i, v := range videos {
			if seen[v.ID] {
				return fmt.Errorf("duplicate episode %s", v.ID)
			}
			ids[i] = v.ID
			seen[v.ID] = true
		}
		live, err := json.Marshal(ids)
		if err != nil {
			return err
		}
		if _, e = tx.Exec("DELETE FROM episodes WHERE show_id=? AND id NOT IN (SELECT value FROM json_each(?))", c.ID, string(live)); e != nil {
			return e
		}
		for i, v := range videos {
			b, e = json.Marshal(v)
			if e != nil {
				return e
			}
			if _, e = tx.Exec("INSERT OR IGNORE INTO seasons VALUES(?,?)", c.ID, v.Season); e != nil {
				return e
			}
			if _, e = tx.Exec(`INSERT INTO episodes VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(show_id,id) DO UPDATE SET season=excluded.season,episode=excluded.episode,
 status=excluded.status,position=excluded.position,data=excluded.data
 WHERE episodes.position<>excluded.position OR episodes.data<>excluded.data`, c.ID, v.ID, v.Season, v.Episode, v.Status, i, b); e != nil {
				return e
			}
		}
		for _, f := range files {
			if _, e = tx.Exec("INSERT INTO local_files VALUES(?,?,?,?,?,?)", c.ID, f.Current, f.id, f.Revision, f.Height, f.Codec); e != nil {
				return e
			}
		}
	}
	for id := range a.hashes {
		if _, ok := next[id]; !ok {
			for _, table := range []string{"seasons", "episodes", "local_files"} {
				if _, e = tx.Exec("DELETE FROM "+table+" WHERE show_id=?", id); e != nil {
					return e
				}
			}
			if _, e = tx.Exec("DELETE FROM shows WHERE id=?", id); e != nil {
				return e
			}
		}
	}
	if _, e = tx.Exec("INSERT OR IGNORE INTO migrations VALUES('episodes-v1')"); e != nil {
		return e
	}
	if e = tx.Commit(); e == nil {
		a.hashes = next
		a.saveErr = nil
		a.libraryVersion = rand.Text()
	}
	return e
}
