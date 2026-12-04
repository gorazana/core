package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
)

func TestObservedFactsKeepMigrationOrderAndMergeOnlyRegisteredNames(t *testing.T) {
	input := []module.Observation{
		{Module: "core", Points: map[string][]string{}},
		{Module: "alpha", Points: map[string][]string{
			"core.migrations": {"second", "first"}, "core.migrations.scoped": {"parent", "child"},
			"alpha.items": {"shared.name", "alpha.z"}, "alpha.other": {"alpha.a", "shared.name"},
		}},
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeObserved(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := ObservedModule{Names: []string{"alpha.a", "alpha.z", "shared.name"}, Migrations: ScopedNames{Installation: []string{"second", "first"}, Tenant: []string{"parent", "child"}}}
	if !reflect.DeepEqual(got["alpha"].ObservedModule, want) || !reflect.DeepEqual(got["core"].ObservedModule, ObservedModule{Names: []string{}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}}) {
		t.Fatalf("observations = %#v", got)
	}
}

func TestObservedRejectsAmbiguousChildFacts(t *testing.T) {
	for _, raw := range []string{
		"null", "[] []", "[{}]", `[{"Module":"alpha","Points":null}]`,
		`[{"module":"alpha","Points":{}}]`, `[{"Module":"alpha","Points":{},"Names":[]}]`,
		`[{"Module":"alpha","Points":{"a.b":[],"a.b":["other"]}}]`,
		`[{"Module":"alpha","Points":{"a.b":["one","one"]}}]`,
		`[{"Module":"alpha","Points":{}},{"Module":"alpha","Points":{}}]`,
		`[{"Module":"bad key","Points":{}}]`, `[{"Module":"alpha","Points":{"core.migrations":[" padded"]}}]`,
	} {
		if _, err := decodeObserved(strings.NewReader(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestObserveLiveRequiresIsolatedChildOutput(t *testing.T) {
	root := describeFixture(t, `[{"Module":"alpha","Points":{"alpha.features":["alpha.real"]}}]`, false)
	got, err := ObserveLive(t.Context(), root, nil)
	if err != nil || !reflect.DeepEqual(got["alpha"].Names, []string{"alpha.real"}) {
		t.Fatalf("capture = %#v, %v", got, err)
	}
	for _, failed := range []bool{false, true} {
		_, err := ObserveLive(t.Context(), describeFixture(t, "private-output", failed), nil)
		if err == nil || strings.Contains(err.Error(), "private-output") {
			t.Fatalf("child diagnostics = %v", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := ObserveLive(ctx, root, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled capture = %v", err)
	}
}

func TestObserveLivePinsTheOwningModuleAndToolchainBeforeRunner(t *testing.T) {
	root := t.TempDir()
	t.Setenv("GOWORK", filepath.Join(root, "foreign.work"))
	t.Setenv("GOTOOLCHAIN", "go99.0.0")
	t.Setenv("GOFLAGS", "-modfile=foreign.mod -toolexec=unconfigured-wrapper -overlay=foreign.json")
	_, err := ObserveLive(t.Context(), root, func(cmd *exec.Cmd) error {
		env := map[string]string{}
		for _, option := range cmd.Environ() {
			key, value, _ := strings.Cut(option, "=")
			env[key] = value
		}
		for key, want := range map[string]string{"GOWORK": "off", "GOTOOLCHAIN": "local", "GOFLAGS": "-mod=readonly", "GIT_TERMINAL_PROMPT": "0"} {
			if env[key] != want {
				t.Errorf("%s = %q, want %q", key, env[key], want)
			}
		}
		_, err := fmt.Fprint(cmd.Stdout, `[{"Module":"core","Points":{}}]`)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
