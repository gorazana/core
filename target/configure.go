package target

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/foundation/configuration"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

const HTTPRunner = "goravel:http"

// ApplyPaths composes target locations with the existing bootstrap paths.
// Call it in WithPaths, before any provider constructs its services.
func (o Options) ApplyPaths(registry *module.Registry, paths configuration.Paths) error {
	if _, _, err := o.selectMode(registry); err != nil {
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
// Validate must have accepted this options value's explicit registry first;
// bootstrap binds that registry later, in WithProviders.
func (o Options) ApplyConfiguration(app foundation.Application) error {
	registry := o.registry
	definition, mode, err := o.selectMode(registry)
	if err != nil {
		return err
	}
	if !slices.Contains(mode.Capabilities, Embedded) {
		return fmt.Errorf("target %s mode %q must not create the local application without app.embedded", o.Name, o.Mode)
	}
	if bound, err := module.Of(app); err == nil && bound != registry {
		return fmt.Errorf("target configuration registry differs from the application's bound registry")
	}
	cfg, err := applicationConfig(app)
	if err != nil {
		return err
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

func applicationConfig(app foundation.Application) (cfg config.Config, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			cfg = nil
			err = fmt.Errorf("target configuration requires an application config")
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("target configuration requires an application config: %w", errs.Wrap(cause, errs.KindOf(cause), errs.CodeOf(cause)))
			}
		}
	}()
	if nilConfigurationValue(app) {
		return nil, fmt.Errorf("target configuration requires an application")
	}
	cfg = app.MakeConfig()
	if nilConfigurationValue(cfg) {
		return nil, fmt.Errorf("target configuration requires an application config")
	}
	return cfg, nil
}

func nilConfigurationValue(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
