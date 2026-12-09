package apppackages

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/profiles"
)

// Each checked-in profile must install all its exact pins in one transaction.
// Real companion releases are verified separately by the release workflow.
func TestPinnedProfileInstallation(t *testing.T) {
	files, err := filepath.Glob("../../profiles/*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("missing profiles", err)
	}
	for _, file := range files {
		name := strings.TrimSuffix(filepath.Base(file), ".json")
		t.Run(name, func(t *testing.T) {
			p, err := profiles.Load(name)
			if err != nil {
				t.Fatal(err)
			}
			f := newPackageFixture(t)
			core := f.selected[corePath]
			core.Version = p.Core
			f.selected[corePath] = core
			for _, spec := range p.Packages {
				path, version, _ := strings.Cut(spec, "@")
				key := filepath.Base(path)
				if path == defenderPath {
					key = "access"
				}
				deps := []string{}
				if path == tenancyPath {
					deps = []string{"access"}
				}
				f.source(path, key, "platform", deps...)
				pkg := f.available[path]
				pkg.Version = version
				f.available[path] = pkg
				m := testPackageManifest(key, "platform", deps...)
				m.Package = path
				m.Core = "^0.9"
				m.Version = strings.TrimPrefix(version, "v")
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(pkg.Dir, "module.json")
				if err = os.Chmod(target, 0644); err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(target, raw, 0644); err != nil {
					t.Fatal(err)
				}
			}
			if err := Add(f.options(), p.Packages); err != nil {
				t.Fatal(err)
			}
			lock := f.lock()
			if len(lock.Modules) != len(p.Packages) || f.migrations != 1 {
				t.Fatalf("installed %d modules with %d migrations", len(lock.Modules), f.migrations)
			}
			for _, spec := range p.Packages {
				path, version, _ := strings.Cut(spec, "@")
				key := filepath.Base(path)
				if path == defenderPath {
					key = "access"
				}
				if got := lock.Modules[key].Source.Ref; got != version {
					t.Errorf("%s locked %s; want %s", key, got, version)
				}
			}
		})
	}
}
