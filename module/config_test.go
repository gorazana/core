package module_test

import (
	"path/filepath"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func ownedConfigModule(t *testing.T, owner string, providers ...foundation.ServiceProvider) module.Module {
	t.Helper()
	m := selectionModule(t, owner, nil, nil, providers...)
	if owner == "core" {
		metadata := m.Manifest()
		metadata.Package, metadata.Version = "github.com/gorazana/core", "0.8.0"
		return &selectionDirectModule{metadata: metadata, providers: providers}
	}
	return m
}

func ownedConfigApp(t *testing.T, modules ...module.Module) (foundation.Application, config.Config, *module.Registry) {
	t.Helper()
	// Every nonempty test composition supplies Core metadata. A test may
	// provide its own Core provider to exercise Core's configuration rights.
	hasCore := false
	for _, installed := range modules {
		hasCore = hasCore || installed.Manifest().Key == "core"
	}
	if !hasCore {
		modules = append([]module.Module{ownedConfigModule(t, "core")}, modules...)
	}
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	app := fakes.App(t)
	app.Instance(binding.Config, cfg)
	r := module.NewRegistry(modules...)
	module.Bind(app, r)
	return app, cfg, r
}

func TestConfigurerWritesFollowOwnerRules(t *testing.T) {
	for _, tc := range []struct {
		name, owner, key string
		allowed          bool
	}{
		{"own root", "alpha", "alpha.enabled", true},
		{"own case alias", "alpha", "ALPHA.Enabled", true},
		{"core root", "core", "core.enabled", true},
		{"core framework", "core", "app.enabled", true},
		{"core arbitrary root", "core", "custom.enabled", true},
		{"core foreign module", "core", "beta.enabled", false},
		{"foreign module", "alpha", "beta.enabled", false},
		{"unowned root", "alpha", "custom.enabled", false},
		{"framework app", "alpha", "app.enabled", false},
		{"framework logging", "alpha", "logging.enabled", false},
		{"framework session", "alpha", "session.enabled", false},
		{"connection", "alpha", "database.connections.shared.driver", true},
		{"guard", "alpha", "auth.guards.shared.driver", true},
		{"authentication provider", "alpha", "auth.providers.shared.driver", true},
		{"authentication provider case alias", "alpha", "AUTH.Providers.Shared.driver", true},
		{"authentication default", "alpha", "auth.defaults.guard", true},
		{"authentication default case alias", "alpha", "AUTH.Defaults.Guard", true},
		{"own HTTP client", "alpha", "http.clients.alpha.timeout", true},
		{"foreign HTTP client", "alpha", "http.clients.beta.timeout", false},
		{"connection parent", "alpha", "database.connections", false},
		{"guard parent", "alpha", "auth.guards", false},
		{"authentication root", "alpha", "auth", false},
		{"authentication providers parent", "alpha", "auth.providers", false},
		{"authentication defaults parent", "alpha", "auth.defaults", false},
		{"unknown authentication category", "alpha", "auth.options.shared", false},
		{"empty authentication provider", "alpha", "auth.providers..driver", false},
		{"empty authentication default", "alpha", "auth.defaults.", false},
		{"client parent", "alpha", "http.clients", false},
		{"empty key", "core", "", false},
		{"empty first", "alpha", ".alpha", false},
		{"empty middle", "alpha", "database.connections..driver", false},
		{"empty last", "core", "app.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const private = "synthetic configuration credential"
			provider := &selectionProvider{configure: func(cfg config.Config) error { cfg.Add(tc.key, private); return nil }}
			_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, tc.owner, provider), ownedConfigModule(t, "beta"))
			got := r.Providers(cfg)
			if tc.allowed {
				if len(got) != 1 || r.Finalize() != nil || cfg.GetString(tc.key) != private {
					t.Fatalf("allowed write refused: %v", r.Err())
				}
			} else {
				if len(got) != 0 || cfg.Get(tc.key) != nil {
					t.Fatal("refused write reached config or returned a provider")
				}
				selectionProblem(t, r.Finalize(), "core.config.foreign_write", map[string]string{"module": tc.owner, "key": strings.ToLower(tc.key), "owner": "application"})
				if strings.Contains(r.Err().Error(), private) {
					t.Fatal("configuration value leaked in diagnostic")
				}
			}
		})
	}
}

func TestConfigurerClaimsKeepTheFirstProfileOwner(t *testing.T) {
	for _, prefix := range []string{"database.connections.shared", "auth.guards.shared", "auth.providers.shared"} {
		t.Run(prefix, func(t *testing.T) {
			first := &selectionProvider{configure: func(cfg config.Config) error {
				cfg.Add(strings.ToUpper(prefix), map[string]any{"driver": "first"})
				cfg.Add(prefix+".driver", "updated")
				return nil
			}}
			second := &selectionProvider{configure: func(cfg config.Config) error { cfg.Add(prefix+".driver", "foreign"); return nil }}
			_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, "alpha", first), ownedConfigModule(t, "beta", second))
			if len(r.Providers(cfg)) != 0 || cfg.GetString(prefix+".driver") != "updated" {
				t.Fatal("foreign writer replaced first claim")
			}
			selectionProblem(t, r.Finalize(), "core.config.foreign_write", map[string]string{"module": "beta", "key": prefix + ".driver", "owner": "alpha"})
		})
	}
}

