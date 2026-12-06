package fakeauth_test

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testdata/fakeauth"
	"github.com/gorazana/core/testing/fakes"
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

func (testConfig) UnmarshalKey(string, any) error { return nil }

// The real isolated container supplies only configuration and the fixture's
// declared services. SQL, authentication and routing remain unavailable.
func testApplication(t *testing.T, environment string) foundation.Application {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	app.Instance(binding.Config, testConfig{Config: frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")), environment: environment})
	return app
}

func testCoreModule() module.Module {
	return module.New([]byte(`{"schema":2,"key":"core","package":"` + manifest.CorePackage + `","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Isolated fixture composition"}`))
}

func TestProviderRefusesAccidentalProductionUseBeforeBinding(t *testing.T) {
	for _, tc := range []struct{ environment, flag string }{{"production", "1"}, {"local", "1"}, {"testing", ""}, {"testing", "true"}} {
		t.Run(tc.environment+"/"+tc.flag, func(t *testing.T) {
			t.Setenv(fakeauth.EnableEnv, tc.flag)
			app := testApplication(t, tc.environment)
			provider := &fakeauth.Provider{}
			defer func() {
				if recover() == nil {
					t.Error("unsafe fixture composition accepted")
				}
				if provider.Fixture != nil {
					t.Error("guard ran after fixture construction")
				}
				for _, key := range provider.Relationship().Bindings {
					if slices.Contains(app.Bindings(), any(key)) {
						t.Errorf("guard ran after registration of %s", key)
					}
				}
			}()
			provider.Register(app)
		})
	}
}

func TestProviderAndPortableManifestAgree(t *testing.T) {
	t.Setenv(fakeauth.EnableEnv, "1")
	descriptor := fakeauth.Module()
	app := testApplication(t, "testing")
	registry := module.NewRegistry(testCoreModule(), descriptor)
	module.Bind(app, registry)
	provider := descriptor.Providers()[0].(*fakeauth.Provider)
	selected := registry.Providers(app.MakeConfig())
	if len(selected) != 1 || selected[0] != provider {
		t.Fatalf("fixture provider was not selected: %v", registry.Err())
	}
	keys := provider.SensitiveContextKeys()
	if len(keys) != 1 {
		t.Fatalf("identity claim key was not declared sensitive: %v", keys)
	}
	keyType := reflect.TypeOf(keys[0])
	keyName := keyType.PkgPath() + "." + keyType.Name()
	if !slices.Contains(app.MakeConfig().GetStringSlice("logging.context.exclude"), keyName) {
		t.Fatal("identity exclusion was not configured before Register")
	}
	provider.Register(app)
	provider.Boot(app)
	for _, key := range provider.Relationship().Bindings {
		service, err := app.Make(key)
		var want any = provider.Fixture
		if key == "security.accounts" {
			want = provider.Fixture.Accounts()
		}
		if err != nil || service != want {
			t.Fatalf("binding %q: %T %v", key, service, err)
		}
		if key != fakeauth.FixtureBinding && key != contracts.WorkspaceActorsBinding && !strings.HasPrefix(key, "security.") {
			t.Fatalf("provider-specific identity contract: %q", key)
		}
	}
	if err := registry.Finalize(); err != nil {
		t.Fatalf("provider/manifest binding parity: %v", err)
	}
	encoded, err := os.ReadFile("module.json")
	if err != nil {
		t.Fatal(err)
	}
	declared, err := manifest.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	actual, err := json.Marshal(descriptor.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	expected, err := json.Marshal(declared)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(actual, expected) {
		t.Fatalf("manifest differs from descriptor:\n%s\nexpected:\n%s", actual, expected)
	}
	if len(declared.Provides) != len(provider.Relationship().Bindings) {
		t.Fatal("manifest omitted a fixture binding")
	}
	catalogues := i18n.Catalogues.ByOwner(registry, "fakeauth")
	if len(catalogues) != 1 || catalogues[0].Namespace != "fakeauth" {
		t.Fatalf("translation contribution: %#v", catalogues)
	}
	if _, err := fs.ReadFile(catalogues[0].Files, "en.json"); err != nil {
		t.Fatalf("fixture translations unavailable: %v", err)
	}
}
