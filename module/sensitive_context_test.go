package module_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

type sensitiveAlphaKey struct{}
type sensitiveBetaKey int
type sensitiveNamedSlice []string
type sensitiveNamedPointer *sensitiveAlphaKey

type sensitiveProvider struct {
	*selectionProvider
	samples    []any
	calls      int
	panicValue any
}

func (p *sensitiveProvider) SensitiveContextKeys() []any {
	p.calls++
	if p.panicValue != nil {
		panic(p.panicValue)
	}
	return p.samples
}

type sensitiveIntegration struct {
	*sensitiveProvider
	needs []string
}

func (p *sensitiveIntegration) Integrates() []string { return p.needs }

type sensitiveConfig struct {
	config.Config
	writes  int
	panicAt string
	cause   error
}

func (c *sensitiveConfig) GetStringSlice(key string, defaults ...[]string) []string {
	if key == "logging.context.exclude" && c.panicAt == "read" {
		panic(c.cause)
	}
	return c.Config.GetStringSlice(key, defaults...)
}

func (c *sensitiveConfig) Add(key string, value any) {
	if key == "logging.context.exclude" {
		c.writes++
		if c.panicAt == "write" {
			panic(c.cause)
		}
	}
	c.Config.Add(key, value)
}

func sensitiveTypeName(value any) string {
	typ := reflect.TypeOf(value)
	return typ.PkgPath() + "." + typ.Name()
}

func TestSensitiveContextIsSelectedBeforeConfigureAndRegister(t *testing.T) {
	selectedAway := &sensitiveProvider{selectionProvider: &selectionProvider{bindings: []string{"sample.choice"}}, samples: []any{nil}}
	selected := &sensitiveProvider{selectionProvider: &selectionProvider{bindings: []string{"sample.choice"}}, samples: []any{sensitiveBetaKey(0), sensitiveAlphaKey{}, sensitiveBetaKey(1)}}
	optional := &sensitiveIntegration{sensitiveProvider: &sensitiveProvider{selectionProvider: &selectionProvider{dependencies: []string{"sample.absent"}}, samples: []any{nil}}, needs: []string{"sample.absent"}}
	app, cfg, registry := ownedConfigApp(t,
		ownedConfigModule(t, "core"),
		selectionModule(t, "alpha", map[string]string{"sample.choice": "1.0"}, nil, selectedAway),
		selectionModule(t, "beta", map[string]string{"sample.choice": "1.0"}, nil, selected),
		selectionModule(t, "optional", nil, []manifest.Requirement{selectionRequires("sample.absent", "^1", true)}, optional),
	)
	cfg.Add("core.capabilities", map[string]string{"sample.choice": "beta"})
	preset := []string{"z.application", sensitiveTypeName(sensitiveBetaKey(0)), "a.application", "z.application"}
	before := slices.Clone(preset)
	cfg.Add("logging.context.exclude", preset)
	want := []string{"a.application", "z.application", sensitiveTypeName(sensitiveAlphaKey{}), sensitiveTypeName(sensitiveBetaKey(0))}
	slices.Sort(want)
	tracking := &sensitiveConfig{Config: cfg}
	selected.configure = func(view config.Config) error {
		if tracking.writes != 1 || !slices.Equal(view.GetStringSlice("logging.context.exclude"), want) {
			t.Errorf("Configure ran before exclusions: %v, writes=%d", view.GetStringSlice("logging.context.exclude"), tracking.writes)
		}
		return nil
	}
	providers := registry.Providers(tracking)
	if len(providers) != 1 || providers[0] != selected || selectedAway.calls != 0 || optional.calls != 0 || selected.calls != 1 {
		t.Fatalf("wrong declarations/providers selected: %#v, calls=%d/%d/%d, err=%v", providers, selectedAway.calls, selected.calls, optional.calls, registry.Err())
	}
	if selected.registers != 0 || !slices.Equal(cfg.GetStringSlice("logging.context.exclude"), want) || !slices.Equal(preset, before) {
		t.Fatal("exclusions were late, incomplete or mutated the application's slice")
	}
	providers[0] = nil
	if again := registry.Providers(tracking); len(again) != 1 || again[0] != selected || tracking.writes != 1 || selected.calls != 1 || selected.configures != 1 {
		t.Fatal("second Providers call repeated a declaration/write/configuration")
	}
	selectionRun(t, app, registry, registry.Providers(tracking))
}

