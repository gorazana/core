package apppackages

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/packageownership"
)

func targetFixture(t *testing.T, f *packageFixture) string {
	t.Helper()
	path := f.source("github.com/gorazana/native", "native", "platform")
	dir := f.available[path].Dir
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(dir, "module.json")
	raw, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var manifest catalogue.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Kind = "target"
	manifest.Target.Files = []catalogue.TargetFile{
		{Source: "native.go.stub", Destination: "cmd/native/main.go", Template: true},
		{Source: "task.stub", Destination: "Taskfile.native.yml", Template: true},
	}
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(manifestFile, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestFile, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "native.go.stub"), []byte("package main\nimport _ \"github.com/gorazana/native\"\nimport _ \"{{.AppModule}}/bootstrap\"\n// {{.AppName}} {{.AppID}}\nfunc main() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "task.stub"), []byte("version: '3'\n# {{.AppName}}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTargetAddAndRemoveOwnsOnlyPublishedFiles(t *testing.T) {
	f := newPackageFixture(t)
	targetFixture(t, f)
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(f.app, "cmd/native/main.go")
	raw, err := os.ReadFile(name)
	if err != nil || !bytes.Contains(raw, []byte("\"myapp/bootstrap\"")) || !bytes.Contains(raw, []byte("// myapp myapp")) {
		t.Fatalf("rendered target: %s, %v", raw, err)
	}
	state, err := packageownership.Read(f.app)
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(state.Packages["native"])
	if !bytes.Contains(encoded, []byte(`"targetFiles"`)) {
		t.Fatalf("missing target ownership: %s", encoded)
	}
	keep := filepath.Join(f.app, "cmd/native/notes.txt")
	if err := os.WriteFile(keep, []byte("user notes"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatalf("idempotent add: %v", err)
	}
	if err := Remove(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatalf("owned target remains: %v", err)
	}
	if got, err := os.ReadFile(keep); err != nil || string(got) != "user notes" {
		t.Fatalf("user file changed: %q, %v", got, err)
	}
}

func TestTargetEditsRefusedBeforeAnyTools(t *testing.T) {
	f := newPackageFixture(t)
	targetFixture(t, f)
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(f.app, "cmd/native/main.go")
	if err := os.WriteFile(name, []byte("user customization"), 0644); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	for _, action := range []func() error{
		func() error { return Add(f.options(), []string{"native"}) },
		func() error { return Remove(f.options(), []string{"native"}) },
	} {
		if err := action(); err == nil || !strings.Contains(err.Error(), "local edits") {
			t.Fatalf("expected edit refusal: %v", err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("tools ran before edit refusal: %v", f.calls)
	}
}

func TestTargetFailureRestoresAppAndRefusesCollisions(t *testing.T) {
	for _, failure := range []string{"build", "collision", "source-symlink", "destination-symlink", "template"} {
		t.Run(failure, func(t *testing.T) {
			f := newPackageFixture(t)
			path := targetFixture(t, f)
			outside := t.TempDir()
			switch failure {
			case "build":
				f.fail = "go build -o"
			case "collision":
				if err := os.WriteFile(filepath.Join(f.app, "Taskfile.native.yml"), []byte("user task"), 0644); err != nil {
					t.Fatal(err)
				}
			case "source-symlink":
				name := filepath.Join(f.available[path].Dir, "native.go.stub")
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(outside, "secret"), name); err != nil {
					t.Fatal(err)
				}
			case "destination-symlink":
				if err := os.Symlink(outside, filepath.Join(f.app, "cmd")); err != nil {
					t.Fatal(err)
				}
			case "template":
				if err := os.WriteFile(filepath.Join(f.available[path].Dir, "native.go.stub"), []byte("{{.UnknownValue}}"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			var before map[string]string
			if failure != "destination-symlink" {
				var err error
				before, err = hashTree(f.app)
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := Add(f.options(), []string{"native"}); err == nil {
				t.Fatal("accepted unsafe or failed publication")
			}
			if before != nil {
				after, err := hashTree(f.app)
				if err != nil || !reflect.DeepEqual(before, after) {
					t.Fatalf("failed publication changed app: %v", err)
				}
			}
			if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
				t.Fatalf("wrote outside app: %v, %v", entries, err)
			}
		})
	}
}

func TestTargetUpgradeRemovesObsoleteOwnedFileAndProtectsHostReferences(t *testing.T) {
	f := newPackageFixture(t)
	path := targetFixture(t, f)
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	manifestFile := filepath.Join(f.available[path].Dir, "module.json")
	raw, err := os.ReadFile(manifestFile)
	if err != nil {
		t.Fatal(err)
	}
	var manifest catalogue.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Target.Files[1].Destination = "Taskfile.desktop.yml"
	raw, _ = json.Marshal(manifest)
	if err := os.WriteFile(manifestFile, raw, 0644); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.app, "Taskfile.native.yml")); !os.IsNotExist(err) {
		t.Fatalf("obsolete owned file retained: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.app, "Taskfile.desktop.yml")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.app, "custom.go"), []byte("package main\nimport _ \"github.com/gorazana/native\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := Remove(f.options(), []string{"native"}); err == nil || !strings.Contains(err.Error(), "custom.go still imports") {
		t.Fatalf("host dependency not protected: %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("host reference refusal ran tools: %v", f.calls)
	}
}

func TestBenchTargetPublicationCommitRollbackAndFailedMetadataWrite(t *testing.T) {
	for _, commit := range []bool{false, true} {
		f := newPackageFixture(t)
		path := targetFixture(t, f)
		pkg, err := readPackage(f.available[path])
		if err != nil {
			t.Fatal(err)
		}
		finish, err := PublishBenchTargets(f.app, "example.com/myapp", []TargetPackage{{Key: "native", Dir: pkg.Dir, Kind: pkg.Manifest.Kind, Target: pkg.Manifest.Target}})
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(filepath.Join(f.app, "cmd/native/main.go"))
		if err != nil || !bytes.Contains(raw, []byte("// myapp example.com.myapp")) {
			t.Fatalf("bench context %s, %v", raw, err)
		}
		if err := finish(commit); err != nil {
			t.Fatal(err)
		}
		_, err = os.Stat(filepath.Join(f.app, "cmd/native/main.go"))
		if commit && err != nil || !commit && !os.IsNotExist(err) {
			t.Fatalf("commit=%v: %v", commit, err)
		}
		if err := finish(commit); err == nil {
			t.Fatal("accepted a repeated transaction finish")
		}
	}
	// Metadata parents cannot be a symlink. Refusal must leave the target absent.
	f := newPackageFixture(t)
	path := targetFixture(t, f)
	pkg, err := readPackage(f.available[path])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(f.app, ".gorazana")); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishBenchTargets(f.app, "myapp", []TargetPackage{{Key: "native", Dir: pkg.Dir, Kind: pkg.Manifest.Kind, Target: pkg.Manifest.Target}}); err == nil {
		t.Fatal("accepted metadata symlink")
	}
	if _, err := os.Stat(filepath.Join(f.app, "cmd/native/main.go")); !os.IsNotExist(err) {
		t.Fatalf("target changed on metadata failure: %v", err)
	}
}

func TestTargetAppDataIdentityIsStableBoundedAndDistinguishesModules(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "id.stub"), []byte("{{.AppID}}"), 0644); err != nil {
		t.Fatal(err)
	}
	pkg := TargetPackage{Key: "native", Dir: dir, Kind: "target", Target: catalogue.Target{Files: []catalogue.TargetFile{{Source: "id.stub", Destination: "build/native/id", Template: true}}}}
	seen := map[string]string{}
	for _, module := range []string{"myapp", "example.com/foo/bar", "example.com/foo.bar", "example.com/" + strings.Repeat("long/", 40) + "app"} {
		files, err := renderTarget(pkg, module)
		if err != nil {
			t.Fatal(err)
		}
		id := string(files[0].data)
		if len(id) > 128 || len(id) == 0 || strings.ContainsAny(id, "/\\:") {
			t.Fatalf("invalid app data identity %q", id)
		}
		if previous, duplicate := seen[id]; duplicate {
			t.Fatalf("%s and %s share app data identity %s", module, previous, id)
		}
		again, err := renderTarget(pkg, module)
		if err != nil || string(again[0].data) != id {
			t.Fatalf("unstable app data identity: %v", err)
		}
		seen[id] = module
	}
}

func TestTargetOperationsProtectCustomGoSiblings(t *testing.T) {
	f := newPackageFixture(t)
	modulePath := targetFixture(t, f)
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(f.app, "cmd/native/custom.go")
	if err := os.WriteFile(custom, []byte("//go:build native\n\npackage main\nfunc custom() { main() }\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{"native"}); err != nil {
		t.Fatalf("unchanged re-add refused: %v", err)
	}
	f.calls = nil
	if err := Remove(f.options(), []string{"native"}); err == nil {
		t.Fatal("removal broke custom Go sibling")
	}
	if len(f.calls) != 0 {
		t.Fatalf("removal ran tools before reference check: %v", f.calls)
	}
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(f.available[modulePath].Dir, "native.go.stub")
	raw, err := os.ReadFile(stub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stub, append(raw, []byte("// upgraded entry\n")...), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Add(f.options(), []string{"native"}); err == nil {
		t.Fatal("upgrade changed shared target declarations")
	}
	after, err := hashTree(f.app)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("refused target upgrade changed app: %v", err)
	}
}
