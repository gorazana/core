package session_test

import (
	coresession "github.com/gorazana/core/session"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestConfinedFileSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	driver, err := coresession.NewFile(dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("A", 40)
	for _, invalid := range []string{"", "../" + strings.Repeat("a", 37), strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("é", 40)} {
		if err := driver.Write(invalid, "secret"); err == nil {
			t.Errorf("accepted write %q", invalid)
		}
		if _, err := driver.Read(invalid); err == nil {
			t.Errorf("accepted read %q", invalid)
		}
		if err := driver.Destroy(invalid); err == nil {
			t.Errorf("accepted destroy %q", invalid)
		}
	}
	if err := driver.Write(id, "first"); err != nil {
		t.Fatal(err)
	}
	if err := driver.Write(id, "second"); err != nil {
		t.Fatal(err)
	}
	if got, err := driver.Read(id); err != nil || got != "second" {
		t.Fatalf("read %q %v", got, err)
	}
	for path, want := range map[string]os.FileMode{dir: 0700, filepath.Join(dir, id): 0600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		// Windows uses inherited ACLs instead of POSIX owner/group mode bits.
		if runtime.GOOS != "windows" && info.Mode().Perm() != want {
			t.Errorf("mode %o want %o", info.Mode().Perm(), want)
		}
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, id), old, old); err != nil {
		t.Fatal(err)
	}
	if got, err := driver.Read(id); err != nil || got != "" {
		t.Fatalf("expired %q %v", got, err)
	}
	if err := driver.Gc(60); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, id)); !os.IsNotExist(err) {
		t.Fatalf("GC %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("safe"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, id)); err != nil {
		t.Fatal(err)
	}
	if _, err := driver.Read(id); err == nil {
		t.Fatal("symlink read allowed")
	}
	// Atomic replacement must not follow a pre-existing symlink.
	if err := driver.Write(id, "new"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(outside); string(got) != "safe" {
		t.Fatal("outside file modified")
	}
	if err := driver.Destroy(id); err != nil {
		t.Fatal(err)
	}
	if got, err := driver.Read(id); err != nil || got != "" {
		t.Fatalf("missing %q %v", got, err)
	}
}

func TestSecureSessionCookiesAreHostOnly(t *testing.T) {
	for _, tc := range []struct {
		base   string
		secure bool
		want   string
	}{
		{"app_session", false, "app_session"},
		{"app_session", true, "__Host-app_session"},
		{"__Host-app_session", true, "__Host-app_session"},
		{"", true, "__Host-app_session"},
	} {
		if got := coresession.CookieName(tc.base, tc.secure); got != tc.want {
			t.Errorf("CookieName(%q, %t) = %q, want %q", tc.base, tc.secure, got, tc.want)
		}
	}
}

func TestFileGcKeepsFreshSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	driver, err := coresession.NewFile(dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	expired, fresh := strings.Repeat("a", 40), strings.Repeat("b", 40)
	for _, id := range []string{expired, fresh} {
		if err := driver.Write(id, "synthetic"); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := os.Chtimes(filepath.Join(dir, expired), old, old); err != nil {
		t.Fatal(err)
	}
	if err := driver.Gc(60); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, expired)); !os.IsNotExist(err) {
		t.Fatalf("expired session kept: %v", err)
	}
	if got, err := driver.Read(fresh); err != nil || got != "synthetic" {
		t.Fatalf("fresh session lost: %q %v", got, err)
	}
}
