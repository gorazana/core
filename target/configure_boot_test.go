package target

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	framework "github.com/goravel/framework/foundation"
	"github.com/goravel/framework/foundation/configuration"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func unboundTargetApplication(cfg config.Config) *framework.Application {
	app := &framework.Application{Container: framework.NewContainer()}
	if cfg != nil {
		app.Instance(binding.Config, cfg)
	}
	return app
}

func TestTargetConfigurationPrecedesRegistryBinding(t *testing.T) {
	for _, test := range []struct {
		name    string
		options Options
		target  string
		mode    string
	}{
		{"default server", Options{}, "web", "server"},
		{"embedded target", Options{Name: "fixture", Mode: "local"}, "fixture", "local"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := testConfig(t)
			app := unboundTargetApplication(cfg)
			r := fixtureRegistry()
			options := test.options
			if err := options.Validate(r); err != nil {
				t.Fatal(err)
			}
			if err := options.ApplyConfiguration(app); err != nil {
				t.Fatalf("configuration before WithProviders: %v", err)
			}
			if _, err := module.Of(app); err == nil {
				t.Fatal("target configuration bound the module registry before WithProviders")
			}
			if definition, mode := Current(app); definition.Name != "" || mode.Name != "" || Has(app, Embedded) {
				t.Fatal("target capabilities were visible before their registry was bound")
			}
			module.Bind(app, r)
			for _, provider := range r.Providers(cfg) {
				provider.Register(app)
			}
			if err := r.Finalize(); err != nil {
				t.Fatal(err)
			}
			definition, mode := Current(app)
			if definition.Name != test.target || mode.Name != test.mode || !Has(app, Embedded) || !Has(app, Background) {
				t.Fatalf("explicit Bind did not expose the validated selection: %#v, %#v", definition, mode)
			}
		})
	}
}

func TestTargetConfigurationRequiresItsExplicitValidation(t *testing.T) {
	for _, name := range []string{"not validated", "paths only", "failed revalidation", "different bound registry"} {
		t.Run(name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.Add("target.name", "unchanged")
			r := fixtureRegistry()
			app := newTargetApplication(cfg, r)
			called := false
			options := Options{Name: "fixture", Mode: "local", Configure: func(config.Config) error { called = true; return nil }}
			switch name {
			case "paths only":
				if err := options.ApplyPaths(r, configuration.NewPaths()); err != nil {
					t.Fatal(err)
				}
			case "failed revalidation":
				if err := options.Validate(r); err != nil {
					t.Fatal(err)
				}
				if err := options.Validate(nil); err == nil {
					t.Fatal("nil registry was accepted")
				}
			case "different bound registry":
				if err := options.Validate(fixtureRegistry()); err != nil {
					t.Fatal(err)
				}
			}
			if err := options.ApplyConfiguration(app); err == nil || called || cfg.GetString("target.name") != "unchanged" {
				t.Fatalf("invalid setup applied configuration: %v, callback=%t", err, called)
			}
			if definition, mode := Current(app); definition.Name != "" || mode.Name != "" || Has(app, Embedded) {
				t.Fatal("invalid setup published a target selection")
			}
		})
	}
	var options *Options
	if err := options.Validate(fixtureRegistry()); err == nil {
		t.Fatal("nil options accepted a registry")
	}
}

type mutableTargetModule struct {
	module.Module
	metadata manifest.Manifest
}

func (m *mutableTargetModule) Manifest() manifest.Manifest { return m.metadata }