func TestConfigurerDefaultKeepsTheFirstEntryOwner(t *testing.T) {
	first := &selectionProvider{configure: func(cfg config.Config) error {
		cfg.Add("AUTH.Defaults.Guard", "initial")
		cfg.Add("auth.defaults.guard", "updated")
		return nil
	}}
	second := &selectionProvider{configure: func(cfg config.Config) error {
		cfg.Add("auth.defaults.guard", "foreign")
		return nil
	}}
	_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, "alpha", first), ownedConfigModule(t, "beta", second))
	if len(r.Providers(cfg)) != 0 || cfg.GetString("auth.defaults.guard") != "updated" {
		t.Fatal("foreign writer replaced the authentication default")
	}
	selectionProblem(t, r.Finalize(), "core.config.foreign_write", map[string]string{
		"module": "beta", "key": "auth.defaults.guard", "owner": "alpha",
	})
}

func TestConfigurerCannotTakeApplicationValues(t *testing.T) {
	for _, tc := range []struct{ owner, key string }{
		{"alpha", "alpha.enabled"}, {"alpha", "database.connections.shared.driver"},
		{"alpha", "auth.guards.shared.driver"}, {"alpha", "http.clients.alpha.timeout"},
		{"alpha", "auth.providers.shared.driver"}, {"alpha", "auth.defaults.guard"},
		{"core", "app.name"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			provider := &selectionProvider{configure: func(cfg config.Config) error { cfg.Add(tc.key, "replacement"); return nil }}
			_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, tc.owner, provider))
			cfg.Add(tc.key, "application value")
			if len(r.Providers(cfg)) != 0 || cfg.GetString(tc.key) != "application value" {
				t.Fatal("application configuration was replaced")
			}
			selectionProblem(t, r.Finalize(), "core.config.foreign_write", map[string]string{"module": tc.owner, "key": tc.key, "owner": "application"})
		})
	}
}

func TestConfigurerClaimsProtectChildrenAndDisjointWrites(t *testing.T) {
	// Core is first in dependency order. Its Configurer retains the same owner
	// view for callbacks made later during this serial Configure phase.
	for _, parent := range []string{"DATABASE", "Database.Connections", "database.connections.alpha", "database.connections.alpha.driver"} {
		t.Run(parent, func(t *testing.T) {
			var core config.Config
			coreProvider := &selectionProvider{configure: func(cfg config.Config) error { core = cfg; return nil }}
			moduleProvider := &selectionProvider{configure: func(cfg config.Config) error {
				cfg.Add("database.connections.alpha", map[string]any{"driver": "sqlite"})
				core.Add(parent, map[string]any{"driver": "foreign"})
				core.Add("database.default", "sqlite")
				cfg.Add("database.connections.alpha.driver", "postgres")
				return nil
			}}
			_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, "alpha", moduleProvider), ownedConfigModule(t, "core", coreProvider))
			if len(r.Providers(cfg)) != 0 || cfg.GetString("database.connections.alpha.driver") != "postgres" || cfg.GetString("database.default") != "sqlite" {
				t.Fatalf("child ownership or disjoint write changed: %v", r.Err())
			}
			selectionProblem(t, r.Finalize(), "core.config.foreign_write", map[string]string{"module": "core", "key": strings.ToLower(parent), "owner": "alpha"})
		})
	}
}

func TestConfigurerClaimsSnapshotBeforeWritesAndRetainNilRestores(t *testing.T) {
	var observed string
	provider := &selectionProvider{configure: func(cfg config.Config) error {
		observed = cfg.GetString("app.name")
		previous := cfg.Get("alpha.optional")
		cfg.Add("alpha.optional", "first")
		cfg.Add("alpha.optional", "updated")
		cfg.Add("alpha.optional", previous)
		cfg.Add("alpha.other", true)
		return nil
	}}
	_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, "alpha", provider))
	cfg.Add("app.name", "application name")
	if len(r.Providers(cfg)) != 1 || r.Finalize() != nil {
		t.Fatal(r.Err())
	}
	if observed != "application name" || cfg.Get("alpha.optional") != nil || !cfg.GetBool("alpha.other") {
		t.Fatal("read forwarding, replay, or nil restoration changed")
	}
}

func TestConfigurerClaimsBelongToTheirRegistry(t *testing.T) {
	for _, owner := range []string{"alpha", "beta"} {
		t.Run(owner, func(t *testing.T) {
			provider := &selectionProvider{configure: func(cfg config.Config) error { cfg.Add("database.connections.shared.driver", owner); return nil }}
			_, cfg, r := ownedConfigApp(t, ownedConfigModule(t, owner, provider))
			if len(r.Providers(cfg)) != 1 || r.Finalize() != nil || cfg.GetString("database.connections.shared.driver") != owner {
				t.Fatal("another registry retained this application's claim")
			}
			if errs.Is(r.Err(), "core.config.foreign_write") {
				t.Fatal(r.Err())
			}
		})
	}
}
