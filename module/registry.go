package module

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"sync/atomic"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module/manifest"
)

// Registry owns one application's boot state. Providers and routing contribute
// serially during boot. Finalize publishes immutable state for concurrent reads;
// rejected runtime writes use a separate error chain and cannot change it.
type Registry struct {
	boot   *registryState
	frozen atomic.Pointer[registryState]
	late   atomic.Pointer[registryError]
}

type registryState struct {
	app             foundation.Application
	keys            []string
	modules         []Module
	byKey           map[string]Module
	manifests       map[string]manifest.Manifest
	providers       []providerDeclaration
	active          []bool
	providersCalled bool
	providerResult  []foundation.ServiceProvider
	selected        map[string]capabilityProvider
	order           map[string]int
	points          map[string]*pointValues
	problems        []error
	graph           []error
	err             error
	routes          map[string]ownedRoute
	named           map[string]NamedRoute
	captures        []*routeCapture
}

type pointValues struct {
	descriptor extension.Descriptor
	owner      string
	keys       map[string]string
	observed   map[string][]string
	items      []extension.Contribution
}

var moduleKey = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// NewRegistry validates static manifests without starting providers. The core
// owner is always first; supplied concrete Module values retain their interfaces.
func NewRegistry(modules ...Module) *Registry {
	s := &registryState{
		byKey: map[string]Module{}, manifests: map[string]manifest.Manifest{},
		order: map[string]int{"core": 0}, points: map[string]*pointValues{},
		routes: map[string]ownedRoute{}, named: map[string]NamedRoute{},
	}
	r := &Registry{boot: s}
	for i, m := range modules {
		if nilValue(m) {
			s.problems = append(s.problems, bootProblem("core.module.invalid_module", fmt.Sprintf("module[%d] is nil", i), nil))
			continue
		}
		metadata, providers, err := readModule(m)
		if err != nil {
			s.problems = append(s.problems, bootProblem("core.module.invalid_module", fmt.Sprintf("module[%d] cannot be read", i), err))
			continue
		}
		if d, ok := m.(*descriptor); ok && d.err != nil {
			s.problems = append(s.problems, bootProblem("core.module.invalid_manifest", fmt.Sprintf("module[%d] has an invalid manifest", i), d.err))
		} else if err := manifest.Validate(metadata); err != nil {
			s.problems = append(s.problems, bootProblem("core.module.invalid_manifest", fmt.Sprintf("module[%d] %q has an invalid manifest", i, metadata.Key), err))
		}
		for j, provider := range providers {
			if nilValue(provider) {
				s.problems = append(s.problems, bootProblem("core.module.invalid_provider", fmt.Sprintf("module %q provider[%d] is nil", metadata.Key, j), nil))
			}
		}
		if !moduleKey.MatchString(metadata.Key) {
			continue
		}
		if _, exists := s.byKey[metadata.Key]; exists {
			s.problems = append(s.problems, bootProblem("core.module.duplicate", fmt.Sprintf("duplicate module %q", metadata.Key), nil))
			continue
		}
		s.byKey[metadata.Key] = m
		s.manifests[metadata.Key] = copyManifest(metadata)
		s.keys = append(s.keys, metadata.Key)
		r.recordProviderDeclarations(metadata.Key, providers)
	}
	r.validateCoreVersions()
	// Static diagnostics and ordering are provisional until Providers reads the
	// application's selection. No Integrates or Configure method runs here.
	r.applyProviderPlan(r.planProviders(capabilitySelection{}, false))
	return r
}

func readModule(m Module) (metadata manifest.Manifest, providers []foundation.ServiceProvider, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "module descriptor panicked")
		}
	}()
	return m.Manifest(), m.Providers(), nil
}

func (r *Registry) state() *registryState {
	if r == nil {
		return nil
	}
	if frozen := r.frozen.Load(); frozen != nil {
		return frozen
	}
	return r.boot
}

// Modules returns a new slice in dependency order, retaining each Module value.
func (r *Registry) Modules() []Module {
	if s := r.state(); s != nil {
		return slices.Clone(s.modules)
	}
	return nil
}

// Module finds an installed module by its manifest key.
func (r *Registry) Module(key string) (Module, bool) {
	if s := r.state(); s != nil {
		m, ok := s.byKey[key]
		return m, ok
	}
	return nil, false
}

// Registrar scopes contributions to an owner. Unknown owners are recorded as
// boot errors when a point is submitted, including an empty submission.
func (r *Registry) Registrar(owner string) extension.Registrar {
	return registrar{registry: r, owner: owner}
}

// Contributions returns a new slice ordered by dependency, then registration.
// Items retain normal Go value-copy semantics.
func (r *Registry) Contributions(point string) []extension.Contribution {
	s := r.state()
	if s == nil || s.points[point] == nil {
		return nil
	}
	items := slices.Clone(s.points[point].items)
	if r.frozen.Load() == nil {
		orderContributions(items, s.order)
	}
	return items
}

func orderContributions(items []extension.Contribution, order map[string]int) {
	sort.SliceStable(items, func(i, j int) bool { return order[items[i].Owner] < order[items[j].Owner] })
}

// Err joins every boot problem and rejected runtime contribution. Reading it
// does not validate again or add diagnostics to registration state.
func (r *Registry) Err() error {
	if r == nil || r.boot == nil {
		return unavailable()
	}
	if s := r.frozen.Load(); s != nil {
		return r.errorWithLate(s.err)
	}
	return r.errorWithLate(errors.Join(errors.Join(r.boot.problems...), errors.Join(r.boot.graph...)))
}

// Finalize ends boot even when errors are present. Repeated calls return the
// same diagnostics; later contributions are rejected without modifying values.
func (r *Registry) Finalize() error {
	if r == nil || r.boot == nil {
		return unavailable()
	}
	if r.frozen.Load() != nil {
		return r.Err()
	}
	r.validateRegisteredBindings()
	r.finalizeRoutes()
	s := r.boot
	for _, point := range s.points {
		orderContributions(point.items, s.order)
	}
	s.err = errors.Join(errors.Join(s.problems...), errors.Join(s.graph...))
	r.frozen.Store(s)
	return r.Err()
}
