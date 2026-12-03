package catalogue

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestSourceDeclarationsReadPublishedCoreAndPreserveExactFiles(t *testing.T) {
	source, original := coreDeclarationSource(t)
	beforeMod, _ := os.ReadFile(filepath.Join(source, "go.mod"))
	beforeSum, _ := os.ReadFile(filepath.Join(source, "go.sum"))
	got, err := ReadCoreManifest(source)
	if err != nil {
		t.Fatal(err)
	}
	want, err := manifest.Decode(bytes.NewReader(original))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) || got.Package != "github.com/gorazana/core" || got.Version != "0.8.0" {
		t.Fatalf("selected source declaration changed: %#v", got)
	}
	if len(got.Provides) != 6 {
		t.Fatalf("published claims were lost: %#v", got.Provides)
	}
	for _, capability := range got.Provides {
		if capability.Version != (manifest.APIVersion{Major: 1}) {
			t.Fatalf("package release became interface version: %#v", capability)
		}
	}
	after, _ := os.ReadFile(filepath.Join(source, "providers/module.json"))
	afterMod, _ := os.ReadFile(filepath.Join(source, "go.mod"))
	afterSum, _ := os.ReadFile(filepath.Join(source, "go.sum"))
	if !bytes.Equal(original, after) || !bytes.Equal(beforeMod, afterMod) || !bytes.Equal(beforeSum, afterSum) {
		t.Fatal("read-only declaration lookup changed manifest or source Go metadata")
	}
	if got := CheckManifests([]manifest.Manifest{got}, ManifestCheckOptions{}); len(got) != 0 {
		t.Fatalf("published Core descriptor rejected: %#v", got)
	}
}

func TestSourceDeclarationsRequireIndependentCoreSourceIdentity(t *testing.T) {
	for name, change := range map[string]func(*testing.T, string, []byte){
		"wrong source module": func(t *testing.T, root string, _ []byte) {
			writeCoreDeclarationFile(t, root, "go.mod", "module example.test/fork\n")
		},
		"missing source module": func(t *testing.T, root string, _ []byte) { writeCoreDeclarationFile(t, root, "go.mod", "go 1.26\n") },
		"duplicate source module": func(t *testing.T, root string, _ []byte) {
			writeCoreDeclarationFile(t, root, "go.mod", "module github.com/gorazana/core\nmodule github.com/gorazana/core\n")
		},
		"malformed source module": func(t *testing.T, root string, _ []byte) { writeCoreDeclarationFile(t, root, "go.mod", "module (\n") },
		"wrong package identity": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", strings.Replace(string(raw), "github.com/gorazana/core", "example.test/fork", 1))
		},
		"wrong descriptor key": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", strings.Replace(string(raw), `"key": "core"`, `"key": "other"`, 1))
		},
		"schema one": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", strings.Replace(string(raw), `"schema": 2`, `"schema": 1`, 1))
		},
		"case folded identity": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", strings.Replace(string(raw), `"package":`, `"Package":`, 1))
		},
		"duplicate identity": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", strings.Replace(string(raw), `"schema": 2`, `"schema": 2, "package":"github.com/gorazana/core"`, 1))
		},
		"trailing document": func(t *testing.T, root string, raw []byte) {
			writeCoreDeclarationFile(t, root, "providers/module.json", string(raw)+"{}")
		},
		"missing descriptor": func(t *testing.T, root string, _ []byte) {
			if err := os.Remove(filepath.Join(root, "providers/module.json")); err != nil {
				t.Fatal(err)
			}
		},
		"descriptor directory": func(t *testing.T, root string, _ []byte) {
			if err := os.Remove(filepath.Join(root, "providers/module.json")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "providers/module.json"), 0755); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			source, raw := coreDeclarationSource(t)
			change(t, source, raw)
			got, err := ReadCoreManifest(source)
			if err == nil || !reflect.DeepEqual(got, manifest.Manifest{}) {
				t.Fatalf("invalid source accepted or partial declaration returned: %#v, %v", got, err)
			}
		})
	}
	if got, err := ReadCoreManifest(""); err == nil || !reflect.DeepEqual(got, manifest.Manifest{}) || !strings.Contains(err.Error(), "source directory") {
		t.Fatalf("missing source directory silently fell back: %#v, %v", got, err)
	}
}

func TestSourceDeclarationsRejectMetadataAndAncestorSymlinks(t *testing.T) {
	for _, relative := range []string{"go.mod", "providers/module.json", "providers"} {
		t.Run(relative, func(t *testing.T) {
			source, _ := coreDeclarationSource(t)
			file := filepath.Join(source, filepath.FromSlash(relative))
			outside := filepath.Join(t.TempDir(), "selected")
			if err := os.Rename(file, outside); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, file); err != nil {
				t.Fatal(err)
			}
			if _, err := ReadCoreManifest(source); err == nil {
				t.Fatalf("followed source metadata link %s", relative)
			}
		})
	}
	for _, nested := range []bool{false, true} {
		source, _ := coreDeclarationSource(t)
		alias := filepath.Join(t.TempDir(), "alias")
		if nested {
			if err := os.Symlink(filepath.Dir(source), alias); err != nil {
				t.Fatal(err)
			}
			alias = filepath.Join(alias, filepath.Base(source))
		} else if err := os.Symlink(source, alias); err != nil {
			t.Fatal(err)
		}
		if _, err := ReadCoreManifest(alias); err == nil {
			t.Fatal("followed a linked selected source or ancestor")
		}
	}
}

func TestSourceDeclarationsNeverBorrowHostOrCompiledCoreIdentity(t *testing.T) {
	source, raw := coreDeclarationSource(t)
	// A replacement directory with matching descriptor bytes but a different
	// effective go.mod cannot adopt the selected module's identity.
	writeCoreDeclarationFile(t, source, "go.mod", "module example.test/replacement\n")
	host := t.TempDir()
	writeCoreDeclarationFile(t, host, "go.mod", "module github.com/gorazana/core\n")
	writeCoreDeclarationFile(t, host, "core/providers/module.json", string(raw))
	t.Chdir(host)
	if _, err := ReadCoreManifest(source); err == nil {
		t.Fatal("host or descriptor identity hid a wrong replacement source")
	}
}

func coreDeclarationSource(t *testing.T) (string, []byte) {
	t.Helper()
	raw, err := os.ReadFile("testdata/schema2/core.json")
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "source")
	writeCoreDeclarationFile(t, root, "go.mod", "module github.com/gorazana/core\n\ngo 1.26\n")
	writeCoreDeclarationFile(t, root, "providers/module.json", string(raw))
	sums, err := os.ReadFile("../../../go.sum")
	if err != nil {
		t.Fatal(err)
	}
	writeCoreDeclarationFile(t, root, "go.sum", string(sums))
	return root, raw
}

func writeCoreDeclarationFile(t *testing.T, root, relative, contents string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}