func TestTargetConfigurationRevalidatesSelectionAndManifest(t *testing.T) {
	for _, name := range []string{"changed mode", "changed path", "changed manifest"} {
		t.Run(name, func(t *testing.T) {
			descriptor := targetModule("fixture", fixtureModes)
			mutable := &mutableTargetModule{Module: descriptor, metadata: descriptor.Manifest()}
			r := module.NewRegistry(coreModule(), mutable)
			cfg := testConfig(t)
			cfg.Add("target.name", "unchanged")
			app := newTargetApplication(cfg, r)
			called := false
			options := validatedOptions(t, r, Options{Name: "fixture", Mode: "local", Configure: func(config.Config) error { called = true; return nil }})
			switch name {
			case "changed mode":
				options.Mode = "absent"
			case "changed path":
				options.Paths.Storage = "relative"
			case "changed manifest":
				mutable.metadata.Target.Modes[0].Capabilities = []string{"device"}
			}
			if err := options.ApplyConfiguration(app); err == nil || called || cfg.GetString("target.name") != "unchanged" || Has(app, Embedded) {
				t.Fatalf("stale validation allowed configuration: %v, callback=%t", err, called)
			}
		})
	}
	// A changed valid selection is resolved afresh rather than retaining the
	// mode that was selected during static validation.
	r := fixtureRegistry()
	app := newTargetApplication(testConfig(t), r)
	options := validatedOptions(t, r, Options{Name: "fixture", Mode: "local"})
	options.Mode = "remote-db"
	if err := options.ApplyConfiguration(app); err != nil || !Has(app, RemoteStore) || Has(app, LocalStore) {
		t.Fatalf("valid changed mode reused an earlier selection: %v", err)
	}
}

type nilTargetConfig struct{ config.Config }

type panickingConfigApplication struct {
	*targetApplication
	failure any
}

func (a *panickingConfigApplication) MakeConfig() config.Config { panic(a.failure) }

func TestTargetConfigurationRejectsUnavailableApplicationConfig(t *testing.T) {
	private := errors.New("private config factory failure")
	wrapped := fmt.Errorf("private factory wrapper: %w", errs.New(errs.Unavailable, "sample.unavailable", ""))
	var nilApp *targetApplication
	var nilConfig *nilTargetConfig
	for _, test := range []struct {
		name string
		app  foundation.Application
		want error
	}{
		{"nil application", nil, nil},
		{"typed nil application", nilApp, nil},
		{"missing binding", unboundTargetApplication(nil), nil},
		{"typed nil config", unboundTargetApplication(nilConfig), nil},
		{"error panic", &panickingConfigApplication{failure: private}, private},
		{"wrapped typed error panic", &panickingConfigApplication{failure: wrapped}, wrapped},
		{"value panic", &panickingConfigApplication{failure: "private value"}, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := fixtureRegistry()
			options := validatedOptions(t, r, Options{Name: "fixture", Mode: "local"})
			err := options.ApplyConfiguration(test.app)
			if err == nil || test.want != nil && !errors.Is(err, test.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("configuration failure was lost or exposed: %v", err)
			}
			if test.want != nil && errs.KindOf(err) != errs.KindOf(test.want) {
				t.Fatalf("configuration failure changed classification: %v", err)
			}
			if definition, mode := Current(test.app); definition.Name != "" || mode.Name != "" || Has(test.app, Embedded) {
				t.Fatal("unavailable configuration published target capabilities")
			}
		})
	}
	app := unboundTargetApplication(nil)
	app.Instance(binding.Config, "wrong type")
	options := validatedOptions(t, fixtureRegistry(), Options{Name: "fixture", Mode: "local"})
	if err := options.ApplyConfiguration(app); err == nil || Has(app, Embedded) {
		t.Fatal("wrong config binding was accepted")
	}
}

func TestTargetConfigurationFailureBeforeBindDoesNotPublishState(t *testing.T) {
	cfg := testConfig(t)
	app := unboundTargetApplication(cfg)
	r := fixtureRegistry()
	want := errors.New("configuration rejected before Bind")
	options := validatedOptions(t, r, Options{Name: "fixture", Mode: "local", Configure: func(config.Config) error { return want }})
	if err := options.ApplyConfiguration(app); !errors.Is(err, want) {
		t.Fatalf("configuration failure lost its cause: %v", err)
	}
	module.Bind(app, r)
	if definition, mode := Current(app); definition.Name != "" || mode.Name != "" || Has(app, Embedded) {
		t.Fatal("later Bind published a failed configuration's target selection")
	}
}
