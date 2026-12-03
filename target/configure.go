package target

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/foundation/configuration"

	"github.com/gorazana/core/module"
)

const HTTPRunner = "goravel:http"

// ApplyPaths composes target locations with the existing bootstrap paths.
// Call it in WithPaths, before any provider constructs its services.
func (o Options) ApplyPaths(registry *module.Registry, paths configuration.Paths) error {
	if err := o.Validate(registry); err != nil {
		return err
	}
	if o.Paths.Storage != "" {
		paths.Storage(filepath.Clean(o.Paths.Storage))
	}
	if o.Paths.Public != "" {
		paths.Public(filepath.Clean(o.Paths.Public))
	}
	if o.Paths.Resources != "" {
		paths.Resources(filepath.Clean(o.Paths.Resources))
	}
	return nil
}

// ApplyConfiguration runs before SQLite preparation, module configuration and
// provider construction. It updates values computed by host config init, then
// applies the target's explicit settings. Only the HTTP listener is disabled;
// existing disabled-runner settings and the HTTP router driver are preserved.
func (o Options) ApplyConfiguration(app foundation.Application) error {
	registry, err := module.Of(app)
	if err != nil {
		return fmt.Errorf("target configuration requires an application module registry: %w", err)
	}
	definition, mode, err := o.selectMode(registry)
	if err != nil {
		return err
	}
	if !slices.Contains(mode.Capabilities, Embedded) {
		return fmt.Errorf("target %s mode %q must not create the local application without app.embedded", o.Name, o.Mode)
	}
	cfg := app.MakeConfig()
	if cfg == nil {
		return fmt.Errorf("target configuration requires an application config")
	}
	if o.IsWeb() {
		publishSelection(app, registry, definition, mode)
		return nil
	}
	if storage := o.Paths.Storage; storage != "" {
		for key, parts := range map[string][]string{
			"database.connections.sqlite.database": {"database.sqlite"},
			"session.files":                        {"framework", "sessions"},
			"filesystems.disks.local.root":         {"app"},
			"filesystems.disks.public.root":        {"app", "public"},
			"logging.channels.single.path":         {"logs", "goravel.log"},
			"logging.channels.daily.path":          {"logs", "goravel.log"},
		} {
			cfg.Add(key, filepath.Join(append([]string{storage}, parts...)...))
		}
	}
	if public := o.Paths.Public; public != "" {
		cfg.Add("inertia.vite.public_path", filepath.Clean(public))
		cfg.Add("inertia.vite.hot_file", filepath.Join(public, "hot"))
	}
	if resources := o.Paths.Resources; resources != "" {
		cfg.Add("inertia.root_view", filepath.Join(resources, "inertia", "app.gohtml"))
	}
	if o.Configure != nil {
		if err := o.Configure(cfg); err != nil {
			return fmt.Errorf("configure target %s: %w", o.Name, err)
		}
	}
	cfg.Add("target.name", o.Name)
	cfg.Add("target.mode", o.Mode)
	disabled := slices.Clone(cfg.GetStringSlice("app.disabled_runners"))
	if !slices.Contains(disabled, HTTPRunner) {
		disabled = append(disabled, HTTPRunner)
	}
	cfg.Add("app.disabled_runners", disabled)
	publishSelection(app, registry, definition, mode)
	return nil
}
