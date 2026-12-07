package appinit

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// fakeTools only materializes the clone. Every later check exercises the
// initializer's real file handling without running Git, Go, or npm.
func fakeTools(t *testing.T, app string, calls *[]string, failAt string) func(*exec.Cmd) error {
	t.Helper()
	return func(cmd *exec.Cmd) error {
		args := fixtureArgs(cmd.Args)
		label := strings.Join(args, " ")
		if args[0] == "git" && args[1] == "clone" {
			if !slices.Equal(args[:len(args)-1], []string{"git", "clone", "--quiet", "--depth", "1", "--branch", "v1.18.0", "https://github.com/goravel/goravel.git"}) {
				t.Fatalf("unexpected clone: %q", args)
			}
			clone := args[len(args)-1]
			if err := os.MkdirAll(filepath.Join(clone, ".git"), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, ".env.example"), []byte("APP_KEY=\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, ".gitignore"), []byte("# keep skeleton rules\n/.env"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, "README.md"), []byte("# Goravel\n\nGoravel is a web application framework.\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, "go.mod"), []byte("module goravel\n\ngo 1.26.11\n\nrequire github.com/goravel/framework v1.18.0\n"), 0644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(clone, "observer.go"), []byte("package main\nimport observer \"goravel/contracts\" // keep \"goravel/comment\"\nconst fixture = \"goravel/contracts\"\n"), 0644); err != nil {
				t.Fatal(err)
			}
			label = "clone"
		} else {
			if _, err := os.Stat(filepath.Join(app, ".git")); !os.IsNotExist(err) {
				t.Fatalf("inherited skeleton Git history at %s", label)
			}
			if strings.Contains(label, "artisan key:generate") {
				if cmd.Stdout != io.Discard || cmd.Stderr != io.Discard {
					t.Error("key output is visible")
				}
				b, err := os.ReadFile(filepath.Join(app, ".env"))
				if err != nil || string(b) != "APP_KEY=\n" {
					t.Fatalf(".env: %q, %v", b, err)
				}
			}
		}
		*calls = append(*calls, label)
		if label == failAt {
			return errors.New("simulated subprocess error")
		}
		return nil
	}
}

func TestCreatePinnedApp(t *testing.T) {
	for _, skip := range []bool{false, true} {
		t.Run(map[bool]string{false: "frontend", true: "backend"}[skip], func(t *testing.T) {
			app := filepath.Join(t.TempDir(), "nested", "demo")
			core := t.TempDir()
			if err := os.MkdirAll(filepath.Join(core, "cmd", "gorazana"), 0755); err != nil {
				t.Fatal(err)
			}
			var calls []string
			err := create(Options{Dir: app, Core: core, SkipFrontend: skip}, fakeTools(t, app, &calls, ""))
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"clone", "go run ./cmd/gorazana install --dir " + app + " --replace " + core, "go run . artisan key:generate", "go run . artisan migrate", "go run . artisan modules:apply"}
			if !skip {
				want = append(want, "npm ci --no-audit --no-fund", "npm run types", "npm run glyphs", "npm run build")
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatalf("steps: %q, want %q", calls, want)
			}
			ignores, err := os.ReadFile(filepath.Join(app, ".gitignore"))
			if err != nil {
				t.Fatal(err)
			}
			if want := "# keep skeleton rules\n/.env\nnode_modules/\nstorage/\npublic/build/\n"; string(ignores) != want {
				t.Fatalf("generated .gitignore = %q, want %q", ignores, want)
			}
			if _, err := os.Lstat(filepath.Join(app, TestbenchMarker)); !os.IsNotExist(err) {
				t.Fatal("marked ordinary app as a testbench")
			}
			assertGorazanaReadme(t, app, "npm")
		})
	}
}

