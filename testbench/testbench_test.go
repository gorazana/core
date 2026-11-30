package testbench

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const bare = `package bootstrap

import contracts "github.com/gorazana/core/module"

// Modules holds the descriptors.
func Modules() []contracts.Module {
 return []contracts.Module{}
}
`

func TestRegister(t *testing.T) {
	src := strings.Replace(bare, "// Modules", "import old \"example.com/old\"\n\n// Modules", 1)
	src = strings.Replace(src, "return []contracts.Module{}", "return []contracts.Module{\n old.Module(), // retain comment\n}", 1)
	registered, err := register([]byte(src), "example.com/new", "things", "things")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"// Modules holds", "old.Module(), // retain comment", "thingsmodule \"example.com/new\"", "thingsmodule.Module(),"} {
		if !strings.Contains(string(registered), want) {
			t.Errorf("missing %q in %s", want, registered)
		}
	}
	again, err := register(registered, "example.com/new", "things", "things")
	if err != nil || !bytes.Equal(registered, again) {
		t.Fatalf("repeated registration changed file: %v\n%s", err, again)
	}
	aliased, err := register([]byte(strings.Replace(bare, "// Modules", "import chosen \"example.com/new\"\n\n// Modules", 1)), "example.com/new", "things", "things")
	if err != nil || !strings.Contains(string(aliased), "chosen.Module()") || strings.Count(string(aliased), "example.com/new") != 1 {
		t.Fatalf("existing alias: %v\n%s", err, aliased)
	}
}

func TestRegisterRejectsUnexpectedSource(t *testing.T) {
	for _, src := range []string{"package !", strings.Replace(bare, "return []contracts.Module{}", "panic(1)", 1), strings.Replace(bare, "func Modules", "func Other", 1), strings.Replace(bare, "[]contracts.Module{}", "[]other.Module{}", 1)} {
		if _, err := register([]byte(src), "example.com/new", "new", "new"); err == nil {
			t.Errorf("unexpected success for %s", src)
		}
	}
}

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

func TestRegisterFromBareCoreAndCompactLiteral(t *testing.T) {
	sources := []string{
		strings.Replace(bare, "import contracts \"github.com/gorazana/core/module\"", "import (\n contracts \"github.com/gorazana/core/module\"\n)", 1),
		strings.Replace(strings.Replace(bare, "// Modules", "import (\"example.com/old\")\n// Modules", 1), "return []contracts.Module{}", "return []contracts.Module{old.Module() /*retain comma, comment*/}", 1),
	}
	for _, src := range sources {
		updated, err := register([]byte(src), "example.com/alerts", "alert-rules", "alerts")
		if err != nil {
			t.Fatal(err)
		}
		repeated, err := register(updated, "example.com/alerts", "alert-rules", "alerts")
		if err != nil || !bytes.Equal(updated, repeated) {
			t.Fatalf("repeat changed result: %v\n%s", err, repeated)
		}
		if !strings.Contains(string(repeated), "alert_rulesmodule.Module(),") {
			t.Fatalf("no descriptor: %s", repeated)
		}
	}
}

func TestLinkPackagePreservesUnrelatedFiles(t *testing.T) {
	app := t.TempDir()
	p := localPackage{Key: "access", Group: "identity", dir: t.TempDir(), mod: "example.com/defender"}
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
	p := localPackage{Key: "billing", Group: "records", dir: t.TempDir(), mod: "example.com/billing"}
	put(t, p.dir, "module.go", "package billing\n")
	put(t, p.dir, "go.mod", "module example.com/billing\n")
	if err := linkPackage(app, p); err != nil {
		t.Fatal(err)
	}
	p.Group = "accounts"
	if err := linkPackage(app, p); err == nil {
		t.Fatal("duplicate key linked under another group")
	}
	if _, err := os.Lstat(filepath.Join(app, "modules", "accounts", "billing")); !os.IsNotExist(err) {
		t.Fatal("created conflicting link")
	}
}

func TestRegisterReservesImplicitPackageNames(t *testing.T) {
	src := strings.Replace(bare, "// Modules", "import \"example.com/other/v2\"\n\n// Modules", 1)
	src = strings.Replace(src, "return []contracts.Module{}", "return []contracts.Module{thingsmodule.Module()}", 1)
	got, err := register([]byte(src), "example.com/new", "things", "things")
	if err != nil || !strings.Contains(string(got), "thingsmodule2.Module()") {
		t.Fatalf("conflicting name: %v\n%s", err, got)
	}
}

func TestLinkPackageRepairsMovedCheckout(t *testing.T) {
	app := t.TempDir()
	p := localPackage{Key: "billing", Group: "records", dir: filepath.Join(t.TempDir(), "billing"), mod: "example.com/billing"}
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
