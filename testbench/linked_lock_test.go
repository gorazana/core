package testbench

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	metadata "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/packagemanager"
)

func benchLinkedLockFixture(t *testing.T, app string) {
	t.Helper()
	module, err := modulePath(app)
	if err != nil {
		t.Fatal(err)
	}
	lock := metadata.Lock{Schema: metadata.LockSchemaVersion,
		Source: metadata.LockSource{URL: "https://example.test/core.git", Ref: "v0.8.0"}, ModulePath: module,
		Modules: map[string]metadata.LockedModule{}, Retired: map[string]metadata.RetiredModule{}}
	raw, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	put(t, app, "modules.lock.json", string(raw)+"\n")
}

func TestAddRecordsLinkedOwnershipBeforeGeneration(t *testing.T) {
	for _, group := range []string{"", "records"} {
		t.Run(group, func(t *testing.T) {
			app := benchApplicationFixture(t, "example.com/bench")
			checkout := benchSourceFixture(t, "notes", nil, nil)
			if group != "" {
				benchInstallFixture(t, app, checkout, group)
			}
			prepared := false
			if err := addPackages(app, []string{checkout}, benchExecutor(t, func(cmd *exec.Cmd) error {
				if slices.Equal(cmd.Args, packagemanager.Argv("npm", "run", "types")) {
					prepared = true
					lock, err := metadata.DecodeLock(strings.NewReader(get(t, app, "modules.lock.json")))
					if err != nil {
						t.Fatal(err)
					}
					entry := lock.Modules["notes"]
					if entry.Origin != "linked" || entry.Group != group || entry.From != checkout || entry.Version != "" || entry.Files != nil || entry.Source != (metadata.LockSource{}) {
						t.Fatalf("generation did not receive exact linked ownership: %#v", entry)
					}
					if target, err := filepath.EvalSymlinks(filepath.Join(app, "modules", group, "notes")); err != nil || target != checkout {
						t.Fatalf("recorded checkout was not linked before generation: %q, %v", target, err)
					}
				}
				return nil
			})); err != nil {
				t.Fatal(err)
			}
			if !prepared {
				t.Fatal("test did not reach module generation")
			}
			before := get(t, app, "modules.lock.json")
			if err := addPackages(app, []string{checkout}, benchExecutor(t, nil)); err != nil {
				t.Fatal(err)
			}
			if get(t, app, "modules.lock.json") != before {
				t.Fatal("repeating the same link rewrote ownership")
			}
		})
	}
}

func TestAddLinkedOwnershipRollbackRestoresBytesModeAndOldLink(t *testing.T) {
	for _, presentMap := range []bool{false, true} {
		for _, failure := range []string{"npm run types", "go build"} {
			t.Run(failure+"/map="+map[bool]string{false: "absent", true: "present"}[presentMap], func(t *testing.T) {
				app := benchApplicationFixture(t, "example.com/bench")
				old := benchSourceFixture(t, "notes", nil, nil)
				benchInstallFixture(t, app, old, "records")
				if err := addPackages(app, []string{old}, benchExecutor(t, nil)); err != nil {
					t.Fatal(err)
				}
				lockName := filepath.Join(app, "modules.lock.json")
				before := get(t, app, "modules.lock.json")
				if err := os.Chmod(lockName, 0o640); err != nil {
					t.Fatal(err)
				}
				lockInfo, err := os.Stat(lockName)
				if err != nil {
					t.Fatal(err)
				}
				mapName := "bootstrap/package_paths.generated.go"
				var mapMode os.FileMode
				if presentMap {
					put(t, app, mapName, "previous generated map\n")
					if err := os.Chmod(filepath.Join(app, mapName), 0o600); err != nil {
						t.Fatal(err)
					}
					info, err := os.Stat(filepath.Join(app, mapName))
					if err != nil {
						t.Fatal(err)
					}
					mapMode = info.Mode().Perm()
				}
				next := benchSourceFixture(t, "notes", nil, nil)
				want := strings.Fields(failure)
				if want[0] == "npm" {
					want = packagemanager.Argv(want[0], want[1:]...)
				}
				injected := false
				err = addPackages(app, []string{next}, benchExecutor(t, func(cmd *exec.Cmd) error {
					if len(cmd.Args) >= len(want) && slices.Equal(cmd.Args[:len(want)], want) {
						injected = true
						lock, err := metadata.DecodeLock(strings.NewReader(get(t, app, "modules.lock.json")))
						if err != nil || lock.Modules["notes"].From != next {
							t.Fatalf("failure did not follow proposed link ownership: %#v, %v", lock.Modules, err)
						}
						put(t, app, mapName, "proposed generated map\n")
						return errors.New("injected linked publication failure")
					}
					return nil
				}))
				if err == nil || !injected {
					t.Fatalf("expected the selected failure stage, got %v (injected=%t)", err, injected)
				}
				if got := get(t, app, "modules.lock.json"); got != before {
					t.Fatal("failed relink changed previous ownership bytes")
				}
				if info, err := os.Stat(lockName); err != nil || info.Mode().Perm() != lockInfo.Mode().Perm() {
					t.Fatalf("lock mode was not restored: %v, %v", info, err)
				}
				if target, err := filepath.EvalSymlinks(filepath.Join(app, "modules/records/notes")); err != nil || target != old {
					t.Fatalf("previous checkout link was not restored: %q, %v", target, err)
				}
				if presentMap {
					if get(t, app, mapName) != "previous generated map\n" {
						t.Fatal("previous generated map bytes were not restored")
					}
					if info, err := os.Stat(filepath.Join(app, mapName)); err != nil || info.Mode().Perm() != mapMode {
						t.Fatalf("generated map mode was not restored: %v, %v", info, err)
					}
				} else if _, err := os.Lstat(filepath.Join(app, mapName)); !os.IsNotExist(err) {
					t.Fatalf("rollback did not restore map absence: %v", err)
				}
			})
		}
	}
}

