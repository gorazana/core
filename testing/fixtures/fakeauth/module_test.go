package fakeauth_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testdata/fakeauth"
)

type testConfig struct {
	config.Config
	environment string
}

func (c testConfig) GetString(key string, _ ...string) string {
	if key != "app.env" {
		panic("unexpected configuration: " + key)
	}
	return c.environment
}

// Embedded unused services panic if the fixture accidentally requests SQL,
// authentication, routing, or any other infrastructure during registration.
type testApplication struct {
	foundation.Application
	environment string
	bindings    map[string]func(foundation.Application) (any, error)
}

func (a *testApplication) MakeConfig() config.Config { return testConfig{environment: a.environment} }
func (a *testApplication) Singleton(key any, factory func(foundation.Application) (any, error)) {
	a.bindings[key.(string)] = factory
}

func TestProviderRefusesAccidentalProductionUseBeforeBinding(t *testing.T) {
	for _, tc := range []struct{ environment, flag string }{{"production", "1"}, {"local", "1"}, {"testing", ""}, {"testing", "true"}} {
		t.Run(tc.environment+"/"+tc.flag, func(t *testing.T) {
			t.Setenv(fakeauth.EnableEnv, tc.flag)
			app := &testApplication{environment: tc.environment, bindings: map[string]func(foundation.Application) (any, error){}}
			defer func() {
				if recover() == nil {
					t.Error("unsafe fixture composition accepted")
				}
				if len(app.bindings) != 0 {
					t.Error("guard ran after registration")
				}
			}()
			(&fakeauth.Provider{}).Register(app)
		})
	}
}

func TestProviderAndPortableManifestAgree(t *testing.T) {
	t.Setenv(fakeauth.EnableEnv, "1")
	module.Reset("fakeauth")
	t.Cleanup(func() { module.Reset("core") })
	descriptor := fakeauth.Module()
	module.Current().SetDescriptors([]module.Module{descriptor})
	provider := descriptor.Providers()[0].(*fakeauth.Provider)
	app := &testApplication{environment: "testing", bindings: map[string]func(foundation.Application) (any, error){}}
	provider.Register(app)
	provider.Boot(app)
	for _, key := range provider.Relationship().Bindings {
		service, err := app.bindings[key](app)
		if err != nil || service != provider.Fixture {
			t.Fatalf("binding %q: %T %v", key, service, err)
		}
		if key != fakeauth.FixtureBinding && key != contracts.WorkspaceActorsBinding && !contracts.IsSecurityBinding(key) {
			t.Fatalf("provider-specific identity contract: %q", key)
		}
	}
	if err := module.ValidateProviders(descriptor.Providers(), binding.Config); err != nil {
		t.Fatal(err)
	}
	snapshots, err := module.Current().Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	live, err := catalogue.BuildManifests(snapshots, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile("module.json")
	if err != nil {
		t.Fatal(err)
	}
	declared, err := catalogue.DecodeManifest(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 {
		t.Fatalf("expected one fixture manifest, got %d", len(live))
	}
	// Compare the wire contract: optional omitted slices legitimately decode
	// as nil while the exporter initializes them to empty arrays.
	actual, err := json.Marshal(live[0])
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(declared)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, expected) {
		t.Fatalf("manifest differs from provider:\n%s\nexpected:\n%s", actual, expected)
	}
	options := catalogue.ManifestCheckOptions{StarterVersion: "v0.4.0", CoreBindings: map[string]bool{binding.Config: true}}
	if diagnostics := catalogue.CheckManifests(live, options); len(diagnostics) != 0 {
		t.Fatalf("portable provider manifest: %+v", diagnostics)
	}
}