func TestCreateFailureAndNoClobber(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "app")
	var calls []string
	err := create(Options{Dir: dir, Version: "main", Testbench: true}, fakeTools(t, dir, &calls, "go run . artisan migrate"))
	if err == nil || !strings.Contains(err.Error(), "simulated subprocess error") {
		t.Fatalf("lost cause: %v", err)
	}
	if calls[len(calls)-1] != "go run . artisan migrate" || !slices.Contains(calls, "go run github.com/gorazana/core/cmd/gorazana@main install --version main") {
		t.Fatalf("unexpected calls: %q", calls)
	}
	ignore, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || !strings.Contains(string(ignore), "\n"+TestbenchMarker+"\n") {
		t.Fatalf("bench marker missing from .gitignore: %q, %v", ignore, err)
	}
	marker, err := os.ReadFile(filepath.Join(dir, TestbenchMarker))
	if err != nil || string(marker) != TestbenchMarkerValue {
		t.Fatal("failed bench cannot be reset")
	}
	if err = os.WriteFile(filepath.Join(dir, "existing"), []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	if err = create(Options{Dir: dir}, func(*exec.Cmd) error { t.Fatal("tools ran for existing directory"); return nil }); err == nil {
		t.Fatal("accepted existing directory")
	}
	if b, err := os.ReadFile(filepath.Join(dir, "existing")); err != nil || string(b) != "mine" {
		t.Fatal("clobbered existing directory")
	}
}

func TestCreateNamesModuleBeforeInstallingCore(t *testing.T) {
	app := filepath.Join(t.TempDir(), "nested", "myapp")
	var calls []string
	fake := fakeTools(t, app, &calls, "")
	checked := false
	err := create(Options{Dir: app, Version: "main", SkipFrontend: true}, func(cmd *exec.Cmd) error {
		if strings.Contains(strings.Join(cmd.Args, " "), " install ") {
			checked = true
			mod, err := os.ReadFile(filepath.Join(app, "go.mod"))
			if err != nil || !strings.HasPrefix(string(mod), "module myapp\n") {
				t.Fatalf("module was not named before install: %q, %v", mod, err)
			}
			if !strings.Contains(string(mod), "github.com/goravel/framework v1.18.0") {
				t.Fatal("changed the pinned framework requirement")
			}
			source, err := os.ReadFile(filepath.Join(app, "observer.go"))
			if err != nil || !strings.Contains(string(source), "observer \"myapp/contracts\"") {
				t.Fatalf("skeleton Go import was not renamed: %q, %v", source, err)
			}
			if !strings.Contains(string(source), "// keep \"goravel/comment\"") || !strings.Contains(string(source), "const fixture = \"goravel/contracts\"") {
				t.Fatalf("changed non-import source content: %s", source)
			}
		}
		return fake(cmd)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !checked {
		t.Fatal("core was not installed")
	}
}

// Fake executors assert the requested tool operation while real execution tests
// cover Windows batch-shim argument mapping.
func fixtureArgs(args []string) []string {
	if len(args) >= 5 && strings.EqualFold(filepath.Base(args[0]), "cmd.exe") && args[1] == "/d" && args[2] == "/v:off" && args[3] == "/c" {
		return args[4:]
	}
	return args
}

// The cloned Goravel skeleton README must not survive: the app documents its
// Gorazana workflow instead.
func assertGorazanaReadme(t *testing.T, app, manager string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(app, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	readme := string(raw)
	if strings.Contains(readme, "Goravel is a web application framework") || strings.Contains(readme, "@@") {
		t.Fatalf("generated README kept skeleton or placeholder text:\n%s", readme)
	}
	if !strings.HasPrefix(readme, "# "+filepath.Base(app)+"\n\nA [Gorazana](https://github.com/gorazana/core) application.") {
		t.Fatalf("generated README is not the Gorazana application guide:\n%s", readme)
	}
	for _, want := range []string{
		"Go 1.26.11 or newer, Node.js 22 or newer with " + manager,
		"go run . artisan migrate", "go run . artisan modules:apply", "go run . artisan db:seed",
		"AUTH_SEED_EMAIL=", "AUTH_SEED_PASSWORD=",
		"go run . artisan tenant:migrate --all", "go run . artisan tenant:permissions --all --grant-owner",
		"`gorazana dev`", "`gorazana add defender tenancy`", "`gorazana remove <key>`", "`gorazana upgrade --to <version> --dry-run`", "`gorazana doctor`",
		"https://github.com/gorazana/core#readme", "https://github.com/gorazana/defender#readme", "https://github.com/gorazana/tenancy#readme",
	} {
		if !strings.Contains(readme, want) {
			t.Errorf("generated README lacks %q", want)
		}
	}
	if strings.Index(readme, "artisan migrate") > strings.Index(readme, "artisan modules:apply") || strings.Index(readme, "artisan modules:apply") > strings.Index(readme, "artisan db:seed") {
		t.Error("generated README must order migrate, modules:apply, then db:seed")
	}
}
