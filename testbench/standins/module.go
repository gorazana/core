package standins

import (
	"encoding/json"
	"slices"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// Module builds a passive descriptor from explicit application inputs. The
// environment and disposable-bench ownership are checked during Configure.
func Module(c Config) module.Module {
	c.Capabilities = slices.Clone(c.Capabilities)
	c.Packages = slices.Clone(c.Packages)
	provider := &Provider{config: c, bench: NewBench(c.Packages)}
	d := manifest.Manifest{Schema: 2, Key: Key, Package: ImportPath, Version: "0.7.0", Core: "^0.9.0", Title: "Testbench stand-ins", Summary: "Disposable contract stand-ins"}
	// The security ports and the retained neutral ports are version 1.0.
	for _, name := range c.Capabilities {
		d.Provides = append(d.Provides, manifest.Capability{Capability: name, Version: manifest.APIVersion{Major: 1}})
	}
	encoded, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return module.New(encoded, provider)
}

type Provider struct {
	config Config
	bench  *Bench
}

func (p *Provider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: slices.Clone(p.config.Capabilities), Dependencies: []string{binding.Config, binding.Orm, binding.Schema}}
}

func (p *Provider) Configure(cfg config.Config) error {
	if err := p.config.Validate(); err != nil {
		return err
	}
	return benchEnvironment(cfg)
}

func (p *Provider) Register(app foundation.Application) {
	p.bench.mu.Lock()
	p.bench.app = app
	p.bench.mu.Unlock()
	for _, key := range p.config.Capabilities {
		value, ok := p.bench.binding(key)
		if !ok {
			value = WorkspaceTenants{}
		}
		app.Singleton(key, func(foundation.Application) (any, error) { return value, nil })
	}
}
func (*Provider) Boot(foundation.Application) {}