func TestSensitiveContextRejectsBadSamplesWithoutConfiguring(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"nil", nil}, {"predeclared string", "private value"}, {"predeclared int", 7},
		{"unnamed struct", struct{}{}}, {"unnamed pointer", &sensitiveAlphaKey{}},
		{"unnamed slice", []string{"private value"}}, {"named nil pointer", sensitiveNamedPointer(nil)},
		{"named nil slice", sensitiveNamedSlice(nil)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &sensitiveProvider{selectionProvider: &selectionProvider{}, samples: []any{tc.value}}
			_, cfg, registry := ownedConfigApp(t, ownedConfigModule(t, "core"), selectionModule(t, "alpha", nil, nil, provider))
			cfg.Add("logging.context.exclude", []string{"application.keep"})
			tracking := &sensitiveConfig{Config: cfg}
			if got := registry.Providers(tracking); len(got) != 0 || provider.configures != 0 || tracking.writes != 0 {
				t.Fatal("bad declaration reached configuration or provider execution")
			}
			selectionProblem(t, registry.Finalize(), "core.module.sensitive_key", map[string]string{"module": "alpha", "provider": fmt.Sprintf("%T", provider)})
			if !slices.Equal(cfg.GetStringSlice("logging.context.exclude"), []string{"application.keep"}) || strings.Contains(registry.Err().Error(), "private value") {
				t.Fatal("bad sample changed configuration or leaked its value")
			}
		})
	}
}

func TestSensitiveContextAggregatesSafeDeclarationErrors(t *testing.T) {
	cause := errors.New("private declaration detail")
	first := &sensitiveProvider{selectionProvider: &selectionProvider{}, samples: []any{nil, 1}}
	second := &sensitiveProvider{selectionProvider: &selectionProvider{}, panicValue: cause}
	_, cfg, registry := ownedConfigApp(t, ownedConfigModule(t, "core"), selectionModule(t, "alpha", nil, nil, first), selectionModule(t, "beta", nil, nil, second))
	if len(registry.Providers(cfg)) != 0 || !errors.Is(registry.Err(), cause) || first.configures+second.configures != 0 {
		t.Fatalf("declaration errors lost: %v", registry.Err())
	}
	var count int
	for _, problem := range selectionErrors(registry.Err()) {
		if problem.Code == "core.module.sensitive_key" {
			count++
		}
	}
	if count != 3 || strings.Contains(registry.Err().Error(), cause.Error()) || !errors.Is(registry.Finalize(), cause) {
		t.Fatalf("incomplete or unsafe declaration errors: %v", registry.Err())
	}
}

func TestSensitiveContextConfigFailuresPreserveCauses(t *testing.T) {
	for _, phase := range []string{"read", "write"} {
		t.Run(phase, func(t *testing.T) {
			cause := errors.New("private configuration detail")
			provider := &sensitiveProvider{selectionProvider: &selectionProvider{}, samples: []any{sensitiveAlphaKey{}}}
			_, cfg, registry := ownedConfigApp(t, ownedConfigModule(t, "core"), selectionModule(t, "alpha", nil, nil, provider))
			tracking := &sensitiveConfig{Config: cfg, panicAt: phase, cause: cause}
			if len(registry.Providers(tracking)) != 0 || provider.configures != 0 || !errors.Is(registry.Finalize(), cause) || !errs.Is(registry.Err(), "core.module.invalid_provider") {
				t.Fatalf("configuration failure escaped boot error boundary: %v", registry.Err())
			}
			if strings.Contains(registry.Err().Error(), cause.Error()) {
				t.Fatal("configuration failure exposed private detail")
			}
		})
	}
}

func TestSensitiveContextWithoutDeclarationsStillNormalizesOnce(t *testing.T) {
	_, cfg, registry := ownedConfigApp(t, ownedConfigModule(t, "core"))
	cfg.Add("logging.context.exclude", []string{"z", "a", "z"})
	tracking := &sensitiveConfig{Config: cfg}
	registry.Providers(tracking)
	registry.Providers(tracking)
	if tracking.writes != 1 || !slices.Equal(cfg.GetStringSlice("logging.context.exclude"), []string{"a", "z"}) || registry.Finalize() != nil {
		t.Fatalf("application-only exclusions were not normalized once: %v", registry.Err())
	}
}

func TestSensitiveContextInternalWriteDoesNotClaimConfiguration(t *testing.T) {
	provider := &selectionProvider{configure: func(cfg config.Config) error { cfg.Add("logging.level", "debug"); return nil }}
	_, cfg, registry := ownedConfigApp(t, ownedConfigModule(t, "core", provider))
	if len(registry.Providers(cfg)) != 1 || cfg.GetString("logging.level") != "debug" || registry.Finalize() != nil {
		t.Fatalf("registry exclusion write took an application claim: %v", registry.Err())
	}
}
