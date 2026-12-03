package module

import (
	"bytes"
	"slices"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/module/manifest"
)

// Module is a package's manifest and the provider instances used throughout boot.
// A package may implement optional lifecycle interfaces on the same value.
type Module interface {
	Manifest() manifest.Manifest
	Providers() []foundation.ServiceProvider
}

// Configurer adjusts framework configuration before any provider Register runs.
type Configurer interface {
	Configure(cfg config.Config) error
}

// Integration runs only when every listed optional capability is bound by a
// provider that survives selection. Every name must be an optional requirement.
type Integration interface {
	Integrates() []string
}

type descriptor struct {
	manifest  manifest.Manifest
	providers []foundation.ServiceProvider
	err       error
}

// New decodes a package's manifest without running its providers. Invalid input
// is retained as a boot error; construction never panics for an invalid manifest.
func New(manifestJSON []byte, providers ...foundation.ServiceProvider) Module {
	m, err := manifest.Decode(bytes.NewReader(bytes.Clone(manifestJSON)))
	return &descriptor{manifest: m, providers: slices.Clone(providers), err: err}
}

func (d *descriptor) Manifest() manifest.Manifest {
	if d == nil {
		return manifest.Manifest{}
	}
	return copyManifest(d.manifest)
}

func (d *descriptor) Providers() []foundation.ServiceProvider {
	if d == nil {
		return nil
	}
	return slices.Clone(d.providers)
}

func copyManifest(m manifest.Manifest) manifest.Manifest {
	m.Provides = slices.Clone(m.Provides)
	m.Requires = slices.Clone(m.Requires)
	m.Conflicts = slices.Clone(m.Conflicts)
	m.Storage.Installation = slices.Clone(m.Storage.Installation)
	m.Storage.Scoped = slices.Clone(m.Storage.Scoped)
	m.Env = slices.Clone(m.Env)
	for i := range m.Env {
		m.Env[i].Default = bytes.Clone(m.Env[i].Default)
	}
	if m.UI.Special != nil {
		special := make(map[string][]string, len(m.UI.Special))
		for key, value := range m.UI.Special {
			special[key] = slices.Clone(value)
		}
		m.UI.Special = special
	}
	m.Sync.Events = slices.Clone(m.Sync.Events)
	m.Licences = slices.Clone(m.Licences)
	if m.Target != nil {
		target := *m.Target
		target.Files = slices.Clone(target.Files)
		target.Modes = slices.Clone(target.Modes)
		for i := range target.Modes {
			target.Modes[i].Capabilities = slices.Clone(target.Modes[i].Capabilities)
		}
		m.Target = &target
	}
	return m
}
