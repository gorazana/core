package providers

import (
	"errors"
	"maps"
	"slices"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/brand"
	"github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/audit"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/settings"
	coredatabase "github.com/gorazana/core/database"
	coremigrations "github.com/gorazana/core/database/migrations"
	corefilesystem "github.com/gorazana/core/filesystem"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/readsource"
	"github.com/gorazana/core/resources/lang"
	"github.com/gorazana/core/routes"
	"github.com/gorazana/core/subjects"
)

// CoreProvider owns infrastructure and the launcher registry; it deliberately
// does not depend on identity, avoiding a cycle with modules contributing apps.
type CoreProvider struct {
	// SourceDirectories authorizes installed linked-package resource roots.
	SourceDirectories map[string]string
	// PublicationDirectories authorizes writable application route outputs.
	PublicationDirectories map[string]string
	retained               []coredatabase.Retained
}

func (*CoreProvider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings:     []string{"core.modules", "core.subjects", contracts.WorkspaceRegistryBinding, contracts.ReadSourceRegistryBinding},
		Dependencies: []string{binding.Orm, binding.Route, binding.Schema, binding.Seeder},
	}
}
func (p *CoreProvider) Register(app foundation.Application) {
	app.Bind("core.subjects", func(foundation.Application) (any, error) {
		registry, err := module.Of(app)
		if err != nil {
			return nil, err
		}
		return subjects.New(registry), nil
	})
	app.Fresh("core.subjects")
	// Failed SQL statements are logged as request-scoped warnings without
	// stack traces (PERF-F2, core/database statementlog.go).
	coredatabase.SetFailureLog(corehttp.StatementFailureLog())
	registrar := module.For(app, "core")
	contributeRetained(registrar, p.retained)
	coredatabase.Migrations.Add(registrar, &coremigrations.CreateSessionsTable{}, &coremigrations.EnableSQLiteWAL{}, &coremigrations.CreateCoreModuleVersionsTable{})
	sources := maps.Clone(p.SourceDirectories)
	pipeline.Routes.Add(registrar, func(router route.Router) { mustCoreRoutes(app, router, sources) })
	for _, prefix := range slices.Sorted(maps.Keys(corehttp.CoreStaticAssets)) {
		pipeline.Paths.Add(registrar, pipeline.Path{Pattern: prefix, Kind: pipeline.Static})
	}
	i18n.Catalogues.Add(registrar, i18n.Catalogue{Namespace: "core", Files: lang.Files})
	audit.Types.Add(registrar,
		audit.Type{Name: "core.workspace.settings_saved", Version: 1},
		audit.Type{Name: "core.authorization.lookup_failed", Version: 1},
	)
	contributeCorePermissions(registrar, app)
	console.Commands.Add(registrar, &console.MakeModule{PublicationDirectories: maps.Clone(p.PublicationDirectories)}, &console.StarterInit{},
		&console.RoutesGenerate{App: app, PublicationDirectories: maps.Clone(p.PublicationDirectories)},
		&console.ModuleDescribe{App: app}, &console.Dev{App: app}, &console.DemoSeed{App: app})
	console.Commands.Add(registrar, console.ModuleCatalogueCommands()...)
	console.Commands.Add(registrar, &console.ModulePurge{App: app}, &console.ModulesApply{App: app})
	console.Commands.Add(registrar, console.ModuleOpsCommands(app)...)
	// Read through core/settings with configuration fallbacks; the Settings
	// module lets operators and tenants change them.
	settings.Definitions.Add(registrar,
		brand.TokenDefinition(),
		settings.Definition{Key: brand.Setting, Type: settings.TypeEnum, Options: brand.Names(), Default: brand.Default(),
			Levels: []string{"installation", "tenant"}, Edit: "settings.branding.update"},
	)
	registerProductSettings(registrar, app.MakeConfig())

	app.Singleton(contracts.ReadSourceRegistryBinding, func(foundation.Application) (any, error) { return readsource.New(), nil })
	app.Singleton(contracts.WorkspaceRegistryBinding, func(foundation.Application) (any, error) {
		// Empty by default: modules register their apps, and products reserve
		// planned ones with Registry.Reserve.
		return newWorkspaceRegistry(app)
	})
}

// The generated bootstrap invokes route contributions before opening the
// listener. Registry route capture reports this boot-only failure together
// with the other registration errors.
func mustCoreRoutes(app foundation.Application, router route.Router, sources map[string]string) {
	if err := routes.Web(app, router, sources); err != nil {
		panic(err)
	}
}

// Boot refuses to start without a usable default disk, before any module
// provider resolves the Storage facade.
func (p *CoreProvider) Boot(app foundation.Application) {
	mustRetainedData(app, p.retained)
	corefilesystem.RequireDefault(app)
	mustRegisterCorePermissions(app)
}

// mustRegisterCorePermissions reports a boot-only registration failure before
// any application requests can use an incomplete Gate.
func mustRegisterCorePermissions(app foundation.Application) {
	if err := registerCorePermissions(app); err != nil {
		panic(err)
	}
}

// contributeCorePermissions keeps the declaration and its seeder under the
// same registrar. It performs no database or Gate operations during Register.
func contributeCorePermissions(registrar extension.Registrar, app foundation.Application) {
	security.Declarations.Add(registrar, security.Permission{Name: "core.home.view", Label: "core.home", Available: security.Everywhere})
	coredatabase.Seeders.Add(registrar, &CorePermissionSeeder{app: app})
}

// CorePermissionSeeder persists only Core's installation declarations.
// Identity providers own their grant policy; this seeder grants nothing.
type CorePermissionSeeder struct{ app foundation.Application }

func (*CorePermissionSeeder) Signature() string { return "CorePermissionSeeder" }

func (s *CorePermissionSeeder) Run() error {
	// A bare app has no identity catalogue. Only the exact missing binding
	// is a no-op; selected-provider and other resolution failures propagate.
	checker, err := corePermissionChecker(s.app)
	if err != nil || checker == nil {
		return err
	}
	registry, err := module.Of(s.app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return err
	}
	definitions := security.Declarations.ByOwner(registry, "core")
	definitions = slices.DeleteFunc(definitions, func(p security.Permission) bool {
		return p.Available == security.TenantOnly
	})
	return authz.SeedPermissions("core", definitions)
}

func corePermissionChecker(app foundation.Application) (contracts.PermissionChecker, error) {
	value, err := app.Make(contracts.PermissionCheckerBinding)
	if err != nil {
		var missing *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &missing) && missing.Key == contracts.PermissionCheckerBinding {
			return nil, nil // No identity provider.
		}
		return nil, err
	}
	checker, ok := value.(contracts.PermissionChecker)
	if !ok {
		return nil, errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	return checker, nil
}

func registerCorePermissions(app foundation.Application) error {
	checker, err := corePermissionChecker(app)
	if err != nil || checker == nil {
		return err
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	return authz.RegisterPermissions(app, app.MakeGate(), "core",
		security.Declarations.ByOwner(registry, "core"),
		corehttp.UserID, checker, app.MakeLog())
}