func TestAddNewLinkedOwnershipRollbackRestoresAbsence(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	checkout := benchSourceFixture(t, "notes", nil, nil)
	before := get(t, app, "modules.lock.json")
	err := addPackages(app, []string{checkout}, benchExecutor(t, func(cmd *exec.Cmd) error {
		if slices.Equal(cmd.Args, packagemanager.Argv("npm", "run", "types")) {
			lock, err := metadata.DecodeLock(strings.NewReader(get(t, app, "modules.lock.json")))
			if err != nil || lock.Modules["notes"].From != checkout {
				t.Fatalf("failure did not follow new linked ownership: %#v, %v", lock.Modules, err)
			}
			put(t, app, "bootstrap/package_paths.generated.go", "proposed generated map\n")
			return errors.New("injected new linked publication failure")
		}
		return nil
	}))
	if err == nil {
		t.Fatal("injected failure was swallowed")
	}
	if get(t, app, "modules.lock.json") != before {
		t.Fatal("failed new link left an ownership record")
	}
	for _, name := range []string{"modules/notes", "modules", "bootstrap/package_paths.generated.go"} {
		if _, err := os.Lstat(filepath.Join(app, name)); !os.IsNotExist(err) {
			t.Fatalf("rollback did not restore absence of %s: %v", name, err)
		}
	}
}

func TestAddRejectsAbsentOrInvalidOwnershipLockBeforeChanges(t *testing.T) {
	for _, kind := range []string{"absent", "invalid", "different application", "linked file"} {
		t.Run(kind, func(t *testing.T) {
			app := benchApplicationFixture(t, "example.com/bench")
			checkout := benchSourceFixture(t, "notes", nil, nil)
			name := filepath.Join(app, "modules.lock.json")
			switch kind {
			case "absent":
				if err := os.Remove(name); err != nil {
					t.Fatal(err)
				}
			case "invalid":
				put(t, app, "modules.lock.json", "{}")
			case "different application":
				put(t, app, "modules.lock.json", strings.Replace(get(t, app, "modules.lock.json"), "example.com/bench", "example.com/other", 1))
			case "linked file":
				outside := filepath.Join(t.TempDir(), "lock.json")
				if err := os.Rename(name, outside); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, name); err != nil {
					t.Fatal(err)
				}
			}
			err := addPackages(app, []string{checkout}, func(*exec.Cmd) error {
				t.Fatal("invalid ownership ran a child command")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), "modules.lock.json") {
				t.Fatalf("missing ownership diagnostic: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(app, "modules/notes")); !os.IsNotExist(err) {
				t.Fatalf("invalid ownership created a checkout link: %v", err)
			}
		})
	}
}
