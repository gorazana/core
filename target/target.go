// Package target configures an explicitly selected application entry point.
// Registering an available target never activates it or changes web startup.
package target

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sync"

	"github.com/goravel/framework/contracts/config"
)

type Mode string

const (
	Local    Mode = "local"
	Client   Mode = "client"
	RemoteDB Mode = "remote-db"
	Synced   Mode = "synced"
)

// Definition describes the modes an available target accepts. Registration
// belongs in the target package's initialization, never its Module method.
type Definition struct {
	Name  string
	Modes []Mode
}

// Registry is independent of application configuration. Its values are copied;
// neither registration nor lookup can mutate the caller's declarations.
type Registry struct {
	mu      sync.RWMutex
	targets map[string]Definition
}

func NewRegistry() *Registry { return &Registry{targets: make(map[string]Definition)} }

var identifier = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

func (r *Registry) Register(definition Definition) error {
	if !identifier.MatchString(definition.Name) || definition.Name == "web" {
		return fmt.Errorf("invalid target name %q", definition.Name)
	}
	if len(definition.Modes) == 0 {
		return fmt.Errorf("target %s must declare its supported modes", definition.Name)
	}
	seen := make(map[Mode]bool, len(definition.Modes))
	for _, mode := range definition.Modes {
		if !identifier.MatchString(string(mode)) || seen[mode] {
			return fmt.Errorf("target %s has invalid or repeated mode %q", definition.Name, mode)
		}
		seen[mode] = true
	}
	definition.Modes = slices.Clone(definition.Modes)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.targets == nil {
		r.targets = make(map[string]Definition)
	}
	if _, exists := r.targets[definition.Name]; exists {
		return fmt.Errorf("target %s is already registered", definition.Name)
	}
	r.targets[definition.Name] = definition
	return nil
}

func (r *Registry) Lookup(name string) (Definition, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	definition, exists := r.targets[name]
	definition.Modes = slices.Clone(definition.Modes)
	return definition, exists
}

var available = NewRegistry()

func Register(definition Definition) error  { return available.Register(definition) }
func Lookup(name string) (Definition, bool) { return available.Lookup(name) }

// Paths are absolute target-owned locations. Resources contains Core's
// inertia/app.gohtml; Public contains the built frontend. Storage contains
// mutable application data. Empty values retain the ordinary application path.
type Paths struct {
	Storage   string
	Public    string
	Resources string
}

// Options selects one registered target. Its zero value preserves web startup.
// Configure runs after path defaults are rebased and before SQLite preparation
// or module/provider configuration, so it can select SQLite or PostgreSQL.
// Native environment/key preparation must precede host config initializers.
type Options struct {
	Name      string
	Mode      Mode
	Paths     Paths
	Configure func(config.Config) error
}

func (o Options) IsWeb() bool {
	return o.Name == "" && o.Mode == "" && o.Paths == (Paths{}) && o.Configure == nil
}

func (o Options) Validate() error { return available.Validate(o) }

func (r *Registry) Validate(options Options) error {
	if options.IsWeb() {
		return nil
	}
	definition, exists := r.Lookup(options.Name)
	if !exists {
		return fmt.Errorf("target %q is not registered", options.Name)
	}
	if !slices.Contains(definition.Modes, options.Mode) {
		return fmt.Errorf("target %s does not support mode %q", options.Name, options.Mode)
	}
	for _, location := range []struct{ name, value string }{
		{"storage", options.Paths.Storage}, {"public", options.Paths.Public}, {"resources", options.Paths.Resources},
	} {
		if location.value != "" && !filepath.IsAbs(location.value) {
			return fmt.Errorf("target %s %s path must be absolute", options.Name, location.name)
		}
	}
	return nil
}
