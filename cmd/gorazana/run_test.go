package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRunArgumentMapping(t *testing.T) {
	for _, test := range []struct {
		only  string
		jobs  bool
		names []string
	}{
		{"", true, []string{"server", "vite", "worker"}},
		{"", false, []string{"server", "vite"}},
		{"server", true, []string{"server"}},
		{"vite", false, []string{"vite"}},
		{"worker", false, []string{"worker"}},
	} {
		procs := devProcesses("/app", "app", "pnpm", test.only, test.jobs)
		var names []string
		for _, p := range procs {
			names = append(names, p.Name)
			if p.Dir != "/app" {
				t.Fatal("wrong working directory")
			}
			if p.Name == "vite" && !strings.Contains(strings.Join(p.Command, " "), "pnpm run dev:vite") {
				t.Fatalf("wrong manager: %v", p.Command)
			}
			if p.Name == "worker" && !reflect.DeepEqual(p.Command, []string{"app", "artisan", "jobs:work"}) {
				t.Fatalf("wrong worker: %v", p.Command)
			}
		}
		if !reflect.DeepEqual(names, test.names) {
			t.Fatalf("%s: %v", test.only, names)
		}
	}
	if validateDev("unknown", false) == nil || validateDev("server", true) == nil {
		t.Fatal("accepted incompatible options")
	}
}

func TestGoReloadFingerprint(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("main.go", "package main")
	first, err := goSourceFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	write("node_modules/ignore.go", "ignored")
	write("storage/cache.go", "ignored")
	second, err := goSourceFingerprint(dir)
	if err != nil || second != first {
		t.Fatal("cache triggered a rebuild")
	}
	write("main.go", "package app ")
	third, err := goSourceFingerprint(dir)
	if err != nil || third == first {
		t.Fatal("Go source change missed")
	}
}

func TestRunAppManager(t *testing.T) {
	dir := t.TempDir()
	for _, test := range []struct{ json, want string }{{"{}", "npm"}, {`{"packageManager":"npm@10.9.4"}`, "npm"}, {`{"packageManager":"pnpm@10.0.0"}`, "pnpm"}, {`{"packageManager":"bun@1.0.0"}`, ""}} {
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(test.json), 0644); err != nil {
			t.Fatal(err)
		}
		got, err := appManager(dir)
		if got != test.want || (err != nil) != (test.want == "") {
			t.Fatalf("%s: %q %v", test.json, got, err)
		}
	}
}
