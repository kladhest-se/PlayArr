package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var errMalformedPort = errors.New("invalid saved HTTPS port")

func validPort(s string) bool {
	n, e := strconv.Atoi(s)
	return e == nil && n >= 1024 && n <= 65535 && s != loopbackPort && strconv.Itoa(n) == s
}
func savedPort(dir string) (string, error) {
	b, e := os.ReadFile(filepath.Join(dir, "https-port"))
	if os.IsNotExist(e) {
		return defaultHTTPSPort, nil
	}
	if e != nil {
		return "", e
	}
	p := strings.TrimSpace(string(b))
	if !validPort(p) {
		return "", errMalformedPort
	}
	return p, nil
}
func setPort(dir, target, p string) error {
	recoverPort := false
	if p == "" {
		var e error
		p, e = savedPort(dir)
		if errors.Is(e, errMalformedPort) && target != "" {
			recoverPort = true
			p = defaultHTTPSPort
		} else if e != nil {
			return e
		}
	}
	if !validPort(p) {
		return errors.New("choose an HTTPS port from 1024 to 65535 excluding " + loopbackPort)
	}
	ln, e := net.Listen("tcp", ":"+p)
	if e != nil {
		return e
	}
	defer ln.Close()
	if target != "" {
		file := filepath.Join(target, "app", "config")
		b, e := os.ReadFile(file)
		if e != nil {
			return e
		}
		var cfg map[string]map[string]map[string]any
		if e = json.Unmarshal(b, &cfg); e != nil {
			return e
		}
		app := cfg[".url"][launcherID]
		if app == nil {
			return errors.New("missing DSM launcher")
		}
		if app["port"] != p {
			app["port"] = p
			b, e = json.MarshalIndent(cfg, "", "  ")
			if e != nil {
				return e
			}
			if e = os.WriteFile(file, b, 0644); e != nil {
				return e
			}
		}
	}
	path := filepath.Join(dir, "https-port")
	if recoverPort {
		backup := path + ".invalid-" + rand.Text()
		if err := os.Link(path, backup); err != nil {
			return err
		}
		log.Printf("Malformed HTTPS port preserved at %s. Restoring %s", backup, p)
	}
	return writePrivateBytes(path, []byte(p+"\n"))
}
