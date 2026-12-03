package module_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

type selectionPanickingProvider struct {
	*selectionProvider
	callback string
	cause    error
}

func (p *selectionPanickingProvider) Relationship() binding.Relationship {
	if p.callback == "Relationship" {
		panic(p.cause)
	}
	return p.selectionProvider.Relationship()
}

func (p *selectionPanickingProvider) Integrates() []string {
	if p.callback == "Integrates" {
		panic(p.cause)
	}
	return nil
}

func (p *selectionPanickingProvider) Configure(cfg config.Config) error {
	if p.callback == "Configure" {
		panic(p.cause)
	}
	return p.selectionProvider.Configure(cfg)
}

func TestProviderSelectionPreservesCallbackPanicCauses(t *testing.T) {
	for _, callback := range []string{"Relationship", "Integrates", "Configure"} {
		t.Run(callback, func(t *testing.T) {
			cause := errors.New("private callback cause")
			provider := &selectionPanickingProvider{selectionProvider: &selectionProvider{name: "alpha"}, callback: callback, cause: cause}
			r := module.NewRegistry(selectionModule(t, "alpha", nil, nil, provider))
			_, cfg := selectionApp(t, r, map[string]any{})
			if len(r.Providers(cfg)) != 0 || !errors.Is(r.Err(), cause) || !errors.Is(r.Finalize(), cause) {
				t.Fatalf("callback cause was lost or provider returned: %v", r.Err())
			}
			if strings.Contains(r.Err().Error(), cause.Error()) {
				t.Fatal("callback cause exposed in public error")
			}
		})
	}
}

type selectionPanickingConfig struct {
	config.Config
	cause error
}

func (c selectionPanickingConfig) Get(string, ...any) any { panic(c.cause) }

func TestProviderSelectionPreservesConfigPanicCause(t *testing.T) {
	cause := errors.New("private config cause")
	r := module.NewRegistry(selectionModule(t, "alpha", nil, nil))
	if len(r.Providers(selectionPanickingConfig{cause: cause})) != 0 || !errors.Is(r.Err(), cause) || !errors.Is(r.Finalize(), cause) {
		t.Fatalf("config cause lost: %v", r.Err())
	}
	selectionProblem(t, r.Err(), "core.capability.selection", map[string]string{"reason": "bad_type"})
	if strings.Contains(r.Err().Error(), cause.Error()) {
		t.Fatal("config cause exposed in public error")
	}
}

type selectionPanickingModule struct {
	module.Module
	callback string
	cause    error
}

func (m selectionPanickingModule) Manifest() manifest.Manifest {
	if m.callback == "Manifest" {
		panic(m.cause)
	}
	return m.Module.Manifest()
}

func (m selectionPanickingModule) Providers() []foundation.ServiceProvider {
	if m.callback == "Providers" {
		panic(m.cause)
	}
	return m.Module.Providers()
}

func TestProviderSelectionPreservesModulePanicCauses(t *testing.T) {
	for _, callback := range []string{"Manifest", "Providers"} {
		t.Run(callback, func(t *testing.T) {
			cause := errors.New("private module cause")
			r := module.NewRegistry(selectionPanickingModule{Module: selectionModule(t, "alpha", nil, nil), callback: callback, cause: cause})
			if !errors.Is(r.Err(), cause) || !errors.Is(r.Finalize(), cause) {
				t.Fatalf("module cause lost: %v", r.Err())
			}
			if strings.Contains(r.Err().Error(), cause.Error()) {
				t.Fatal("module cause exposed in public error")
			}
		})
	}
}
