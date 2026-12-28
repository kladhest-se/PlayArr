package main

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Probe outside the library lock. A scan can run while the UI or queue is active.
func (a *App) inspectFiles() {
	type work struct {
		id, base, folder string
		f                localFile
	}
	var jobs []work
	a.Lock()
	for _, c := range a.channels {
		for _, f := range c.Files {
			if f.Height == 0 && f.Codec == "" {
				jobs = append(jobs, work{c.ID, c.Base, c.Folder, f})
			}
		}
	}
	a.Unlock()
	for _, j := range jobs {
		root, err := os.OpenRoot(j.base)
		if err != nil {
			continue
		}
		path := filepath.Join(j.folder, j.f.Current)
		file, err := root.Open(path)
		root.Close()
		if err != nil {
			continue
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || revision(info) != j.f.Revision {
			file.Close()
			continue
		}
		h, code := probeFile("/dev/fd/3", file)
		file.Close()
		if code == "" {
			continue
		}
		a.Lock()
		for ci := range a.channels {
			c := &a.channels[ci]
			if c.ID != j.id || c.Base != j.base || c.Folder != j.folder {
				continue
			}
			for i := range c.Files {
				f := &c.Files[i]
				if f.Current == j.f.Current && f.Revision == j.f.Revision {
					f.Height = h
					f.Codec = code
				}
			}
			for i := range c.Videos {
				v := &c.Videos[i]
				if v.LocalPath == j.f.Current && v.LocalRevision == j.f.Revision && v.Status == "Downloaded" {
					v.Height = h
					v.Technical = code
					v.Bytes = info.Size()
				}
			}
		}
		a.Unlock()
	}
}
func replaceUpgrade(root *os.Root, folder, partial, ext string, v Video, oldHeight int, p Profile) error {
	if !p.AutoUpgrade || oldHeight < 1 || v.Height-oldHeight < max(1, p.Improvement) || !filepath.IsLocal(v.LocalPath) || !strings.EqualFold(filepath.Ext(v.LocalPath), ext) {
		return errors.New("Upgrade needs a higher resolution and the original container")
	}
	path := filepath.Join(folder, v.LocalPath)
	fi, e := root.Lstat(path)
	if e != nil || !fi.Mode().IsRegular() || revision(fi) != v.LocalRevision {
		return errors.New("Original changed since scan")
	}
	backup := filepath.Join(filepath.Dir(path), ".playarr-backup-"+rand.Text()+"-"+filepath.Base(path))
	if e = root.Link(path, backup); e != nil {
		return e
	}
	check, e := root.Lstat(path)
	if e != nil || !os.SameFile(check, fi) || revision(check) != v.LocalRevision {
		return errors.New("Original changed during upgrade")
	}
	return root.Rename(partial, path)
}
