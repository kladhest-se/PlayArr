package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"
)

func (a *App) removeVideo(id, video, file, rev string) error {
	a.Lock()
	defer a.Unlock()
	return a.removeVideoLocked(id, video, file, rev)
}
func (a *App) removeVideoLocked(id, video, file, rev string) error {
	changed := errors.New("File or video changed. Refresh and scan before removing it.")
	if !filepath.IsLocal(file) || filepath.Clean(file) != file || rev == "" {
		return changed
	}
	for i := range a.channels {
		c := &a.channels[i]
		if c.ID != id || !importName(c.Folder) {
			continue
		}
		for j := range c.Videos {
			v := &c.Videos[j]
			if v.ID != video || v.Status != "Downloaded" || v.Replacing || v.LocalPath != file || v.LocalRevision != rev {
				continue
			}
			root, e := os.OpenRoot(c.Base)
			if e != nil {
				return e
			}
			defer root.Close()
			if fi, e := root.Lstat(c.Folder); e != nil || !fi.IsDir() {
				return changed
			}
			files, e := localVideos(root, c)
			if e != nil {
				return e
			}
			count := 0
			for _, f := range files {
				if f.id == video {
					count++
					if f.Current != file || f.Revision != rev {
						return changed
					}
				}
			}
			if count != 1 {
				return changed
			}
			dir, e := root.OpenRoot(filepath.Join(c.Folder, filepath.Dir(file)))
			if e != nil {
				return e
			}
			defer dir.Close()
			name := filepath.Base(file)
			if fi, e := dir.Lstat(name); e != nil || !fi.Mode().IsRegular() || revision(fi) != rev {
				return changed
			}
			if e := a.discard(dir, c, v); e != nil {
				return e
			}
			c.Files = slices.DeleteFunc(files, func(f localFile) bool { return f.Current == file })
			v.LocalPath, v.LocalRevision, v.Technical, v.Error = "", "", "", ""
			v.Height, v.Bytes, v.Upgrade, v.Finished, v.Progress = 0, 0, 0, 0, 0
			v.RecycleAfter, v.ScheduledRevision = 0, ""
			v.Status, v.Skipped = "Available", true
			if v.StreamOnly {
				v.Status = "Streaming only"
			}
			if err := a.save(); err != nil {
				return err
			}
			a.plexChanged(*c, "FileDelete")
			return nil
		}
	}
	return changed
}

// A schedule belongs to one specific downloaded revision, never a replacement.
func (a *App) scheduleRecycle(id, video, rev string, days int) error {
	a.Lock()
	defer a.Unlock()
	for _, c := range a.channels {
		if c.ID != id {
			continue
		}
		for j := range c.Videos {
			v := &c.Videos[j]
			if v.ID != video {
				continue
			}
			old, oldRev := v.RecycleAfter, v.ScheduledRevision
			if days == 0 {
				v.RecycleAfter, v.ScheduledRevision = 0, ""
			} else {
				if days < 1 || days > 365 || a.sys.Pref.RecycleDays <= 0 || c.Imported || v.Finished <= 0 || v.Status != "Downloaded" || rev == "" || rev != v.LocalRevision || v.Replacing {
					return errors.New("check recycle bin settings and refresh this download")
				}
				v.RecycleAfter, v.ScheduledRevision = time.Now().AddDate(0, 0, days).Unix(), rev
			}
			if e := a.save(); e != nil {
				v.RecycleAfter, v.ScheduledRevision = old, oldRev
				return e
			}
			return nil
		}
	}
	return errors.New("video not found")
}

func (a *App) recycleDue(now int64) {
	a.Lock()
	defer a.Unlock()
	if a.sys.Pref.RecycleDays <= 0 {
		return
	}
	for _, c := range a.channels {
		if c.Imported {
			continue
		}
		for _, v := range c.Videos {
			if v.RecycleAfter <= 0 || v.RecycleAfter > now || v.Finished <= 0 || v.ScheduledRevision == "" || v.ScheduledRevision != v.LocalRevision {
				continue
			}
			if err := a.removeVideoLocked(c.ID, v.ID, v.LocalPath, v.ScheduledRevision); err != nil {
				a.event("Recycle", "Warning", err.Error())
				return
			}
		}
	}
}
