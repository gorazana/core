package module

import (
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"io/fs"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

var current = New("core")

// Reset belongs in the pre-provider config callback, including application Refresh.
func Reset(owners ...string) { current = New(owners...) }
func Current() *Registry     { return current }
func must(err error) {
	if err != nil {
		panic(err)
	}
}
func Routes(owner string, items ...func()) { current.Routes(owner, items...) }
func Migrations(owner string, phase MigrationPhase, items ...schema.Migration) {
	current.Migrations(owner, phase, items...)
}
func TenantMigrations(owner string, phase MigrationPhase, items ...contracts.TenantMigration) {
	current.TenantMigrations(owner, phase, items...)
}
func Seeders(owner string, phase SeedPhase, items ...seeder.Seeder) {
	current.Seeders(owner, phase, items...)
}
func Commands(owner string, items ...console.Command) { current.Commands(owner, items...) }
func HasCommand(signature string) bool                { return current.HasCommand(signature) }
func Catalogues(owner, namespace string, files fs.FS) {
	current.Catalogues(owner, namespace, files)
}
func AuditTypes(owner string, types ...contracts.AuditEventType) {
	current.AuditTypes(owner, types...)
}
func ScheduledTasks(owner string, tasks ...contracts.ScheduledTask) {
	current.ScheduledTasks(owner, tasks...)
}
func NotificationTypes(owner string, types ...contracts.NotificationType) {
	current.NotificationTypes(owner, types...)
}
func NotificationResolvers(owner string, resolvers ...contracts.NotificationResolver) {
	current.NotificationResolvers(owner, resolvers...)
}
func FilePolicies(owner string, policies ...contracts.FilePolicy) {
	current.FilePolicies(owner, policies...)
}
func SearchProviders(owner string, providers ...contracts.SearchProvider) {
	current.SearchProviders(owner, providers...)
}
func Settings(owner string, definitions ...contracts.SettingDefinition) {
	current.Settings(owner, definitions...)
}
func EventSubscribers(owner string, subscribers ...contracts.EventSubscriber) {
	current.EventSubscribers(owner, subscribers...)
}
func Sequences(owner string, definitions ...contracts.SequenceDefinition) {
	current.Sequences(owner, definitions...)
}
func Features(owner string, features ...contracts.Feature) { current.Features(owner, features...) }
func LandlordTables(owner string, names ...string)         { current.LandlordTables(owner, names...) }
func TenantPermissions(owner string, definitions ...contracts.PermissionDefinition) {
	current.TenantPermissions(owner, definitions...)
}
func RolePresets(owner string, presets map[string][]string) { current.RolePresets(owner, presets) }
func JobTypes(owner string, types ...contracts.JobDefinition) {
	current.JobTypes(owner, types...)
}

func PurgeHandlers(owner string, purgers ...contracts.ModulePurger) {
	current.PurgeHandlers(owner, purgers...)
}

// RetiredTables records retained data of removed modules (bootstrap/retired.go).
func RetiredTables(items ...RetiredModule) { current.RetiredTables(items...) }
func RegisterRoutes()                      { must(current.RegisterRoutes(facades.App())) }
func Finalize()                            { must(current.Finalize(facades.App())) }
