package facades

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	contractsconfig "github.com/goravel/framework/contracts/config"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
)

// The real container exercises its separate binding and instance caches without
// booting providers, reading a project environment file or opening a database.
type configTestApp struct {
	contractsfoundation.Application
	container *frameworkfoundation.Container
	config    contractsconfig.Config
}

func (a *configTestApp) MakeConfig() contractsconfig.Config { return a.config }
func (a *configTestApp) Make(key any) (any, error)          { return a.container.Make(key) }
func (a *configTestApp) Bindings() []any                    { return a.container.Bindings() }
func (a *configTestApp) Instance(key, value any)            { a.container.Instance(key, value) }
func (a *configTestApp) Fresh(keys ...any)                  { a.container.Fresh(keys...) }

func configTestValue(t *testing.T) contractsconfig.Config {
	t.Helper()
	t.Setenv("APP_KEY", "0123456789abcdef0123456789abcdef")
	return frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
}

func configTestApplication(t *testing.T) *configTestApp {
	t.Helper()
	app := &configTestApp{container: frameworkfoundation.NewContainer(), config: configTestValue(t)}
	previous := frameworkfoundation.App
	frameworkfoundation.App = app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	return app
}

func requireConfigWritePanic(t *testing.T, write func(), fragments ...string) {
	t.Helper()
	var failure any
	func() {
		defer func() { failure = recover() }()
		write()
	}()
	if failure == nil {
		t.Fatal("configuration write did not fail")
	}
	message := fmt.Sprint(failure)
	for _, fragment := range fragments {
		if !strings.Contains(message, fragment) {
			t.Fatalf("configuration error %q does not identify %q", message, fragment)
		}
	}
}

func TestConfigWritePolicyRejectsBeforeMutation(t *testing.T) {
	app := configTestApplication(t)
	app.config.Add("billing.enabled", false)
	GuardConfigWrites(func(owner, key string) (string, error) {
		if owner != "billing" && strings.HasPrefix(key, "billing.") {
			return "", fmt.Errorf("%s cannot write %s owned by billing", owner, key)
		}
		root, _, _ := strings.Cut(key, ".")
		return root, nil
	})

	requireConfigWritePanic(t, func() {
		ConfigFor("payroll").Add("billing.enabled", true)
	}, "payroll", "billing.enabled")
	if app.config.GetBool("billing.enabled") {
		t.Fatal("a rejected write reached the underlying config")
	}
	ConfigFor("billing").Add("billing.enabled", true)
	if !app.config.GetBool("billing.enabled") {
		t.Fatal("the owner could not write its configuration")
	}
}

func TestConfigWriteClaimsRejectAnotherOwner(t *testing.T) {
	app := configTestApplication(t)
	// Both writers may use this extension namespace; only its first owner may
	// update the profile. The canonical claim covers its child settings too.
	GuardConfigWrites(func(string, string) (string, error) {
		return "database.connections.shared", nil
	})
	ConfigFor("alpha").Add("database.connections.shared", map[string]any{"driver": "sqlite"})

	requireConfigWritePanic(t, func() {
		ConfigFor("beta").Add("database.connections.shared.driver", "postgres")
	}, "alpha", "beta", "database.connections.shared")
	if got := app.config.GetString("database.connections.shared.driver"); got != "sqlite" {
		t.Fatalf("a conflicting write changed the profile to %q", got)
	}
}

func TestConfigWriteClaimsProtectExistingFrameworkExtensions(t *testing.T) {
	for _, tc := range []struct {
		claim, key, original string
	}{
		{"database.connections.sqlite", "database.connections.sqlite.database", "original.sqlite"},
		{"database.connections.custom", "database.connections.custom.database", "custom.sqlite"},
		{"http.clients.default", "http.clients.default.timeout", "15s"},
	} {
		t.Run(tc.claim, func(t *testing.T) {
			app := configTestApplication(t)
			app.config.Add(tc.key, tc.original)
			GuardConfigWrites(func(string, string) (string, error) { return tc.claim, nil })
			requireConfigWritePanic(t, func() {
				ConfigFor("beta").Add(tc.key, "replacement")
			}, "beta", "core", tc.claim)
			if got := app.config.GetString(tc.key); got != tc.original {
				t.Fatalf("a module overwrote an existing framework extension: %q", got)
			}
			Config().Add(tc.key, "core updated")
			if got := app.config.GetString(tc.key); got != "core updated" {
				t.Fatalf("the core writer could not update its extension: %q", got)
			}
		})
	}
}

