// Package uihttp adapts the neutral UI contract to Core's startup registry,
// Gate, trusted request context, HTTP, and Inertia. UI controls describe the
// response; business handlers still authorize every read and write themselves.
package uihttp

import (
	"context"
	"fmt"
	"sync/atomic"

	contractshttp "github.com/goravel/framework/contracts/http"
	inertiacontracts "github.com/goravel/inertia/contracts"
	inertiafacades "github.com/goravel/inertia/facades"
	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

const SchemaPath = "/__gorazana/ui/schema/{page}"
const SchemaRoute = "core.ui.schema"
const InertiaProp = "ui"

// PublicEndpoint is an exact registered endpoint. A policy for a login read
// cannot authorize a submit action or a different described page.
type PublicEndpoint struct {
	Page   ui.PageID
	Route  ui.RouteName
	Method string
}

type PublicPolicy struct {
	ID        ui.PublicPolicyID
	Page      ui.PageID
	Route     ui.RouteName
	Method    string
	Authorize func(contractshttp.Context, PublicEndpoint) (bool, error)
}

// Configuration selects trusted kit contracts and the matching generated
// client manifest. Neither modules nor request parameters select arbitrary
// client types. There is no implicit fallback kit.
type Configuration struct {
	KitID          string
	BuildID        string
	Types          []ui.TypeDefinition
	ClientManifest ui.Manifest
	PublicPolicies []PublicPolicy
	// Component is the selected kit's Inertia entry point, not a module page.
	// Phase 1 defines the transport; installing the renderer is a later phase.
	Component string
}

type runtimeAccess struct {
	enabled  func(context.Context, string) bool
	allows   func(contractshttp.Context, string) bool
	identity func(context.Context) (uint, error)
}

type compiledApplication struct {
	registry *ui.Registry
	routes   map[ui.RouteName]module.NamedRoute
}

// Adapter publishes one complete immutable compilation. Failed subsequent
// compilations leave the last valid snapshot intact. Configure and Compile
// are boot operations; callers never mutate the published registry.
type Adapter struct {
	config   Configuration
	policies map[ui.PublicPolicyID]PublicPolicy
	compiled atomic.Pointer[compiledApplication]
	access   runtimeAccess
	inertia  func() inertiaRenderer
	page     func(contractshttp.Context, string, any, *corehttp.Frame, ...corehttp.PageOptions) contractshttp.Response
}

// Keep the interface narrow enough to exercise the real Inertia manager in
// protocol tests while production always uses the installed Inertia facade.
type inertiaRenderer interface {
	Always(contractshttp.Context, string, func() any)
	Render(contractshttp.Context, string, map[string]any) contractshttp.Response
	EncryptHistory(contractshttp.Context)
	ClearHistory(contractshttp.Context)
}

func New(config Configuration) (*Adapter, error) {
	config.Types = append([]ui.TypeDefinition(nil), config.Types...)
	config.PublicPolicies = append([]PublicPolicy(nil), config.PublicPolicies...)
	a := &Adapter{
		config: config, policies: map[ui.PublicPolicyID]PublicPolicy{},
		access: runtimeAccess{
			enabled: module.Enabled,
			allows: func(ctx contractshttp.Context, permission string) bool {
				return facades.Gate(ctx).Allows(permission, nil)
			},
			identity: corehttp.UserID,
		},
		inertia: func() inertiaRenderer { return inertiafacades.Inertia() },
		page:    corehttp.Page,
	}
	for _, policy := range config.PublicPolicies {
		if policy.ID == "" || policy.Page == "" || policy.Route == "" || policy.Method == "" || policy.Authorize == nil {
			return nil, fmt.Errorf("public UI policy needs its name, exact page/route/method, and evaluator")
		}
		if _, duplicate := a.policies[policy.ID]; duplicate {
			return nil, fmt.Errorf("duplicate public UI policy %q", policy.ID)
		}
		a.policies[policy.ID] = policy
	}
	return a, nil
}

// Compile consumes actual registered routes and permissions after module
// finalization. An application cannot supply a fictional route/policy table.
func (a *Adapter) Compile(modules *module.Registry) error {
	if modules == nil {
		return fmt.Errorf("UI compilation requires a module registry")
	}
	inputs, err := modules.UIInputs()
	if err != nil {
		return err
	}
	spec := ui.Application{
		KitID: a.config.KitID, BuildID: a.config.BuildID,
		Types: a.config.Types, ClientManifest: a.config.ClientManifest,
		Modules: inputs.Modules, Routes: inputs.Routes, Permissions: inputs.Permissions,
	}
	routes := map[ui.RouteName]module.NamedRoute{}
	for _, named := range modules.NamedRoutes() {
		routes[ui.RouteName(named.Name)] = named
	}
	for _, policy := range a.config.PublicPolicies {
		named, ok := routes[policy.Route]
		if !ok || named.Method != policy.Method {
			return fmt.Errorf("public UI policy %s does not match registered endpoint %s %s", policy.ID, policy.Method, policy.Route)
		}
		spec.PublicPolicies = append(spec.PublicPolicies, ui.PublicPolicyDefinition{
			ID: policy.ID, Pages: []ui.PageID{policy.Page}, Routes: []ui.RouteName{policy.Route},
		})
	}
	registry, err := ui.Compile(spec)
	if err != nil {
		return err
	}
	a.compiled.Store(&compiledApplication{registry: registry, routes: routes})
	return nil
}

func (a *Adapter) Registry() *ui.Registry {
	if a == nil {
		return nil
	}
	if snapshot := a.compiled.Load(); snapshot != nil {
		return snapshot.registry
	}
	return nil
}

var configured atomic.Pointer[Adapter]

// Reset belongs beside module.Reset in the pre-provider configure callback.
func Reset() { configured.Store(nil) }

// Configure is explicit application/kit setup, before module.RegisterRoutes.
// The schema endpoint uses the normal tenancy, session and security pipeline.
func Configure(config Configuration) error {
	a, err := New(config)
	if err != nil {
		return err
	}
	if !configured.CompareAndSwap(nil, a) {
		return fmt.Errorf("UI kit is already configured")
	}
	module.Routes("core", func() {
		facades.Route().Get(SchemaPath, a.SchemaHandler).Name(SchemaRoute)
	})
	return nil
}

func Current() *Adapter { return configured.Load() }

// Finalize follows module.Finalize, so actual routes and Gate permissions are
// complete. Existing applications without described pages remain unchanged.
func Finalize() error {
	inputs, err := module.Current().UIInputs()
	if err != nil {
		return err
	}
	a := Current()
	if a == nil {
		if len(inputs.Modules) == 0 {
			return nil
		}
		return fmt.Errorf("described UI modules require uihttp.Configure with a selected kit and client manifest")
	}
	return a.Compile(module.Current())
}

var _ inertiaRenderer = (inertiacontracts.Inertia)(nil)
