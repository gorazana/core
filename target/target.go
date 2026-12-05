package target

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// Capability describes a facility supplied by the selected target mode.
type Capability string

const (
	LocalStore  Capability = "store.local"
	RemoteStore Capability = "store.remote"
	Embedded    Capability = "app.embedded"
	Background  Capability = "background"
	Sync        Capability = "sync"
	Device      Capability = "device"
)

// Mode names a manifest-declared selection and the facilities it supplies.
type Mode struct {
	Name         string
	Capabilities []Capability
}

// Definition describes a target owned by its manifest's module key.
type Definition struct {
	Name  string
	Modes []Mode
}

// Paths are absolute target-owned locations. Resources contains Core's
// inertia/app.gohtml; Public contains the built frontend. Storage contains
// mutable application data. Empty values retain the ordinary application path.
type Paths struct {
	Storage   string
	Public    string
	Resources string
}

// Options selects a target and a named mode from the application's manifests.
// Its zero value preserves web startup. Configure runs after path defaults are
// rebased and before SQLite preparation or module/provider configuration.
// Native environment/key preparation must precede host config initializers.
// Call Validate on the options value before ApplyConfiguration, passing the
// registry that bootstrap will bind to the application in WithProviders.
type Options struct {
	Name      string
	Mode      string
	Paths     Paths
	Configure func(config.Config) error
	registry  *module.Registry
}

func (o Options) IsWeb() bool {
	return o.Name == "" && o.Mode == "" && o.Paths == (Paths{}) && o.Configure == nil
}

// Validate checks static target selection and paths before runtime setup and
// retains the explicit registry for application configuration before Bind. It
// does not consult provider-selection errors that configuration may resolve in
// Registry.Providers, and never starts providers or reads deployment config.
// Failed validation discards an earlier accepted registry.
func (o *Options) Validate(registry *module.Registry) error {
	if o == nil {
		return errs.New(errs.Invalid, "core.target.selection_invalid", "target selection requires options")
	}
	o.registry = nil
	if _, _, err := o.selectMode(registry); err != nil {
		return err
	}
	o.registry = registry
	return nil
}

func (o Options) selectMode(registry *module.Registry) (Definition, Mode, error) {
	if registry == nil {
		return Definition{}, Mode{}, errs.New(errs.Invalid, "core.target.selection_invalid", "target selection requires a module registry")
	}
	if o.IsWeb() {
		mode := Mode{Name: "server", Capabilities: []Capability{Embedded, Background}}
		return Definition{Name: "web", Modes: []Mode{mode}}, mode, nil
	}
	m, exists := registry.Module(o.Name)
	if !exists {
		return Definition{}, Mode{}, errs.New(errs.Invalid, "core.target.selection_invalid", fmt.Sprintf("target %q is not installed", o.Name))
	}
	metadata, err := readTargetManifest(m)
	if err != nil {
		return Definition{}, Mode{}, fmt.Errorf("read target %q: %w", o.Name, selectionFailure(err))
	}
	if err := manifest.Validate(metadata); err != nil {
		return Definition{}, Mode{}, fmt.Errorf("invalid target %q: %w", o.Name, selectionFailure(err))
	}
	if metadata.Key != o.Name || metadata.Kind != "target" || metadata.Target == nil || o.Name == "web" {
		return Definition{}, Mode{}, errs.New(errs.Invalid, "core.target.selection_invalid", fmt.Sprintf("module %q does not declare an available target", o.Name))
	}
	definition := Definition{Name: metadata.Key, Modes: make([]Mode, len(metadata.Target.Modes))}
	var selected Mode
	for i, declared := range metadata.Target.Modes {
		mode := Mode{Name: declared.Name, Capabilities: make([]Capability, len(declared.Capabilities))}
		for j, capability := range declared.Capabilities {
			mode.Capabilities[j] = Capability(capability)
		}
		definition.Modes[i] = mode
		if mode.Name == o.Mode {
			selected = mode
		}
	}
	if selected.Name == "" {
		return Definition{}, Mode{}, errs.New(errs.Invalid, "core.target.selection_invalid", fmt.Sprintf("target %s does not support mode %q", o.Name, o.Mode))
	}
	for _, location := range []struct{ name, value string }{
		{"storage", o.Paths.Storage}, {"public", o.Paths.Public}, {"resources", o.Paths.Resources},
	} {
		if location.value != "" && !filepath.IsAbs(location.value) {
			return Definition{}, Mode{}, errs.New(errs.Invalid, "core.target.selection_invalid", fmt.Sprintf("target %s %s path must be absolute", o.Name, location.name))
		}
	}
	return definition, selected, nil
}

func readTargetManifest(m module.Module) (metadata manifest.Manifest, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			metadata = manifest.Manifest{}
			var ok bool
			if err, ok = recovered.(error); !ok {
				err = errors.New("manifest could not be read")
			}
		}
	}()
	return m.Manifest(), nil
}

// Preserve structured provider failures and their complete private cause,
// including wrappers. Public diagnostics never copy a recovered error's text.
func selectionFailure(cause error) error {
	if cause == nil {
		return nil
	}
	failure := errs.Wrap(cause, errs.Invalid, "core.target.selection_invalid")
	var existing *errs.Error
	if errors.As(cause, &existing) && existing != nil {
		failure.Kind, failure.Code, failure.Message = existing.Kind, existing.Code, existing.Message
		failure.Params, failure.Fields = maps.Clone(existing.Params), slices.Clone(existing.Fields)
		failure.After = existing.After
	} else if errors.Is(cause, context.Canceled) || errors.Is(cause, context.DeadlineExceeded) {
		failure.Kind = errs.Timeout
	}
	return failure
}

const selectionBinding = "core.target"

type selectedTarget struct {
	registry   *module.Registry
	definition Definition
	mode       Mode
}

// Current returns independent copies of the target selected during application
// configuration. Missing, invalid or stale application state returns zero values.
// It never falls back to another application or to process-global registration.
func Current(app foundation.Application) (definition Definition, mode Mode) {
	defer func() {
		if recover() != nil {
			definition, mode = Definition{}, Mode{}
		}
	}()
	registry, err := module.Of(app)
	if err != nil {
		return Definition{}, Mode{}
	}
	value, err := app.Make(selectionBinding)
	if err != nil {
		return Definition{}, Mode{}
	}
	selected, ok := value.(*selectedTarget)
	if !ok || selected == nil || selected.registry != registry {
		return Definition{}, Mode{}
	}
	definition = selected.definition
	definition.Modes = slices.Clone(definition.Modes)
	for i := range definition.Modes {
		definition.Modes[i].Capabilities = slices.Clone(definition.Modes[i].Capabilities)
	}
	mode = selected.mode
	mode.Capabilities = slices.Clone(mode.Capabilities)
	return definition, mode
}

// Has reports a capability of this application's accepted target selection.
func Has(app foundation.Application, capability Capability) bool {
	_, mode := Current(app)
	return slices.Contains(mode.Capabilities, capability)
}

func publishSelection(app foundation.Application, registry *module.Registry, definition Definition, mode Mode) {
	app.Fresh(selectionBinding)
	app.Instance(selectionBinding, &selectedTarget{registry: registry, definition: definition, mode: mode})
}
