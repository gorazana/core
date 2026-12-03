package appupgrade

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpgradeRefusesRedirectedGoFlagsBeforeAppWrite(t *testing.T) {
	for _, source := range []string{"environment", "saved preference"} {
		for _, flag := range []string{"-modfile=alternate.mod", "-overlay=alternate.json"} {
			t.Run(source+"/"+flag, func(t *testing.T) {
				f := setup(t)
				preference := filepath.Join(t.TempDir(), "goenv")
				t.Setenv("GOENV", preference)
				// The go command uses a non-empty process value in preference to GOENV.
				t.Setenv("GOFLAGS", "")
				if source == "environment" {
					t.Setenv("GOFLAGS", "-p=2 "+flag)
				} else {
					if err := os.WriteFile(preference, []byte("GOFLAGS=-p=2 "+flag+"\n"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				// This pre-existing operation lock must not be opened, overwritten or
				// removed. A lock error would mean flags were checked too late.
				put(t, f.root, ".gorazana-packages.lock", "other operation")
				mod := get(t, f.root, "go.mod")
				lock := get(t, f.root, "modules.lock.json")
				err := Run(context.Background(), Options{Root: f.root, To: f.target.version})
				if err == nil || !strings.Contains(err.Error(), strings.Split(flag, "=")[0]) || !strings.Contains(err.Error(), "remove that flag") {
					t.Fatalf("expected actionable GOFLAGS refusal, got %v", err)
				}
				if get(t, f.root, ".gorazana-packages.lock") != "other operation" || get(t, f.root, "go.mod") != mod || get(t, f.root, "modules.lock.json") != lock {
					t.Fatal("changed app before GOFLAGS refusal")
				}
			})
		}
	}
}

func TestUpgradePinsSafeGoFlagsForChildCommands(t *testing.T) {
	f := setup(t)
	preference := filepath.Join(t.TempDir(), "goenv")
	t.Setenv("GOENV", preference)
	t.Setenv("GOFLAGS", "")
	if err := os.WriteFile(preference, []byte("GOFLAGS=-p=2 -buildvcs=false\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env, err := readGoEnvironment(context.Background(), f.root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(preference, []byte("GOFLAGS=-modfile=changed.mod\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "env", "GOFLAGS")
	cmd.Dir = f.root
	env.child(cmd)
	out, err := cmd.Output()
	if err != nil || strings.TrimSpace(string(out)) != "-p=2 -buildvcs=false" {
		t.Fatalf("child flags = %q, %v", out, err)
	}
}

func TestMajorUpgradeRejectsDifferentCorePackageBeforeMutation(t *testing.T) {
	f := setup(t)
	f.target.version = "v2.0.0"
	f.target.path = modulePath(f.target.version)
	put(t, f.target.dir, "go.mod", "module "+f.target.path+"\n\ngo 1.26.11\nrequire "+framework+" v1.18.0\n")
	f.retainedCore = corePath + " " + f.previous.version
	lock := get(t, f.root, "modules.lock.json")
	resource := get(t, f.root, "core/resources/js/app.ts")
	err := f.invoke(t, f.target.version, false)
	if err == nil || !strings.Contains(err.Error(), "must declare") || !strings.Contains(err.Error(), corePath) {
		t.Fatalf("unexpected major upgrade result %v", err)
	}
	if get(t, f.root, "go.mod") != goMod(f.previous.version) || get(t, f.root, "modules.lock.json") != lock || get(t, f.root, "core/resources/js/app.ts") != resource {
		t.Fatal("mixed core majors committed source or metadata")
	}
	if _, err := os.Stat(filepath.Join(f.root, "go.sum")); !os.IsNotExist(err) {
		t.Fatal("upgrade did not restore original absent go.sum")
	}
	if len(f.commands) != 0 {
		t.Fatalf("continued beyond source identity verification: %v", f.commands)
	}
}

func TestDependencyVerificationRejectsTwoDirectCoreMajors(t *testing.T) {
	f := setup(t)
	target := release{path: corePath + "/v2", version: "v2.0.0"}
	put(t, f.root, "go.mod", goMod(target.version)+"\nrequire "+corePath+" "+f.previous.version+"\n")
	err := verifyDependencies(f.root, target, pins{framework, "v1.18.0", "1.26.11"})
	if err == nil || !strings.Contains(err.Error(), "update app-owned imports") || !strings.Contains(err.Error(), target.path) || !strings.Contains(err.Error(), f.previous.version) {
		t.Fatalf("mixed major dependency graph accepted: %v", err)
	}
}
