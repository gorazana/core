package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func doctorObservationFixture(t *testing.T) (string, catalogue.Lock) {
	t.Helper()
	t.Setenv("APP_ENV", "local")
	root := t.TempDir()
	lock := catalogue.Lock{Schema: 1, ModulePath: "example.test/product",
		Source: catalogue.LockSource{URL: "https://example.test/core", Ref: "fixture"},
		Modules: map[string]catalogue.LockedModule{"alpha": {Origin: "local", Observed: &catalogue.ObservedModule{
			Names: []string{"alpha.old"}, Migrations: catalogue.ScopedNames{Installation: []string{"z_parent", "a_child"}, Tenant: []string{}},
		}}}, Retired: map[string]catalogue.RetiredModule{}}
	writeDoctorObservationLock(t, root, lock)
	return root, lock
}

func writeDoctorObservationLock(t *testing.T, root string, lock catalogue.Lock) {
	t.Helper()
	raw, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorReportsObservationDriftWithoutChangingEvidence(t *testing.T) {
	for _, mode := range []string{"matching", "changed", "missing capture", "missing live", "extra live", "unavailable"} {
		t.Run(mode, func(t *testing.T) {
			root, lock := doctorObservationFixture(t)
			live := map[string]catalogue.Registrations{"alpha": {ObservedModule: *lock.Modules["alpha"].Observed}, "core": {}}
			want := "match"
			switch mode {
			case "changed":
				live["alpha"] = catalogue.Registrations{ObservedModule: catalogue.ObservedModule{Names: []string{"alpha.new"}, Migrations: catalogue.ScopedNames{Installation: []string{"a_child", "z_parent"}, Tenant: []string{"tenant_create"}}}}
				want = "alpha:"
			case "missing capture":
				entry := lock.Modules["alpha"]
				entry.Observed = nil
				lock.Modules["alpha"] = entry
				writeDoctorObservationLock(t, root, lock)
				want = "no recorded observation"
			case "missing live":
				delete(live, "alpha")
				want = "missing from the live registry"
			case "extra live":
				live["beta"] = catalogue.Registrations{}
				want = "beta: live module has no installed lock entry"
			case "unavailable":
				want = "unavailable"
			}
			before, _ := os.ReadFile(filepath.Join(root, "modules.lock.json"))
			calls := 0
			observe := func(ctx context.Context, directory string, runner func(*exec.Cmd) error) (map[string]catalogue.Registrations, error) {
				calls++
				if directory != root || runner != nil || ctx != t.Context() {
					t.Fatal("doctor changed observation scope or runner")
				}
				if mode == "unavailable" {
					return nil, errors.New("private-synthetic-configuration")
				}
				return live, nil
			}
			var out bytes.Buffer
			if err := reportObservedDrift(t.Context(), root, &out, observe); err != nil {
				t.Fatalf("report became a boot failure: %v", err)
			}
			if calls != 1 || !strings.Contains(out.String(), want) || strings.Contains(out.String(), "private-synthetic-configuration") || strings.Contains(out.String(), "core:") {
				t.Fatalf("incorrect or unsafe report: calls=%d, %s", calls, &out)
			}
			if mode == "changed" {
				for _, detail := range []string{"alpha.new", "alpha.old", "installation migrations", "scoped migrations", "z_parent", "a_child", "tenant_create"} {
					if !strings.Contains(out.String(), detail) {
						t.Errorf("drift report omitted %q: %s", detail, &out)
					}
				}
			}
			after, _ := os.ReadFile(filepath.Join(root, "modules.lock.json"))
			if !bytes.Equal(before, after) {
				t.Fatal("doctor rewrote its captured evidence")
			}
		})
	}
}

func TestDoctorObservesOnlyExplicitNonProductionEnvironment(t *testing.T) {
	for _, test := range []struct {
		name, process, file string
		unset, observe      bool
	}{
		{"local process", "local", "APP_ENV=production\n", false, true},
		{"production process", "production", "APP_ENV=local\n", false, false},
		{"empty process", "", "APP_ENV=local\n", false, false},
		{"local file", "", "APP_ENV=local\n", true, true},
		{"production file", "", "APP_ENV=production\n", true, false},
		{"default production", "", "", true, false},
		{"malformed file", "", "APP_ENV=\"private-unclosed-value\n", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, lock := doctorObservationFixture(t)
			t.Setenv("APP_ENV", test.process)
			if test.unset {
				if err := os.Unsetenv("APP_ENV"); err != nil {
					t.Fatal(err)
				}
			}
			if test.file != "" {
				if err := os.WriteFile(filepath.Join(root, ".env"), []byte(test.file), 0600); err != nil {
					t.Fatal(err)
				}
			}
			calls := 0
			observe := func(context.Context, string, func(*exec.Cmd) error) (map[string]catalogue.Registrations, error) {
				calls++
				return map[string]catalogue.Registrations{"alpha": {ObservedModule: *lock.Modules["alpha"].Observed}}, nil
			}
			var out bytes.Buffer
			if err := reportObservedDrift(t.Context(), root, &out, observe); err != nil || (calls == 1) != test.observe || strings.Contains(out.String(), "private-unclosed-value") {
				t.Fatalf("environment gate: calls=%d, err=%v, report=%s", calls, err, &out)
			}
		})
	}
}

func TestDoctorPreservesCancellationAndOutputErrors(t *testing.T) {
	root, _ := doctorObservationFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	observe := func(ctx context.Context, _ string, _ func(*exec.Cmd) error) (map[string]catalogue.Registrations, error) {
		return nil, ctx.Err()
	}
	if err := reportObservedDrift(ctx, root, &bytes.Buffer{}, observe); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation lost: %v", err)
	}
	failure := errors.New("synthetic output failure")
	t.Setenv("APP_ENV", "production")
	if err := reportObservedDrift(t.Context(), root, doctorFailedWriter{failure}, observe); !errors.Is(err, failure) {
		t.Fatalf("output failure lost: %v", err)
	}
}

type doctorFailedWriter struct{ err error }

func (w doctorFailedWriter) Write([]byte) (int, error) { return 0, w.err }
