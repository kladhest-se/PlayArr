package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

const disabledLogin = `{"DisableLogin":true}`

type account struct {
	User       string
	Salt, Hash []byte
	mu         sync.Mutex
	cached     [32]byte
	verified   bool
}

func (a *App) authenticate(user, password string) bool {
	c := a.account
	if c == nil {
		return user == "admin" && a.password != "" && subtle.ConstantTimeCompare([]byte(password), []byte(a.password)) == 1
	}
	if user != c.User || len(password) > 1024 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	digest := sha256.Sum256([]byte(password))
	if c.verified {
		return subtle.ConstantTimeCompare(c.cached[:], digest[:]) == 1
	}
	hash, e := pbkdf2.Key(sha256.New, password, c.Salt, 600000, 32)
	if e != nil || subtle.ConstantTimeCompare(hash, c.Hash) != 1 {
		return false
	}
	c.verified = true
	c.cached = digest
	return true
}

func writePrivate(path string, value any) error {
	data, e := json.Marshal(value)
	if e != nil {
		return e
	}
	return writePrivateBytes(path, data)
}

func writePrivateBytes(path string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".setup-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func install(dir string) error {
	if dir == "" {
		return errors.New("missing package directory")
	}
	if target := os.Getenv("SYNOPKG_PKGDEST"); target != "" {
		if err := setPort(dir, target, ""); err != nil {
			return err
		}
	}
	user, pw := os.Getenv("wizard_user"), os.Getenv("wizard_pass")
	if pw == "" && os.Getenv("wizard_confirm") == "" {
		// Some DSM installs omit the status. Never reset a retained login.
		if strings.EqualFold(os.Getenv("SYNOPKG_PKG_STATUS"), "UPGRADE") {
			return nil
		}
		// Retained package data may contain a current or legacy login.
		for _, name := range []string{"account.json", "password", "library.db", "connections.json"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
				return nil
			} else if !os.IsNotExist(err) {
				return err
			}
		}
		return writePrivateBytes(filepath.Join(dir, "account.json"), []byte(disabledLogin))
	}
	if user == "" {
		user = "admin"
	}

	if !regexp.MustCompile("^[A-Za-z0-9_.-]{1,48}$").MatchString(user) || len(pw) == 0 || utf8.RuneCountInString(pw) > 256 || pw != os.Getenv("wizard_confirm") {
		return errors.New("invalid account settings")
	}
	c := &account{User: user, Salt: []byte(rand.Text())}
	var e error
	c.Hash, e = pbkdf2.Key(sha256.New, pw, c.Salt, 600000, 32)
	if e != nil {
		return e
	}
	// A new DSM credential must take precedence over a prior open web UI.
	path := filepath.Join(dir, "connections.json")
	if b, err := os.ReadFile(path); err == nil {
		var links map[string]json.RawMessage
		if err = json.Unmarshal(b, &links); err != nil {
			return err
		}
		if links != nil {
			links["Open"] = json.RawMessage("false")
			links["FullAccess"] = json.RawMessage("false")
			if err = writePrivate(path, links); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if e = writePrivate(filepath.Join(dir, "account.json"), c); e != nil {
		return e
	}
	return nil
}

func (a *App) initDSM() {
	b, e := os.ReadFile(filepath.Join(a.config, "account.json"))
	if e == nil {
		if string(b) == disabledLogin {
			a.loginDisabled = true
			return
		}
		c := new(account)
		if json.Unmarshal(b, c) != nil || c.User == "" || len(c.Hash) != 32 {
			log.Fatal("invalid PlayArr account")
		}
		a.account = c
	} else if !os.IsNotExist(e) {
		log.Fatal(e)
	}
}
