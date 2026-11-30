package appinit

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gorazana/core/internal/packagemanager"
)

func TestApplicationCommandUsesDeclaredManager(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"packageManager":"pnpm@10.11.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := Command(root, "npm", "run", "build")
	want := packagemanager.Argv("pnpm", "run", "build")
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("app selected pnpm, got %q; want %q", cmd.Args, want)
	}
	cmd = Command(root, "npm", "ci", "--no-audit", "--no-fund")
	want = packagemanager.Argv("pnpm", "install", "--frozen-lockfile")
	if !slices.Equal(cmd.Args, want) {
		t.Fatalf("frozen install got %q; want %q", cmd.Args, want)
	}
}

func TestCreateRejectsUnsupportedManagerBeforeToolsOrFiles(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	calls := 0
	err := create(Options{Dir: dir, PackageManager: "bun@1.0.0"}, func(*exec.Cmd) error { calls++; return errors.New("tool should not run") })
	if err == nil || calls != 0 {
		t.Fatalf("unsupported manager: calls=%d err=%v", calls, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("unsupported manager created app: %v", err)
	}
}
