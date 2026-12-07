package installer

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallChecksGoravelCompatibilityDuringDryRun(t *testing.T) {
	tests := []struct {
		name      string
		directive string
		want      string
	}{
		{"supported initial release", "require github.com/goravel/framework v1.18.0\n", ""},
		{"supported later patch", "require (\n\tgithub.com/goravel/framework v1.18.42\n)\n", ""},
		{"older minor", "require github.com/goravel/framework v1.17.9\n", "v1.17.9"},
		{"newer minor", "require github.com/goravel/framework v1.19.0\n", "v1.19.0"},
		{"prerelease", "require github.com/goravel/framework v1.18.1-rc.1\n", "v1.18.1-rc.1"},
		{"pseudo-version", "require github.com/goravel/framework v1.18.1-0.20260101000000-123456789abc\n", "v1.18.1-0.20260101000000-123456789abc"},
		{"missing", "require github.com/goravel/console v1.18.0\n", "no github.com/goravel/framework requirement"},
		{"older replacement", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework => github.com/goravel/framework v1.17.9\n", "v1.17.9"},
		{"supported replacement", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework => github.com/goravel/framework v1.18.4\n", ""},
		{"unmatched replacement", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework v1.18.1 => ../framework\n", ""},
		{"specific replacement takes precedence", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework => ../framework\nreplace github.com/goravel/framework v1.18.0 => github.com/goravel/framework v1.18.4\n", ""},
		{"local replacement", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework v1.18.0 => ../framework\n", "../framework"},
		{"fork replacement", "require github.com/goravel/framework v1.18.0\nreplace github.com/goravel/framework => example.com/fork/framework v1.18.0\n", "example.com/fork/framework v1.18.0"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			goMod := "module example.com/app\n\n" + tt.directive
			if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			err := Install(Options{Dir: dir, DryRun: true, Out: &out})
			if tt.want == "" {
				if err != nil || !strings.Contains(out.String(), "Dry run") {
					t.Fatalf("Install() error = %v, output = %q, want dry-run plan", err, out.String())
				}
				return
			}
			if err == nil || !strings.HasPrefix(err.Error(), "Gorazana core v") || !strings.Contains(err.Error(), "supports Goravel 1.18; this app uses "+tt.want) {
				t.Fatalf("Install() error = %v, want a compatibility error identifying %q", err, tt.want)
			}
			if out.Len() != 0 {
				t.Fatalf("Install() output = %q, want no install plan", out.String())
			}
		})
	}
}

func TestInstallRefusesUnsupportedAppBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/app\n\nrequire github.com/goravel/framework v1.19.0\n"
	main := "package main\n"
	for name, contents := range map[string]string{"go.mod": goMod, "main.go": main} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	err := Install(Options{Dir: dir, Out: &bytes.Buffer{}, SkipGoTidy: true})
	if err == nil || !strings.Contains(err.Error(), "supports Goravel 1.18; this app uses v1.19.0") {
		t.Errorf("Install() error = %v, want a compatibility error", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("app has %d entries after Install(), want 2", len(entries))
	}
	for name, want := range map[string]string{"go.mod": goMod, "main.go": main} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Errorf("%s after Install() = %q, %v, want %q", name, got, err, want)
		}
	}
}

func TestInstallBacksUpAndPublishesVitestSetup(t *testing.T) {
	dir := t.TempDir()
	goMod := "module example.com/app\n\nrequire github.com/goravel/framework v1.18.0\n"
	const oldSetup = "// Existing application setup\n"
	for name, contents := range map[string]string{"go.mod": goMod, "vitest.setup.ts": oldSetup} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := Install(Options{Dir: dir, Out: &bytes.Buffer{}, SkipGoTidy: true}); err != nil {
		t.Fatal(err)
	}

	backups, err := filepath.Glob(filepath.Join(dir, ".gorazana-backup", "*", "vitest.setup.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("found %d backups for vitest.setup.ts, want 1", len(backups))
	}
	backup, err := os.ReadFile(backups[0])
	if err != nil || string(backup) != oldSetup {
		t.Errorf("backed-up Vitest setup = %q, %v, want %q", backup, err, oldSetup)
	}
	setup, err := os.ReadFile(filepath.Join(dir, "vitest.setup.ts"))
	if err != nil || len(setup) == 0 || string(setup) == oldSetup {
		t.Errorf("installed Vitest setup = %q, %v, want the replacement setup", setup, err)
	}
}

func TestInstallWritesAnEmptyBrowserPackageList(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/app\n\nrequire github.com/goravel/framework v1.18.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Install(Options{Dir: dir, Out: &bytes.Buffer{}, SkipGoTidy: true}); err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(filepath.Join(dir, "tests", "browser", "packages_test.go"))
	if err != nil || !strings.HasPrefix(string(list), "// Code generated by gorazana; DO NOT EDIT.") || !strings.Contains(string(list), "var browserPackages = []featuretest.BrowserPackage{}") {
		t.Fatalf("installed browser package list = %q, %v", list, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "tests", "browser", "server_test.go")); err != nil {
		t.Fatalf("browser server stub missing beside the list: %v", err)
	}
}
