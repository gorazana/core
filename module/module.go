package module

import (
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts"
)

const modulesBinding = "core.modules"

// current is only the compatibility registry for callers that have not yet
// configured an application. Configured applications own their bound registry.
var current = New("core")
var currentConsumed atomic.Bool

// registryCreation serializes only process-local first binding creation. Bound
// registry reads do not acquire it; no cross-node state is guarded here.
var registryCreation sync.Mutex

// Reset belongs in the pre-provider config callback, including application Refresh.
func Reset(owners ...string) {
	registry := New(owners...)
	app := frameworkfoundation.App
	if nilValue(app) {
		current = registry
		currentConsumed.Store(false)
		return
	}
	app.Instance(modulesBinding, registry)
	// Goravel retains resolved instances independently of binding replacement.
	app.Fresh(modulesBinding)
}

func Current() *Registry {
	app := frameworkfoundation.App
	if nilValue(app) {
		return current
	}
	value, err := app.Make(modulesBinding)
	if err != nil {
		var missing *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &missing) && missing != nil && missing.Key == modulesBinding {
			registryCreation.Lock()
			defer registryCreation.Unlock()
			// Another reader may have installed the binding after our initial
			// miss. Resolve again before inspecting or creating its value.
			value, err = app.Make(modulesBinding)
			missing = nil
			if errors.As(err, &missing) && missing != nil && missing.Key == modulesBinding && !hasRegistryBinding(app.Bindings()) {
				registry := New("core")
				if !currentConsumed.Swap(true) {
					registry = current
				}
				// Adopt standalone preconfiguration once. Later applications get
				// their own stable instance, never an already adopted fallback.
				app.Instance(modulesBinding, registry)
				app.Fresh(modulesBinding)
				return registry
			}
		}
	}
	if err != nil {
		must(fmt.Errorf("resolve %s: %w", modulesBinding, err))
	}
	registry, ok := value.(*Registry)
	if !ok || registry == nil {
		must(fmt.Errorf("invalid %s binding: expected *module.Registry, got %T", modulesBinding, value))
	}
	return registry
}

func hasRegistryBinding(bindings []any) bool {
	for _, binding := range bindings {
		if key, ok := binding.(string); ok && key == modulesBinding {
			return true
		}
	}
	return false
}
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func Routes(owner string, items ...func()) { Current().Routes(owner, items...) }
func Migrations(owner string, phase MigrationPhase, items ...schema.Migration) {
	Current().Migrations(owner, phase, items...)
}
func TenantMigrations(owner string, phase MigrationPhase, items ...contracts.TenantMigration) {
	Current().TenantMigrations(owner, phase, items...)
}
func Seeders(owner string, phase SeedPhase, items ...seeder.Seeder) {
	Current().Seeders(owner, phase, items...)
}
func Commands(owner string, items ...console.Command) { Current().Commands(owner, items...) }
func HasCommand(signature string) bool                { return Current().HasCommand(signature) }
func Catalogues(owner, namespace string, files fs.FS) {
	Current().Catalogues(owner, namespace, files)
}
func AuditTypes(owner string, types ...contracts.AuditEventType) {
	Current().AuditTypes(owner, types...)
}
func ScheduledTasks(owner string, tasks ...contracts.ScheduledTask) {
	Current().ScheduledTasks(owner, tasks...)
}
func NotificationTypes(owner string, types ...contracts.NotificationType) {
	Current().NotificationTypes(owner, types...)
}
func NotificationResolvers(owner string, resolvers ...contracts.NotificationResolver) {
	Current().NotificationResolvers(owner, resolvers...)
}
func FilePolicies(owner string, policies ...contracts.FilePolicy) {
	Current().FilePolicies(owner, policies...)
}
func SearchProviders(owner string, providers ...contracts.SearchProvider) {
	Current().SearchProviders(owner, providers...)
}
func Settings(owner string, definitions ...contracts.SettingDefinition) {
	Current().Settings(owner, definitions...)
}
func EventSubscribers(owner string, subscribers ...contracts.EventSubscriber) {
	Current().EventSubscribers(owner, subscribers...)
}
func Sequences(owner string, definitions ...contracts.SequenceDefinition) {
	Current().Sequences(owner, definitions...)
}
func Features(owner string, features ...contracts.Feature) { Current().Features(owner, features...) }
func LandlordTables(owner string, names ...string)         { Current().LandlordTables(owner, names...) }
func TenantPermissions(owner string, definitions ...contracts.PermissionDefinition) {
	Current().TenantPermissions(owner, definitions...)
}
func RolePresets(owner string, presets map[string][]string) { Current().RolePresets(owner, presets) }
func JobTypes(owner string, types ...contracts.JobDefinition) {
	Current().JobTypes(owner, types...)
}

func PurgeHandlers(owner string, purgers ...contracts.ModulePurger) {
	Current().PurgeHandlers(owner, purgers...)
}

// RetiredTables records retained data of removed modules (bootstrap/retired.go).
func RetiredTables(items ...RetiredModule) { Current().RetiredTables(items...) }
func RegisterRoutes()                      { must(Current().RegisterRoutes(frameworkfoundation.App)) }
func Finalize()                            { must(Current().Finalize(frameworkfoundation.App)) }
