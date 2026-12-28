package main

import (
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestOptionalDSMLogin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SYNOPKG_PKG_STATUS", "INSTALL")
	t.Setenv("wizard_user", "admin")
	t.Setenv("wizard_pass", "")
	t.Setenv("wizard_confirm", "oops")
	pre := func() error { return exec.Command("sh", "synology/scripts/preinst").Run() }
	if pre() == nil || install(dir) == nil {
		t.Fatal("accepted mismatched passwords")
	}
	t.Setenv("wizard_confirm", "")
	if err := pre(); err != nil {
		t.Fatal(err)
	}
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	check := func(disabled bool) {
		t.Helper()
		a := open(dir, t.TempDir())
		defer a.db.Close()
		defer a.root.Close()
		a.initDSM()
		a.storage.Ready = true
		if err := a.loadConnections(); err != nil {
			t.Fatal(err)
		}
		if a.loginDisabled != disabled {
			t.Fatal("unexpected login mode")
		}
		for _, path := range []string{"/", "/api/connect", "/api/roots", "/api/v1/system/status"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest("GET", path, nil)
			if path == "/api/roots" {
				req = httptest.NewRequest("POST", path, strings.NewReader("{}"))
				req.Header.Set("X-PlayArr", "1")
			}
			a.ServeHTTP(w, req)
			want := 401
			if disabled && path != "/api/v1/system/status" {
				want = 200
			}
			if w.Code != want {
				t.Fatalf("%s returned %d", path, w.Code)
			}
		}
		if !disabled && !a.authenticate("admin", "test123") {
			t.Fatal("login failed")
		}
	}
	check(true)
	t.Setenv("SYNOPKG_PKG_STATUS", "UPGRADE")
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	check(true)
	t.Setenv("wizard_pass", "test123")
	t.Setenv("wizard_confirm", "test123")
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	check(true)
	t.Setenv("SYNOPKG_PKG_STATUS", "INSTALL")
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	check(false)
	t.Setenv("wizard_pass", "")
	t.Setenv("wizard_confirm", "")
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func TestDSMAccessModes(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"SYNOPKG_PKG_STATUS", "SYNOPKG_PKGDEST", "wizard_pass", "wizard_confirm"} {
		t.Setenv(key, "")
	}
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	a := open(dir, t.TempDir())
	defer a.db.Close()
	defer a.root.Close()
	a.initDSM()
	if !a.loginDisabled {
		t.Fatal("missing DSM status prompted for a password")
	}
	if err := a.loadConnections(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("wizard_user", "test")
	t.Setenv("wizard_pass", "temporary")
	t.Setenv("wizard_confirm", "temporary")
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	b := &App{config: dir}
	b.initDSM()
	a.loginDisabled = false
	a.account = b.account
	call := func(path, body string, auth bool, want int) string {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("X-PlayArr", "1")
		if path == "/" {
			r.Header.Set("Accept", "text/html")
		}
		if auth {
			r.SetBasicAuth("test", "temporary")
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("WWW-Authenticate") != "" {
			t.Fatalf("%s status %d headers %v", path, w.Code, w.Header())
		}
		return w.Body.String()
	}
	if !strings.Contains(call("/", "", false, 200), "Sign in") {
		t.Fatal("missing native login")
	}
	call("/api/connect", "", false, 401)
	call("/api/connect", `{"Action":"access","Open":true,"FullAccess":true}`, true, 200)
	if err := b.loadConnections(); err != nil || !b.links.FullAccess {
		t.Fatal("open mode not persisted", err)
	}
	call("/api/connect", "", false, 200)
	call("/api/system", `{"Action":"get"}`, false, 200)
	call("/api/v1/queue", "", false, 401)
	if err := install(dir); err != nil {
		t.Fatal(err)
	}
	if err := b.loadConnections(); err != nil || b.links.Open || b.links.FullAccess {
		t.Fatal("wizard password must restore protection", err)
	}
	call("/api/connect", `{"Action":"access","Open":false}`, false, 200)
	call("/api/connect", "", false, 401)
}