func TestConfigWritesCannotEraseAnotherOwnersChildClaim(t *testing.T) {
	app := configTestApplication(t)
	app.config.Add("database.default", "sqlite")
	GuardConfigWrites(func(_, key string) (string, error) {
		if key == "database.connections.alpha" || strings.HasPrefix(key, "database.connections.alpha.") {
			return "database.connections.alpha", nil
		}
		root, _, _ := strings.Cut(key, ".")
		return root, nil
	})
	owner := ConfigFor("alpha")
	owner.Add("database.connections.alpha", map[string]any{"driver": "sqlite"})
	for _, key := range []string{"database", "database.connections"} {
		requireConfigWritePanic(t, func() {
			Config().Add(key, map[string]any{})
		}, "core", "alpha", "database.connections.alpha")
		if got := app.config.GetString("database.connections.alpha.driver"); got != "sqlite" {
			t.Fatalf("writing %s erased the module profile: %q", key, got)
		}
	}
	Config().Add("database.default", "postgres")
	if got := app.config.GetString("database.default"); got != "postgres" {
		t.Fatalf("an unrelated framework setting was blocked: %q", got)
	}
	owner.Add("database.connections.alpha.driver", "postgres")
	if got := app.config.GetString("database.connections.alpha.driver"); got != "postgres" {
		t.Fatalf("the owner could not update its profile: %q", got)
	}
}

func TestConfigWritesCannotEraseChildClaimsThroughCaseAliases(t *testing.T) {
	for _, parent := range []string{"DATABASE", "Database.Connections"} {
		t.Run(parent, func(t *testing.T) {
			app := configTestApplication(t)
			GuardConfigWrites(func(_, key string) (string, error) {
				key = strings.ToLower(key)
				if key == "database.connections.alpha" || strings.HasPrefix(key, "database.connections.alpha.") {
					return "database.connections.alpha", nil
				}
				root, _, _ := strings.Cut(key, ".")
				return root, nil
			})
			owner := ConfigFor("alpha")
			owner.Add("database.connections.alpha", map[string]any{"driver": "sqlite"})
			requireConfigWritePanic(t, func() {
				Config().Add(parent, map[string]any{})
			}, "core", "alpha", "database.connections.alpha")
			if got := app.config.GetString("database.connections.alpha.driver"); got != "sqlite" {
				t.Fatalf("case-variant parent erased the module profile: %q", got)
			}
			Config().Add("DATABASE.DEFAULT", "sqlite")
			owner.Add("DATABASE.CONNECTIONS.ALPHA.driver", "postgres")
			if got := app.config.GetString("database.connections.alpha.driver"); got != "postgres" {
				t.Fatalf("the owner could not update its profile through a case alias: %q", got)
			}
		})
	}
}

func TestConfigCaseAliasesKeepTheExistingExtensionOwner(t *testing.T) {
	app := configTestApplication(t)
	GuardConfigWrites(func(_, key string) (string, error) {
		return strings.Join(strings.Split(strings.ToLower(key), ".")[:3], "."), nil
	})
	ConfigFor("alpha").Add("DATABASE.CONNECTIONS.Alpha", map[string]any{"driver": "sqlite"})
	for _, writer := range []string{"beta", "core"} {
		requireConfigWritePanic(t, func() {
			ConfigFor(writer).Add("database.connections.ALPHA.driver", "postgres")
		}, writer, "alpha", "database.connections.alpha")
	}
	if got := app.config.GetString("database.connections.alpha.driver"); got != "sqlite" {
		t.Fatalf("a case alias acquired another owner's extension: %q", got)
	}
}

func TestConfigViewsCapturedBeforeActivationBecomeGuarded(t *testing.T) {
	configTestApplication(t)
	coreView := Config()
	ownerView := ConfigFor("access")
	coreView.Add("access.registration_enabled", false)
	GuardConfigWrites(func(owner, key string) (string, error) {
		if strings.HasPrefix(key, "access.") && owner != "access" {
			return "", fmt.Errorf("%s cannot write %s owned by access", owner, key)
		}
		root, _, _ := strings.Cut(key, ".")
		return root, nil
	})

	requireConfigWritePanic(t, func() {
		coreView.Add("access.registration_enabled", true)
	}, "core", "access.registration_enabled")
	ownerView.Add("access.registration_enabled", true)
	if !coreView.GetBool("access.registration_enabled") {
		t.Fatal("the captured view stopped forwarding reads")
	}
	coreView.Add("app.name", "Synthetic product")
	if got := ownerView.GetString("app.name"); got != "Synthetic product" {
		t.Fatalf("framework configuration was not preserved: %q", got)
	}
}

