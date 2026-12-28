package main

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"time"
)

type RemovedFile struct {
	ID, File, Revision, Token string
	Until                     int64
}

// Link before unlinking, so neither removal nor recovery can overwrite another file.
func relocate(dir *os.Root, from, to string) error {
	if err := dir.Link(from, to); err != nil {
		return err
	}
	if err := dir.Remove(from); err != nil {
		dir.Remove(to)
		return err
	}
	return nil
}
func (a *App) discard(dir *os.Root, c *Channel, v *Video) error {
	days := a.sys.Pref.RecycleDays
	name := filepath.Base(v.LocalPath)
	if days == 0 {
		return dir.Remove(name)
	}
	entry := RemovedFile{v.ID, v.LocalPath, v.LocalRevision, ".playarr-" + rand.Text() + ".trash", time.Now().AddDate(0, 0, days).Unix()}
	if err := relocate(dir, name, entry.Token); err != nil {
		return err
	}
	c.Bin = append(c.Bin, entry)
	return nil
}
func recoverFile(c *Channel, r RemovedFile, restore bool) error {
	root, err := os.OpenRoot(c.Base)
	if err != nil {
		return err
	}
	defer root.Close()
	dir, err := root.OpenRoot(filepath.Join(c.Folder, filepath.Dir(r.File)))
	if err != nil {
		return err
	}
	defer dir.Close()
	st, err := dir.Lstat(r.Token)
	if errors.Is(err, os.ErrNotExist) {
		return errTrashMissing
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || revision(st) != r.Revision {
		return errors.New("Recycled file changed")
	}
	if !restore {
		return dir.Remove(r.Token)
	}
	for i := range c.Videos {
		v := &c.Videos[i]
		if v.ID != r.ID {
			continue
		}
		if v.Status != "Available" && v.Status != "Failed" && v.Status != "Streaming only" {
			return errors.New("Video is already present or active")
		}
		if err := relocate(dir, r.Token, filepath.Base(r.File)); err != nil {
			return err
		}
		v.LocalPath = r.File
		v.LocalRevision = r.Revision
		v.Bytes = st.Size()
		v.Status = "Downloaded"
		v.Progress = 100
		v.Error = ""
		v.Skipped = false
		v.Missing = false
		c.recordLocal(*v)
		return nil
	}
	return errors.New("Unknown video")
}
func (a *App) recycle(id, token string, now int64) (result error) {
	a.Lock()
	defer a.Unlock()
	restore := token != ""
	dirty := false
	defer func() {
		if dirty {
			result = errors.Join(result, a.save())
		}
	}()
	for i := range a.channels {
		c := &a.channels[i]
		for j := len(c.Bin) - 1; j >= 0; j-- {
			r := c.Bin[j]
			if restore && (c.ID != id || r.Token != token) || !restore && now < r.Until {
				continue
			}
			if err := recoverFile(c, r, restore); err != nil {
				if restore {
					return err
				}
				if !errors.Is(err, errTrashMissing) {
					continue
				}
			}
			c.Bin = append(c.Bin[:j], c.Bin[j+1:]...)
			dirty = true
			if restore {
				a.plexChanged(*c, "Import")
				return nil
			}
		}
	}
	if restore {
		return errors.New("File no longer in recycle bin")
	}
	return nil
}

// A missing token is conclusive only after opening its containing directory.
var errTrashMissing = errors.New("Recycled file is missing")

func (a *App) forgetMissing(id, token string) error {
	a.Lock()
	defer a.Unlock()
	for i := range a.channels {
		c := &a.channels[i]
		if c.ID != id {
			continue
		}
		for j, r := range c.Bin {
			if r.Token != token || token == "" {
				continue
			}
			root, e := os.OpenRoot(c.Base)
			if e != nil {
				return e
			}
			defer root.Close()
			_, e = root.Lstat(filepath.Join(c.Folder, filepath.Dir(r.File), r.Token))
			if e == nil {
				return errors.New("File still exists. Restore it or wait for retention to expire")
			}
			if !errors.Is(e, os.ErrNotExist) {
				return e
			}
			c.Bin = append(c.Bin[:j], c.Bin[j+1:]...)
			return a.save()
		}
	}
	return errors.New("File no longer in recycle bin")
}

func (c *Channel) recordLocal(v Video) {
	if v.LocalPath == "" {
		return
	}
	f := localFile{Current: v.LocalPath, Revision: v.LocalRevision, id: v.ID, Height: v.Height, Codec: v.Technical}
	for i, old := range c.Files {
		if old.Current == f.Current {
			c.Files[i] = f
			return
		}
	}
	c.Files = append(c.Files, f)
}
