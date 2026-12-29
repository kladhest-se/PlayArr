package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func videoSource(c Channel, v Video) string {
	if v.URL != "" {
		return serviceName(Channel{Source: v.URL})
	}
	return serviceName(c)
}
func (s Storage) acceptRoot(c Channel, base string) bool {
	kind := c.Kind
	if kind == "" || kind == "Creators" {
		kind = "Content Creators"
	}
	for _, r := range s.importRoots() {
		if r.Kind == kind && r.Path == base {
			return true
		}
	}
	return base != "" && base == s.destination(c)
}

// Caller holds the library lock through the filesystem and database updates.
func (a *App) moveItem(c *Channel, next Channel, base, folder string) error {
	if (base != c.Base && !a.storage.acceptRoot(*c, base)) || !importName(c.Folder) || !importName(folder) || (!c.Imported && !validFolder(folder)) {
		return errors.New("Choose a configured root and a valid folder name")
	}
	for _, v := range c.Videos {
		if v.Status == "Downloading" || v.Status == "Queued" || v.Replacing {
			return errors.New("Wait for queued and active downloads before moving")
		}
	}
	old := *c
	src := filepath.Join(c.Base, c.Folder)
	dst := filepath.Join(base, folder)
	if fi, e := os.Lstat(src); e != nil || !fi.IsDir() {
		return errors.New("Source folder missing or linked")
	}
	if _, e := os.Lstat(dst); !os.IsNotExist(e) {
		return errors.New("Destination already exists or is inaccessible")
	}
	for _, r := range a.storage.importRoots() {
		if inside(src, r.Path) || inside(dst, r.Path) {
			return errors.New("Cannot move a library root")
		}
	}
	for _, other := range a.channels {
		if other.ID != c.ID {
			path := filepath.Join(other.Base, other.Folder)
			if inside(src, path) || inside(dst, path) || inside(path, dst) || inside(path, src) {
				return errors.New("Overlapping library folders")
			}
		}
	}
	if inside(src, dst) || inside(dst, src) || inside(src, a.storage.Temp) || inside(dst, a.storage.Temp) {
		return errors.New("Overlapping directories")
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("Move requires writable folders on the same filesystem: %w", err)
	}
	next.Base, next.Folder = base, folder
	*c = next
	if err := a.writeLibrary(); err != nil {
		*c = old
		return errors.Join(err, os.Rename(dst, src))
	}
	a.syncWorker.dirty.Store(true)
	a.plexChanged(old, "Rename")
	a.plexChanged(next, "Rename")
	return nil
}

// On startup repair only generated placeholders. Never merge folders or move media.
func (a *App) repairPendingShows() {
	a.Lock()
	defer a.Unlock()
	for i := range a.channels {
		c := &a.channels[i]
		if c.Kind != "TV Shows" || c.Single || c.Imported || c.Folder != "Pending "+key(c.ID) || len(c.Bin) > 0 || !a.storage.acceptRoot(*c, c.Base) {
			continue
		}
		folder := a.sys.Pref.folderProposal(*c)
		if folder == "" || folder == c.ID {
			continue
		}
		busy := false
		for _, v := range c.Videos {
			if v.LocalPath != "" || v.Status == "Downloaded" || v.Status == "Queued" || v.Status == "Downloading" || v.Replacing {
				busy = true
				break
			}
		}
		for _, other := range a.channels {
			if other.Base == c.Base && strings.EqualFold(other.Folder, folder) {
				busy = true
				break
			}
		}
		if busy {
			continue
		}
		root, err := os.OpenRoot(c.Base)
		if err != nil {
			continue
		}
		_, dstErr := root.Lstat(folder)
		info, srcErr := root.Lstat(c.Folder)
		root.Close()
		if !os.IsNotExist(dstErr) {
			continue
		}
		if os.IsNotExist(srcErr) {
			old := c.Folder
			c.Folder = folder
			if err := a.writeLibrary(); err != nil {
				c.Folder = old
			}
		} else if srcErr == nil && info.IsDir() {
			if entries, err := os.ReadDir(filepath.Join(c.Base, c.Folder)); err == nil && len(entries) == 0 {
				if err := a.moveItem(c, *c, c.Base, folder); err != nil {
					a.event("Library", "Warning", "Could not correct pending folder for "+c.Title)
				}
			}
		}
	}
}
