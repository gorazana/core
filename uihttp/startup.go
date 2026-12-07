// Package uihttp adapts the neutral UI contract to Core's startup registry,
// Gate, trusted request context, HTTP, and Inertia. UI controls describe the
// response; business handlers still authorize every read and write themselves.
package uihttp

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"sync/atomic"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	inertiacontracts "github.com/goravel/inertia/contracts"
	inertiafacades "github.com/goravel/inertia/facades"
	"github.com/gorazana/core/contracts/security"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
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
	identity func(context.Context) error
}

type compiledApplication struct {
	registry *ui.Registry
	routes   map[ui.RouteName]module.NamedRoute
}

// Adapter publishes one complete immutable compilation. Failed subsequent
// compilations leave the last valid snapshot intact. Configure and Compile
// are boot operations; callers never mutate the published registry.
type Adapter struct {
	app      foundation.Application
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

func New(app foundation.Application, config Configuration) (*Adapter, error) {
	if nilValue(app) {
		return nil, unavailable(nil)
	}
	config.Types = append([]ui.TypeDefinition(nil), config.Types...)
	config.PublicPolicies = append([]PublicPolicy(nil), config.PublicPolicies...)
	a := &Adapter{
		app: app, config: config, policies: map[ui.PublicPolicyID]PublicPolicy{},
		access: runtimeAccess{
			enabled: func(ctx context.Context, key string) bool {
				modules, err := module.Of(app)
				return err == nil && modules.Enabled(ctx, key)
			},
			allows: func(ctx contractshttp.Context, permission string) (allowed bool) {
				defer func() {
					if recover() != nil {
						corehttp.MarkUnavailable(ctx, unavailable(nil))
						allowed = false
					}
				}()
				gate := app.MakeGate()
				if nilValue(gate) {
					corehttp.MarkUnavailable(ctx, unavailable(nil))
					return false
				}
				return gate.WithContext(ctx).Allows(permission, nil)
			},
			identity: signedIn,
		},
		inertia: func() inertiaRenderer { return inertiafacades.Inertia() },
		page:    corehttp.Page,
	}
	for _, policy := range config.PublicPolicies {
		if policy.ID == "" || policy.Page == "" || policy.Route == "" || policy.Method == "" || policy.Authorize == nil {
			return nil, invalidConfiguration(fmt.Errorf("public UI policy needs its name, exact page/route/method, and evaluator"))
		}
		if _, duplicate := a.policies[policy.ID]; duplicate {
			return nil, invalidConfiguration(fmt.Errorf("duplicate public UI policy %q", policy.ID))
		}
		a.policies[policy.ID] = policy
	}
	return a, nil
}

// Compile consumes actual registered routes and permissions after module
// finalization. An application cannot supply a fictional route/policy table.
func (a *Adapter) Compile() error {
	if a == nil || nilValue(a.app) {
		return unavailable(nil)
	}
	modules, err := module.Of(a.app)
	if err != nil {
		return err
	}
	namedRoutes, err := modules.NamedRoutes()
	if err != nil {
		return err
	}
	spec := ui.Application{
		KitID: a.config.KitID, BuildID: a.config.BuildID,
		Types: a.config.Types, ClientManifest: a.config.ClientManifest,
		Modules: ui.Pages.All(modules),
	}
	exposed := map[string]bool{}
	for _, key := range ui.RouteKeys.All(modules) {
		exposed[key.Route] = true
	}
	routes := map[ui.RouteName]module.NamedRoute{}
	for _, named := range namedRoutes {
		routes[ui.RouteName(named.Name)] = named
		spec.Routes = append(spec.Routes, ui.RouteDefinition{
			Name: ui.RouteName(named.Name), Owner: ui.ModuleID(named.Owner),
			Method: named.Method, Parameters: append([]string(nil), named.Params...),
			Exposed: exposed[named.Name],
		})
	}
	permissions := map[string]bool{}
	for _, permission := range security.Declarations.All(modules) {
		if !permissions[permission.Name] {
			permissions[permission.Name] = true
			spec.Permissions = append(spec.Permissions, ui.PermissionID(permission.Name))
		}
	}
	sort.Slice(spec.Permissions, func(i, j int) bool { return spec.Permissions[i] < spec.Permissions[j] })
	for _, policy := range a.config.PublicPolicies {
		named, ok := routes[policy.Route]
		if !ok || named.Method != policy.Method {
			return invalidConfiguration(fmt.Errorf("public UI policy %s does not match registered endpoint %s %s", policy.ID, policy.Method, policy.Route))
		}
		spec.PublicPolicies = append(spec.PublicPolicies, ui.PublicPolicyDefinition{
			ID: policy.ID, Pages: []ui.PageID{policy.Page}, Routes: []ui.RouteName{policy.Route},
		})
	}
	registry, err := ui.Compile(spec)
	if err != nil {
		return invalidConfiguration(err)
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

// Configure is explicit application/kit setup before route callbacks execute.
// The schema endpoint uses the normal tenancy, session and security pipeline.
func Configure(app foundation.Application, config Configuration) (err error) {
	defer func() {
		if recover() != nil {
			err = unavailable(nil)
		}
	}()
	modules, err := module.Of(app)
	if err != nil {
		return err
	}
	configured, err := hasConfiguration(app)
	if err != nil {
		return err
	}
	if configured {
		return errs.New(errs.Invalid, "core.ui.already_configured", "core.ui.already_configured")
	}
	a, err := New(app, config)
	if err != nil {
		return err
	}
	// Selection has not run yet. Only a rejected schema route belongs to
	// this hook; Providers will resolve or report provisional graph errors.
	before := len(pipeline.Routes.All(modules))
	pipeline.Routes.Add(module.For(app, "core"), func(router route.Router) {
		router.Get(SchemaPath, a.SchemaHandler).Name(SchemaRoute)
	})
	if len(pipeline.Routes.All(modules)) != before+1 {
		return invalidConfiguration(modules.Err())
	}
	app.Instance("core.ui", a)
	app.Fresh("core.ui")
	return nil
}

// Of resolves only this application's explicitly configured UI adapter. It
// neither configures a kit nor adopts another application's state.
func Of(app foundation.Application) (adapter *Adapter, err error) {
	if nilValue(app) {
		return nil, unavailable(nil)
	}
	defer func() {
		if recover() != nil {
			adapter, err = nil, unavailable(nil)
		}
	}()
	value, err := app.Make("core.ui")
	if err != nil {
		return nil, unavailable(err)
	}
	adapter, ok := value.(*Adapter)
	if !ok || adapter == nil || nilValue(adapter.app) {
		return nil, unavailable(nil)
	}
	return adapter, nil
}

// Finalize follows Registry.Finalize, so actual routes and permissions are
// complete. Existing applications without described pages remain unchanged.
func Finalize(app foundation.Application) error {
	modules, err := module.Of(app)
	if err != nil {
		return err
	}
	if _, err := modules.NamedRoutes(); err != nil {
		return err
	}
	configured, err := hasConfiguration(app)
	if err != nil {
		return err
	}
	if !configured {
		if len(ui.Pages.All(modules)) == 0 {
			return nil
		}
		return errs.New(errs.Invalid, "core.ui.missing_configuration", "core.ui.missing_configuration")
	}
	a, err := Of(app)
	if err != nil {
		return err
	}
	return a.Compile()
}

func hasConfiguration(app foundation.Application) (configured bool, err error) {
	if nilValue(app) {
		return false, unavailable(nil)
	}
	defer func() {
		if recover() != nil {
			configured, err = false, unavailable(nil)
		}
	}()
	for _, key := range app.Bindings() {
		if name, ok := key.(string); ok && name == "core.ui" {
			return true, nil
		}
	}
	return false, nil
}

func nilValue(value any) bool {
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

func unavailable(cause error) *errs.Error {
	if cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.ui.unavailable")
	}
	return errs.New(errs.Unavailable, "core.ui.unavailable", "core.errors.unavailable")
}

func invalidConfiguration(cause error) *errs.Error {
	return errs.Wrap(cause, errs.Invalid, "core.ui.invalid_configuration")
}

var _ inertiaRenderer = (inertiacontracts.Inertia)(nil)

// signedIn reports corehttp.ErrUnauthenticated for the anonymous actor the
// core.identity stage set. It keys no store: personal state is keyed by
// corehttp.PersonalAccount (ADR-23 R59.9).
func signedIn(ctx context.Context) error {
	actor := scope.From(ctx).Actor
	if actor.Kind == scope.Anonymous || actor.ID == 0 {
		return corehttp.ErrUnauthenticated
	}
	return nil
}