func TestConfigWritesAllowSameOwnerReplayAndNilRestore(t *testing.T) {
	app := configTestApplication(t)
	GuardConfigWrites(func(string, string) (string, error) { return "access", nil })
	view := ConfigFor("access")
	previous := view.Get("access.optional")
	view.Add("access.optional", "enabled")
	view.Add("access.optional", "updated")
	view.Add("access.optional", previous)
	if got := app.config.Get("access.optional"); got != nil {
		t.Fatalf("restoring the previous nil value left %v", got)
	}
	view.Add("access.other", true)
	if !app.config.GetBool("access.other") {
		t.Fatal("the owner could not write another key in its claim")
	}
}

func TestConfigViewsStayWithTheirApplication(t *testing.T) {
	first := configTestApplication(t)
	GuardConfigWrites(func(string, string) (string, error) { return "shared", nil })
	firstView := ConfigFor("alpha")
	firstView.Add("shared.value", "first")

	second := configTestApplication(t)
	GuardConfigWrites(func(owner, _ string) (string, error) {
		if owner != "beta" {
			return "", fmt.Errorf("second application rejects %s", owner)
		}
		return "shared", nil
	})
	secondView := ConfigFor("beta")
	secondView.Add("shared.value", "second")
	// The global application now points at second. This view must still use
	// first's policy, claims and values.
	firstView.Add("shared.value", "first updated")
	if got := first.config.GetString("shared.value"); got != "first updated" {
		t.Fatalf("first application value = %q", got)
	}
	if got := second.config.GetString("shared.value"); got != "second" {
		t.Fatalf("the old view changed the second application to %q", got)
	}
}

func TestConfigRefreshKeepsClaimsForTheSameConfig(t *testing.T) {
	app := configTestApplication(t)
	policy := func(string, string) (string, error) { return "http.clients.shared", nil }
	GuardConfigWrites(policy)
	view := ConfigFor("alpha")
	view.Add("http.clients.shared", map[string]any{"timeout": 5})

	// Refresh clears non-config instance caches, then bootstrap activates
	// the next policy for the retained config. No providers need to run here.
	app.Fresh()
	GuardConfigWrites(policy)
	view.Add("http.clients.shared.timeout", 10)
	requireConfigWritePanic(t, func() {
		ConfigFor("beta").Add("http.clients.shared.timeout", 20)
	}, "alpha", "beta", "http.clients.shared")
	if got := app.config.GetInt("http.clients.shared.timeout"); got != 10 {
		t.Fatalf("refresh lost the original claim: timeout = %d", got)
	}
}

func TestConfigPolicyUpdateReachesCapturedViews(t *testing.T) {
	app := configTestApplication(t)
	GuardConfigWrites(func(string, string) (string, error) { return "alpha", nil })
	view := ConfigFor("alpha")
	view.Add("alpha.enabled", false)
	GuardConfigWrites(func(string, string) (string, error) {
		return "", errors.New("updated configuration policy")
	})
	requireConfigWritePanic(t, func() { view.Add("alpha.enabled", true) }, "updated configuration policy")
	if app.config.GetBool("alpha.enabled") {
		t.Fatal("a captured view bypassed the updated policy")
	}
}

func TestConfigReplacementGetsIndependentClaims(t *testing.T) {
	app := configTestApplication(t)
	policy := func(string, string) (string, error) { return "shared", nil }
	GuardConfigWrites(policy)
	originalConfig := app.config
	originalView := ConfigFor("alpha")
	originalView.Add("shared.value", "original")

	app.config = configTestValue(t)
	GuardConfigWrites(policy)
	ConfigFor("beta").Add("shared.value", "replacement")
	originalView.Add("shared.value", "original updated")
	if got := originalConfig.GetString("shared.value"); got != "original updated" {
		t.Fatalf("the captured original config changed to %q", got)
	}
	if got := app.config.GetString("shared.value"); got != "replacement" {
		t.Fatalf("the replacement config changed to %q", got)
	}
	requireConfigWritePanic(t, func() {
		ConfigFor("alpha").Add("shared.value", "wrong owner")
	}, "alpha", "beta", "shared")
}
