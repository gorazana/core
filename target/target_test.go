package target

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/foundation/configuration"
	"github.com/goravel/framework/support"
	"github.com/goravel/framework/support/path"
)

func init() {
	if err := Register(Definition{Name: "fixture", Modes: []Mode{Local, Client, RemoteDB, Synced}}); err != nil {
		panic(err)
	}
}

func testConfig(t *testing.T) config.Config {
	t.Helper()
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	return frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
}

func TestRegistryCopiesDefinitionsAndRejectsAmbiguity(t *testing.T) {
	r := NewRegistry()
	definition := Definition{Name: "desktop", Modes: []Mode{Local, Client}}
	if err := r.Register(definition); err != nil {
		t.Fatal(err)
	}
	definition.Modes[0] = "changed"
	got, ok := r.Lookup("desktop")
	if !ok || !reflect.DeepEqual(got.Modes, []Mode{Local, Client}) {
		t.Fatalf("registration changed through caller's slice: %+v", got)
	}
	got.Modes[0] = "changed-again"
	if err := r.Validate(Options{Name: "desktop", Mode: Local}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(Definition{Name: "desktop", Modes: []Mode{Synced}}); err == nil {
		t.Fatal("duplicate target accepted")
	}
	for _, definition := range []Definition{
		{Name: "web", Modes: []Mode{Local}},
		{Name: "../desktop", Modes: []Mode{Local}},
		{Name: "empty"},
		{Name: "duplicate", Modes: []Mode{Local, Local}},
		{Name: "bad-mode", Modes: []Mode{"untrusted mode"}},
	} {
		if err := r.Register(definition); err == nil {
			t.Fatalf("invalid declaration accepted: %+v", definition)
		}
	}
	for _, options := range []Options{
		{Name: "absent", Mode: Local},
		{Name: "desktop", Mode: RemoteDB},
		{Name: "desktop", Mode: Local, Paths: Paths{Storage: "relative"}},
		{Configure: func(config.Config) error { return nil }},
	} {
		if err := r.Validate(options); err == nil {
			t.Fatalf("invalid selection accepted: %+v", options)
		}
	}
}

func TestZeroOptionsKeepWebConfigurationAndPaths(t *testing.T) {
	cfg := testConfig(t)
	cfg.Add("http.default", "gin")
	cfg.Add("app.disabled_runners", []string{"user:disabled"})
	cfg.Add("session.files", "existing-sessions")
	pathsBefore := support.Config.Paths
	if err := (Options{}).ApplyPaths(configuration.NewPaths()); err != nil {
		t.Fatal(err)
	}
	if err := (Options{}).ApplyConfiguration(cfg); err != nil {
		t.Fatal(err)
	}
	if support.Config.Paths != pathsBefore || cfg.GetString("http.default") != "gin" ||
		cfg.GetString("session.files") != "existing-sessions" || cfg.GetString("target.name") != "" ||
		!reflect.DeepEqual(cfg.GetStringSlice("app.disabled_runners"), []string{"user:disabled"}) {
		t.Fatal("zero options changed web startup")
	}
}

func TestTargetPathsReachFrameworkAndPrecomputedConfiguration(t *testing.T) {
	cfg := testConfig(t)
	cfg.Add("http.default", "gin")
	cfg.Add("app.disabled_runners", []string{"user:disabled"})
	root := t.TempDir()
	options := Options{Name: "fixture", Mode: Local, Paths: Paths{
		Storage: filepath.Join(root, "storage"), Public: filepath.Join(root, "public"), Resources: filepath.Join(root, "resources"),
	}}
	before := support.Config.Paths
	t.Cleanup(func() { support.Config.Paths = before })
	if err := options.ApplyPaths(configuration.NewPaths()); err != nil {
		t.Fatal(err)
	}
	if err := options.ApplyConfiguration(cfg); err != nil {
		t.Fatal(err)
	}
	for actual, expected := range map[string]string{
		path.Storage("framework/sessions"):  filepath.Join(root, "storage/framework/sessions"),
		path.Public("build/manifest.json"):  filepath.Join(root, "public/build/manifest.json"),
		path.Resource("inertia/app.gohtml"): filepath.Join(root, "resources/inertia/app.gohtml"),
	} {
		if actual != expected {
			t.Errorf("framework path = %q, want %q", actual, expected)
		}
	}
	for key, expected := range map[string]string{
		"database.connections.sqlite.database": filepath.Join(root, "storage/database.sqlite"),
		"session.files":                        filepath.Join(root, "storage/framework/sessions"),
		"filesystems.disks.local.root":         filepath.Join(root, "storage/app"),
		"filesystems.disks.public.root":        filepath.Join(root, "storage/app/public"),
		"logging.channels.single.path":         filepath.Join(root, "storage/logs/goravel.log"),
		"logging.channels.daily.path":          filepath.Join(root, "storage/logs/goravel.log"),
		"inertia.vite.public_path":             filepath.Join(root, "public"),
		"inertia.vite.hot_file":                filepath.Join(root, "public/hot"),
		"inertia.root_view":                    filepath.Join(root, "resources/inertia/app.gohtml"),
		"target.name":                          "fixture", "target.mode": "local", "http.default": "gin",
	} {
		if actual := cfg.GetString(key); actual != expected {
			t.Errorf("%s = %q, want %q", key, actual, expected)
		}
	}
	if got := cfg.GetStringSlice("app.disabled_runners"); !reflect.DeepEqual(got, []string{"user:disabled", HTTPRunner}) {
		t.Fatalf("disabled runners = %v", got)
	}
}

func TestTargetModesAndExplicitConfiguration(t *testing.T) {
	for _, mode := range []Mode{Local, RemoteDB, Synced} {
		t.Run(string(mode), func(t *testing.T) {
			cfg := testConfig(t)
			options := Options{Name: "fixture", Mode: mode, Paths: Paths{Storage: t.TempDir()}, Configure: func(cfg config.Config) error {
				if cfg.GetString("database.connections.sqlite.database") == "" {
					t.Fatal("target callback ran before path defaults")
				}
				cfg.Add("database.default", "postgres")
				cfg.Add("session.files", "/explicit/sessions")
				cfg.Add("app.disabled_runners", []string{"other:disabled"})
				return nil
			}}
			if err := options.ApplyConfiguration(cfg); err != nil {
				t.Fatal(err)
			}
			if cfg.GetString("database.default") != "postgres" || cfg.GetString("session.files") != "/explicit/sessions" ||
				!reflect.DeepEqual(cfg.GetStringSlice("app.disabled_runners"), []string{"other:disabled", HTTPRunner}) {
				t.Fatal("target overrides or HTTP suppression lost")
			}
		})
	}
	callbackCalled := false
	client := Options{Name: "fixture", Mode: Client, Configure: func(config.Config) error { callbackCalled = true; return nil }}
	if err := client.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := client.ApplyConfiguration(testConfig(t)); err == nil || !strings.Contains(err.Error(), "must not create") || callbackCalled {
		t.Fatal("client configured a local backend")
	}
	want := errors.New("database settings unavailable")
	options := Options{Name: "fixture", Mode: Local, Configure: func(config.Config) error { return want }}
	if err := options.ApplyConfiguration(testConfig(t)); !errors.Is(err, want) {
		t.Fatalf("configuration error = %v", err)
	}
}
