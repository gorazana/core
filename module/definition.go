package module

import (
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	corecontracts "github.com/gorazana/core/contracts"
)

// Definition is the explicit composition descriptor; discovery is never inferred
// from directories at runtime. Optional callbacks have no implicit defaults.
type Definition struct {
	Key       string
	Catalogue CatalogueMetadata
	// PackageManifest optionally carries the embedded standalone module.json.
	PackageManifest []byte
	BodyLimits      map[string]int64
	StaticAssets    []string
	SignedEndpoints []string
	Probes          []string
	// SensitiveContextKeys contains one sample of each private request key type
	// whose values must never be attached to framework log entries.
	SensitiveContextKeys []any
	Services             []foundation.ServiceProvider
	ConfigureFramework   func()
	BeforeSession        func() []http.Middleware
	// DiagnosticTables constructs only the read-only diagnostic port. It must
	// not boot providers, resolve runtime services or open a database itself.
	DiagnosticTables func() (corecontracts.RetainedTableInspector, error)
	// AfterSession runs once the session, CSRF check and Inertia are in place
	// and the identity can be resolved (for example Access's forced password
	// change). It must pass anonymous requests through.
	AfterSession func() []http.Middleware
}

func (d Definition) Name() string { return d.Key }
func (d Definition) Providers() []foundation.ServiceProvider {
	return append([]foundation.ServiceProvider(nil), d.Services...)
}
func (d Definition) Configure() {
	if d.ConfigureFramework != nil {
		d.ConfigureFramework()
	}
}

type LogContextProvider interface{ LogContextKeys() []any }

func (d Definition) LogContextKeys() []any {
	return append([]any(nil), d.SensitiveContextKeys...)
}

// RetainedTableProvider is optional diagnostic composition, not a runtime
// binding or a prerequisite for installing the module.
type RetainedTableProvider interface {
	RetainedTables() (corecontracts.RetainedTableInspector, error)
}

func (d Definition) RetainedTables() (corecontracts.RetainedTableInspector, error) {
	if d.DiagnosticTables != nil {
		return d.DiagnosticTables()
	}
	return nil, nil
}

func (d Definition) Middleware() []http.Middleware {
	if d.BeforeSession != nil {
		return d.BeforeSession()
	}
	return nil
}

type MiddlewareProvider interface{ Middleware() []http.Middleware }

func (d Definition) SessionMiddleware() []http.Middleware {
	if d.AfterSession != nil {
		return d.AfterSession()
	}
	return nil
}

// SessionMiddlewareProvider contributes global middleware that runs after the
// session, CSRF, Inertia, module-route and support read-only steps.
type SessionMiddlewareProvider interface{ SessionMiddleware() []http.Middleware }

// OptionalProvider is an explicit integration, not a missing-dependency escape.
// Its entire provider is omitted if a declared capability is absent. Required
// providers still fail ValidateProviders on every missing dependency.
type OptionalProvider interface{ EnabledWithBindings() []string }

func EnabledProviders(providers []foundation.ServiceProvider) []foundation.ServiceProvider {
	active := append([]foundation.ServiceProvider(nil), providers...)
	for {
		bindings := map[string]bool{}
		for _, p := range active {
			if relation, ok := p.(foundation.ServiceProviderWithRelations); ok {
				for _, key := range relation.Relationship().Bindings {
					bindings[key] = true
				}
			}
		}
		next := make([]foundation.ServiceProvider, 0, len(active))
		for _, p := range active {
			enabled := true
			if optional, ok := p.(OptionalProvider); ok {
				for _, key := range optional.EnabledWithBindings() {
					if !bindings[key] {
						enabled = false
						break
					}
				}
			}
			if enabled {
				next = append(next, p)
			}
		}
		if len(next) == len(active) {
			return next
		}
		active = next
	}
}

// BodyLimitProvider supplies method/path patterns for bounded upload endpoints.
type BodyLimitProvider interface{ RequestBodyLimits() map[string]int64 }

func (d Definition) RequestBodyLimits() map[string]int64 { return d.BodyLimits }

// StaticAssetProvider lists URL prefixes the module serves with
// Route().Static. Public GET/HEAD requests under them skip tenancy, session,
// CSRF and Inertia processing; they must never hold protected content.
type StaticAssetProvider interface{ StaticAssetPrefixes() []string }

func (d Definition) StaticAssetPrefixes() []string { return append([]string(nil), d.StaticAssets...) }

// SignedEndpointProvider lists URL prefixes whose direct children receive
// machine-to-machine POSTs authenticated by a signature the module verifies
// itself (for example signed webhooks). Exactly "POST <prefix>/<segment>"
// skips the session CSRF check; every other path and method keeps it. The
// handlers must not rely on a session identity.
type SignedEndpointProvider interface{ SignedEndpointPrefixes() []string }

func (d Definition) SignedEndpointPrefixes() []string {
	return append([]string(nil), d.SignedEndpoints...)
}

// ProbeProvider lists exact paths of public health probes. A GET to one of
// them skips tenancy, session, CSRF and Inertia processing, so it answers on
// every host (unknown ones included) without side effects. The handlers must
// read no identity and return only coarse, non-sensitive status.
type ProbeProvider interface{ ProbePaths() []string }

func (d Definition) ProbePaths() []string { return append([]string(nil), d.Probes...) }
