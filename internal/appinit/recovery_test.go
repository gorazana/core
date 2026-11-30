package appinit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFailedAppCleanupAndMarkedBenchRecovery(t *testing.T) {
	for _, bench := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "demo")
		var calls []string
		o := Options{Dir: dir, Testbench: bench, Version: "main", SkipFrontend: true}
		if err := create(o, fakeTools(t, dir, &calls, "go run . artisan migrate")); err == nil {
			t.Fatal("expected failure")
		}
		if !bench {
			if _, err := os.Lstat(dir); !os.IsNotExist(err) {
				t.Fatalf("failed ordinary app remains: %v", err)
			}
			continue
		}
		// A linked sibling must survive recovery of a marked, partial bench.
		outside := filepath.Join(filepath.Dir(dir), "checkout")
		if err := os.Mkdir(outside, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("mine"), 0444); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "linked")); err != nil {
			t.Logf("symlink unavailable: %v", err)
		}
		calls = nil
		if err := create(o, fakeTools(t, dir, &calls, "")); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(calls, "clone") {
			t.Fatal("partial bench not rebuilt")
		}
		if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
			t.Fatal(err)
		}
		calls = nil
		if err := create(o, func(cmd *exec.Cmd) error {
			if cmd.Args[1] != "env" {
				t.Fatalf("ready bench ran %q", cmd.Args)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCleanupRetriesAndSkipsLinkedDirectories(t *testing.T) {
	var attempts, repairs int
	var delays []time.Duration
	err := removeWithRetry("owned", func(string) error {
		attempts++
		if attempts < 4 {
			return os.ErrPermission
		}
		return nil
	}, func(string) error { repairs++; return nil }, func(delay time.Duration) { delays = append(delays, delay) })
	if err != nil || repairs != 3 || !slices.Equal(delays, []time.Duration{25 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond}) {
		t.Fatal(err, repairs, delays)
	}
	err = removeWithRetry("owned", func(string) error { return os.ErrPermission }, func(string) error { return nil }, func(time.Duration) {})
	if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	parent := t.TempDir()
	app, outside := filepath.Join(parent, "app"), filepath.Join(parent, "outside")
	for _, dir := range []string{app, outside} {
		if err := os.Mkdir(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "readonly"), []byte("keep"), 0444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(app, "link")); err != nil {
		t.Skip(err)
	}
	if err := makeWritable(app); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{app, outside} {
		info, err := os.Stat(filepath.Join(dir, "readonly"))
		if err != nil || (info.Mode().Perm()&0200 != 0) != (dir == app) {
			t.Fatal(dir, info, err)
		}
	}
}

func TestBenchRejectsConcurrentResetAndInit(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, TestbenchMarker), []byte(TestbenchMarkerValue), 0600); err != nil {
		t.Fatal(err)
	}
	release, err := lockBench(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := ResetTestbench(dir); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatal(err)
	}
	if err := create(Options{Dir: dir, Testbench: true}, func(*exec.Cmd) error { return nil }); err == nil || !strings.Contains(err.Error(), "in use") {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresStorageValidationAndPersistence(t *testing.T) {
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_DATABASE", "books")
	t.Setenv("DB_USERNAME", "owner")
	t.Setenv("DB_PORT", "")
	t.Setenv("DB_PASSWORD", "space # and $")
	values, err := databaseValues("postgres")
	if err != nil {
		t.Fatal(err)
	}
	data := string(configureDatabase([]byte("APP_NAME=store\nDB_CONNECTION=sqlite\nDB_DATABASE=storage/db\n"), values))
	for _, want := range []string{"APP_NAME=store", "DB_DATABASE=books", "DB_CONNECTION=postgres", "DB_PORT=5432", "DB_PASSWORD='space # and $'"} {
		if !strings.Contains(data, want) {
			t.Error("missing", want)
		}
	}
	if strings.Contains(data, "storage/db") {
		t.Fatal("old database retained")
	}
	t.Setenv("DB_USERNAME", "")
	dir := filepath.Join(t.TempDir(), "reject")
	if err := create(Options{Dir: dir, Storage: "postgres"}, func(*exec.Cmd) error { t.Fatal("launched a tool"); return nil }); err == nil {
		t.Fatal("missing postgres option accepted")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
