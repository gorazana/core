package testbench

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func put(t *testing.T, dir, name, data string) {
	t.Helper()
	target := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}
func get(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCopyFeatures(t *testing.T) {
	src, dst := t.TempDir(), filepath.Join(t.TempDir(), "package")
	input := "package feature\nimport boot \"app/bootstrap\" // keep \"app/comment\"\nconst fixture = \"app/data\"\n"
	put(t, src, "feature/nested/example_test.go", input)
	put(t, src, "feature/testdata/broken.go", "package broken\nfunc (")
	put(t, src, "feature/data.bin", "\x00\xffapp/data")
	put(t, dst, "obsolete.txt", "stale")
	if err := copyFeatures(src, dst, "example.com/bench"); err != nil {
		t.Fatal(err)
	}
	if got := get(t, dst, "feature/nested/example_test.go"); got != strings.Replace(input, "\"app/bootstrap\"", "\"example.com/bench/bootstrap\"", 1) {
		t.Fatal(got)
	}
	if got := get(t, dst, "feature/testdata/broken.go"); got != "package broken\nfunc (" {
		t.Fatal("changed malformed parser fixture")
	}
	if got := get(t, dst, "feature/data.bin"); got != "\x00\xffapp/data" {
		t.Fatalf("binary data changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dst, "obsolete.txt")); !os.IsNotExist(err) {
		t.Fatal("stale copied fixture was retained")
	}
	put(t, src, "invalid.go", "package broken; func (")
	if err := copyFeatures(src, dst, "example.com/different"); err == nil {
		t.Fatal("accepted malformed Go")
	}
	if !strings.Contains(get(t, dst, "feature/nested/example_test.go"), "example.com/bench/bootstrap") {
		t.Fatal("failed copy replaced previous files")
	}
	if get(t, src, "feature/nested/example_test.go") != input {
		t.Fatal("changed package source")
	}
}

func TestArguments(t *testing.T) {
	for _, args := range [][]string{nil, {"bogus"}, {"init", "--core"}, {"init", "--version", "main", "--core", "../core"}, {"init", "extra"}, {"add"}, {"test", "one", "two"}, {"serve", "--core", "x"}, {"reset", "."}, {"add", "--dir", ""}, {"test", "--unknown", "one"}} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("accepted %q", args)
		}
	}
	for _, args := range [][]string{{"init", "--version", "main"}, {"add", "one", "--dir", "elsewhere", "two"}, {"test", "--dir", "elsewhere", "one"}, {"reset"}} {
		if _, err := parseArgs(args); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestResetOnlyOwnedBench(t *testing.T) {
	parent := t.TempDir()
	app := filepath.Join(parent, "elsewhere")
	put(t, app, "personal", "mine")
	if err := reset(app); err == nil {
		t.Fatal("removed unmarked directory")
	}
	if get(t, app, "personal") != "mine" {
		t.Fatal("damaged unmarked directory")
	}
	put(t, app, markerName, markerValue)
	alias := filepath.Join(parent, "link")
	if err := os.Symlink(app, alias); err != nil {
		t.Fatal(err)
	}
	if err := reset(alias); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := reset(app); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(app); !os.IsNotExist(err) {
		t.Fatal("bench still exists")
	}
	if err := reset(app); err != nil {
		t.Fatal(err)
	}
}

func TestLinkPackagePreservesUnrelatedFiles(t *testing.T) {
	app := t.TempDir()
	p := localPackage{packageSource: packageSource{Manifest: manifest.Manifest{Key: "access"}, dir: t.TempDir(), mod: "example.com/defender"}, localGroup: "identity"}
	other := t.TempDir()
	put(t, p.dir, "go.mod", "module example.com/defender\n")
	put(t, other, "go.mod", "module example.com/unrelated\n")
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(app, "modules", "identity", "access")
	if target, err := os.Readlink(dest); err != nil || target != p.dir {
		t.Fatalf("link %s: %v", target, err)
	}
	if err := os.Remove(dest); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, dest); err != nil {
		t.Fatal(err)
	}
	if err := linkPackage(app, p); err == nil {
		t.Fatal("replaced unrelated checkout")
	}
	if target, err := os.Readlink(dest); err != nil || target != other {
		t.Fatalf("lost checkout: %v", err)
	}
}

func TestLinkPackageRejectsCrossGroupCollision(t *testing.T) {
	app := t.TempDir()
	p := localPackage{packageSource: packageSource{Manifest: manifest.Manifest{Key: "billing"}, dir: t.TempDir(), mod: "example.com/billing"}, localGroup: "records"}
	put(t, p.dir, "module.go", "package billing\n")
	put(t, p.dir, "go.mod", "module example.com/billing\n")
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	p.localGroup = "accounts"
	if err := linkPackage(app, p); err == nil {
		t.Fatal("duplicate key linked under another group")
	}
	if _, err := os.Lstat(filepath.Join(app, "modules", "accounts", "billing")); !os.IsNotExist(err) {
		t.Fatal("created conflicting link")
	}
}

func TestLinkPackageRepairsMovedCheckout(t *testing.T) {
	app := t.TempDir()
	p := localPackage{packageSource: packageSource{Manifest: manifest.Manifest{Key: "billing"}, dir: filepath.Join(t.TempDir(), "billing"), mod: "example.com/billing"}, localGroup: "records"}
	put(t, p.dir, "go.mod", "module example.com/billing\n")
	put(t, p.dir, "module.go", "package billing\n")
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	moved := p.dir + "-moved"
	if err := os.Rename(p.dir, moved); err != nil {
		t.Fatal(err)
	}
	p.dir = moved
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	if target, err := os.Readlink(filepath.Join(app, "modules", "records", "billing")); err != nil || !sameDirectory(target, moved) {
		t.Fatalf("link=%q, %v", target, err)
	}
}
