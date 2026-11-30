// Package module owns deterministic startup registration, not business contracts.
package module

import (
	"context"
	"fmt"
	"io/fs"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/blocks/fields"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/hr"
	"github.com/gorazana/core/contracts/pipelines"
	"github.com/gorazana/core/ui"
)

type Module interface {
	Name() string
	Providers() []foundation.ServiceProvider
}

// Configurer runs before framework provider registration, not inside Register.
type Configurer interface{ Configure() }
type MigrationPhase int

const (
	InfrastructureMigrations MigrationPhase = 10
	IdentityMigrations       MigrationPhase = 20
	WorkspaceMigrations      MigrationPhase = 30
	FeatureMigrations        MigrationPhase = 40
)

type SeedPhase int

const (
	CatalogueSeeds SeedPhase = 10
	AccountSeeds   SeedPhase = 20
	EntrySeeds     SeedPhase = 30
	// Demo seeds are never implicit: only an explicitly registered module adds them.
	DemoSeeds SeedPhase = 40
)

type entry[T any] struct {
	owner string
	phase int
	value T
}

// Registry is constructed for each application boot. Registration is startup-only;
// after RegisterRoutes/Finalize it is immutable. Concurrent boots are unsupported,
// just as Goravel's process-global application is not an isolated multi-app host.
type Registry struct {
	help                   []entry[corecontracts.HelpDefinitions]
	owners                 map[string]int
	errors                 []error
	frozen                 frozenLists // PERF-F6: lists cached after Finalize
	migrations             []entry[schema.Migration]
	tenants                []entry[corecontracts.TenantMigration]
	seeds                  []entry[seeder.Seeder]
	routes                 []entry[func()]
	apiOperations          []entry[APIOperation]
	commands               []entry[console.Command]
	catalogues             []entry[Catalogue]
	auditTypes             []entry[corecontracts.AuditEventType]
	jobTypes               []entry[corecontracts.JobDefinition]
	landlordTables         []entry[string]
	coreLandlordTables     []entry[string]
	scheduledTasks         []entry[corecontracts.ScheduledTask]
	subscribers            []entry[corecontracts.EventSubscriber]
	settings               []entry[corecontracts.SettingDefinition]
	filePolicies           []entry[corecontracts.FilePolicy]
	noticeTypes            []entry[corecontracts.NotificationType]
	noticeResolvers        []entry[corecontracts.NotificationResolver]
	searchProviders        []entry[corecontracts.SearchProvider]
	features               []entry[corecontracts.Feature]
	sequences              []entry[corecontracts.SequenceDefinition]
	tenantPermissions      []entry[corecontracts.PermissionDefinition]
	rolePresets            []entry[corecontracts.RolePresetDefinition]
	modules                []corecontracts.ModuleInfo
	descriptors            map[string]ModuleSnapshot
	permissions            []entry[corecontracts.PermissionDefinition]
	observedRoutes         []entry[RouteSnapshot]
	routeOwners            map[string]string
	named                  map[string]NamedRoute
	uiRoutes               []entry[UIRoute]
	uiDescriptions         []entry[ui.Module]
	clientRoutes           map[string]NamedRoute
	retired                []RetiredModule
	purged                 []string
	purgers                []entry[corecontracts.ModulePurger]
	ruleFacts              []entry[RuleFactSource]
	fieldTargets           []entry[fields.Target]
	conversionTargets      []entry[pipelines.ConversionTarget]
	payrollPacks           []entry[hr.PayrollRules]
	runtimeDone, finalized bool
}

func New(owners ...string) *Registry {
	r := &Registry{owners: map[string]int{}, routeOwners: map[string]string{}}
	for _, name := range owners {
		if name == "" {
			r.errors = append(r.errors, fmt.Errorf("empty module owner"))
			continue
		}
		if _, ok := r.owners[name]; ok {
			r.errors = append(r.errors, fmt.Errorf("duplicate module %q", name))
			continue
		}
		r.owners[name] = len(r.owners)
	}
	return r
}
func (r *Registry) owner(name string) bool {
	if r.finalized {
		// The registry is frozen and read concurrently (PERF-F6): a late
		// registration is a programming error, not a shared error entry.
		panic(fmt.Sprintf("module registration after Finalize: %s", name))
	}
	if r.runtimeDone {
		r.errors = append(r.errors, fmt.Errorf("registration after runtime freeze: %s", name))
		return false
	}
	if _, ok := r.owners[name]; !ok {
		r.errors = append(r.errors, fmt.Errorf("unknown module owner %q", name))
		return false
	}
	return true
}
func nilValue(v any) bool {
	if v == nil {
		return true
	}
	x := reflect.ValueOf(v)
	switch x.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice:
		return x.IsNil()
	}
	return false
}
func appendItems[T any](r *Registry, dst *[]entry[T], owner string, phase int, items []T) {
	if !r.owner(owner) {
		return
	}
	for _, v := range items {
		if nilValue(v) {
			r.errors = append(r.errors, fmt.Errorf("nil registration from %s", owner))
			continue
		}
		*dst = append(*dst, entry[T]{owner, phase, v})
	}
}
func (r *Registry) Migrations(owner string, phase MigrationPhase, items ...schema.Migration) {
	appendItems(r, &r.migrations, owner, int(phase), items)
}
func (r *Registry) TenantMigrations(owner string, phase MigrationPhase, items ...corecontracts.TenantMigration) {
	appendItems(r, &r.tenants, owner, int(phase), items)
}
func (r *Registry) Seeders(owner string, phase SeedPhase, items ...seeder.Seeder) {
	appendItems(r, &r.seeds, owner, int(phase), items)
}
func (r *Registry) Routes(owner string, items ...func()) { appendItems(r, &r.routes, owner, 0, items) }
func (r *Registry) Commands(owner string, items ...console.Command) {
	appendItems(r, &r.commands, owner, 0, items)
}

// HasCommand reports whether an owner registered an Artisan command with
// this signature, so core tooling can use an optional module's command
// (artisan dev runs jobs:work) without importing the module.
func (r *Registry) HasCommand(signature string) bool {
	for _, e := range r.commands {
		if e.value.Signature() == signature {
			return true
		}
	}
	return false
}

// Catalogue is one owner's translations: files named <locale>.json, each a
// flat object of key → text, addressed as "<Namespace>.<key>".
type Catalogue struct {
	Namespace string
	Files     fs.FS
}

var namespacePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// Catalogues registers translation files. Namespaces are unique.
func (r *Registry) Catalogues(owner, namespace string, files fs.FS) {
	if !r.owner(owner) || !r.requireName("catalogue", owner, namespace, "") {
		return
	}
	if !namespacePattern.MatchString(namespace) || files == nil {
		r.errors = append(r.errors, fmt.Errorf("invalid catalogue %q from %s", namespace, owner))
		return
	}
	for _, existing := range r.catalogues {
		if existing.value.Namespace == namespace {
			r.errors = append(r.errors, fmt.Errorf("duplicate catalogue namespace %q from %s", namespace, owner))
			return
		}
	}
	appendItems(r, &r.catalogues, owner, 0, []Catalogue{{Namespace: namespace, Files: files}})
}

var auditTypePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*){1,4}$`)

// AuditTypes declares the audit event types an owner records, with their
// sensitive fields. Each type is declared once and names its owner first.
func (r *Registry) AuditTypes(owner string, types ...corecontracts.AuditEventType) {
	if !checkBatch(r, "audit type", owner, types, func(v corecontracts.AuditEventType) string { return v.Type }, true) {
		return
	}
	for _, t := range types {
		if !auditTypePattern.MatchString(t.Type) || t.Version < 1 {
			r.errors = append(r.errors, fmt.Errorf("invalid audit type %q from %s", t.Type, owner))
			return
		}
		for _, existing := range r.auditTypes {
			if existing.value.Type == t.Type {
				r.errors = append(r.errors, fmt.Errorf("duplicate audit type %q from %s", t.Type, owner))
				return
			}
		}
	}
	appendItems(r, &r.auditTypes, owner, 0, types)
}

// JobTypes declares the background job types an owner handles.
func (r *Registry) JobTypes(owner string, types ...corecontracts.JobDefinition) {
	if !checkBatch(r, "job type", owner, types, func(v corecontracts.JobDefinition) string { return v.Type }, true) {
		return
	}
	for _, t := range types {
		if !auditTypePattern.MatchString(t.Type) || t.Version < 1 || t.Handle == nil || t.MaxAttempts < 1 || t.Timeout <= 0 ||
			(t.Concurrency != corecontracts.JobConcurrencyNone && t.Concurrency != corecontracts.JobConcurrencyType && t.Concurrency != corecontracts.JobConcurrencyTenant) {
			r.errors = append(r.errors, fmt.Errorf("invalid job type %q from %s", t.Type, owner))
			return
		}
		for _, existing := range r.jobTypes {
			if existing.value.Type == t.Type {
				r.errors = append(r.errors, fmt.Errorf("duplicate job type %q from %s", t.Type, owner))
				return
			}
		}
	}
	// A disabled module's jobs refuse (central enablement check).
	guarded := make([]corecontracts.JobDefinition, 0, len(types))
	for _, t := range types {
		handle := t.Handle
		t.Handle = func(ctx context.Context, run corecontracts.JobRun) error {
			if !Enabled(ctx, owner) {
				return corecontracts.JobPermanent(corecontracts.ErrModuleDisabled)
			}
			return handle(ctx, run)
		}
		guarded = append(guarded, t)
	}
	appendItems(r, &r.jobTypes, owner, 0, guarded)
}

// ScheduledTasks declares the schedulable tasks an owner offers. The jobs
// module validates their cron, time zone and job type at boot.
func (r *Registry) ScheduledTasks(owner string, tasks ...corecontracts.ScheduledTask) {
	if !checkBatch(r, "scheduled task", owner, tasks, func(v corecontracts.ScheduledTask) string { return v.Key }, true) {
		return
	}
	for _, t := range tasks {
		if !auditTypePattern.MatchString(t.Key) || t.Job == "" || t.Cron == "" || (t.Scope != corecontracts.SchedulePlatform && t.Scope != corecontracts.ScheduleTenant) {
			r.errors = append(r.errors, fmt.Errorf("invalid scheduled task %q from %s", t.Key, owner))
			return
		}
		for _, existing := range r.scheduledTasks {
			if existing.value.Key == t.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate scheduled task %q from %s", t.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.scheduledTasks, owner, 0, tasks)
}

// ScheduledTaskOwner returns the module that declared a task ("" if none).
func (r *Registry) ScheduledTaskOwner(key string) string {
	for _, t := range r.scheduledTasks {
		if t.value.Key == key {
			return t.owner
		}
	}
	return ""
}

// ScheduledTaskList returns declared scheduled tasks in owner order.
func (r *Registry) ScheduledTaskList() ([]corecontracts.ScheduledTask, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.scheduledTasks), nil
}

var settingKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

// Settings declares the settings an owner reads. The settings module
// validates types and defaults at boot.
func (r *Registry) Settings(owner string, definitions ...corecontracts.SettingDefinition) {
	if !checkBatch(r, "setting", owner, definitions, func(v corecontracts.SettingDefinition) string { return v.Key }, true) {
		return
	}
	for _, d := range definitions {
		if !settingKeyPattern.MatchString(d.Key) || d.Type == "" || len(d.Scopes) == 0 {
			r.errors = append(r.errors, fmt.Errorf("invalid setting %q from %s", d.Key, owner))
			return
		}
		for _, existing := range r.settings {
			if existing.value.Key == d.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate setting %q from %s", d.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.settings, owner, 0, definitions)
}

// SettingList returns declared settings in owner order.
func (r *Registry) SettingList() ([]corecontracts.SettingDefinition, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.settings), nil
}

// NotificationTypes declares the notices an owner sends.
func (r *Registry) NotificationTypes(owner string, types ...corecontracts.NotificationType) {
	if !checkBatch(r, "notification type", owner, types, func(v corecontracts.NotificationType) string { return v.Key }, false) {
		return
	}
	categories := map[string]bool{corecontracts.NoticeSecurity: true, corecontracts.NoticeService: true, corecontracts.NoticeActivity: true, corecontracts.NoticeReminder: true}
	for _, t := range types {
		if !auditTypePattern.MatchString(t.Key) || !categories[t.Category] || t.Title == "" {
			r.errors = append(r.errors, fmt.Errorf("invalid notification type %q from %s", t.Key, owner))
			return
		}
		for _, existing := range r.noticeTypes {
			if existing.value.Key == t.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate notification type %q from %s", t.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.noticeTypes, owner, 0, types)
}

// NotificationTypeList returns declared notification types in owner order.
func (r *Registry) NotificationTypeList() ([]corecontracts.NotificationType, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.noticeTypes), nil
}

// NotificationResolvers declares how an owner's events become notices.
func (r *Registry) NotificationResolvers(owner string, resolvers ...corecontracts.NotificationResolver) {
	for _, res := range resolvers {
		if !auditTypePattern.MatchString(res.Key) || len(res.Events) == 0 || res.Resolve == nil {
			r.errors = append(r.errors, fmt.Errorf("invalid notification resolver %q from %s", res.Key, owner))
			return
		}
	}
	appendItems(r, &r.noticeResolvers, owner, 0, resolvers)
}

// NotificationResolverList returns declared resolvers in owner order.
func (r *Registry) NotificationResolverList() ([]corecontracts.NotificationResolver, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.noticeResolvers), nil
}

var facetPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// SearchProviders declares the kinds of record an owner offers to global
// search. Kinds are "<module>.<kind>" and unique; Search fans out to them.
func (r *Registry) SearchProviders(owner string, providers ...corecontracts.SearchProvider) {
	realms := map[string]bool{corecontracts.SearchTenant: true, corecontracts.SearchPlatform: true, corecontracts.SearchAnyRealm: true}
	for _, p := range providers {
		valid := auditTypePattern.MatchString(p.Kind) && len(p.Kind) <= 64 && p.Search != nil && p.Labels.One != "" && p.Labels.Many != "" && realms[p.Realm]
		seen := map[string]bool{}
		for _, f := range p.Facets {
			if !facetPattern.MatchString(f.Key) || f.Label == "" || seen[f.Key] {
				valid = false
			}
			seen[f.Key] = true
		}
		if !valid {
			r.errors = append(r.errors, fmt.Errorf("invalid search provider %q from %s", p.Kind, owner))
			return
		}
		for _, existing := range r.searchProviders {
			if existing.value.Kind == p.Kind {
				r.errors = append(r.errors, fmt.Errorf("duplicate search provider %q from %s", p.Kind, owner))
				return
			}
		}
	}
	// A disabled module's providers answer nothing (central enablement check).
	guarded := make([]corecontracts.SearchProvider, 0, len(providers))
	for _, p := range providers {
		p.Owner = owner
		search := p.Search
		p.Search = func(ctx context.Context, actor corecontracts.SearchActor, query corecontracts.SearchQuery) (corecontracts.SearchHits, error) {
			if !Enabled(ctx, owner) {
				return corecontracts.SearchHits{}, nil
			}
			return search(ctx, actor, query)
		}
		guarded = append(guarded, p)
	}
	appendItems(r, &r.searchProviders, owner, 0, guarded)
}

// SearchProviderList returns declared search providers in owner order.
func (r *Registry) SearchProviderList() ([]corecontracts.SearchProvider, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.searchProviders), nil
}

// FilePolicies declares the file owners a module handles: accepted types,
// size and who may read or change its files.
func (r *Registry) FilePolicies(owner string, policies ...corecontracts.FilePolicy) {
	for _, p := range policies {
		if !auditTypePattern.MatchString(p.Owner) || len(p.Types) == 0 || p.MaxBytes <= 0 || p.CanRead == nil || p.CanWrite == nil {
			r.errors = append(r.errors, fmt.Errorf("invalid file policy %q from %s", p.Owner, owner))
			return
		}
		for _, existing := range r.filePolicies {
			if existing.value.Owner == p.Owner {
				r.errors = append(r.errors, fmt.Errorf("duplicate file policy %q from %s", p.Owner, owner))
				return
			}
		}
	}
	appendItems(r, &r.filePolicies, owner, 0, policies)
}

// FilePolicyList returns declared file policies in owner order.
func (r *Registry) FilePolicyList() ([]corecontracts.FilePolicy, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.filePolicies), nil
}

// EventSubscribers declares an owner's outbox subscribers.
func (r *Registry) EventSubscribers(owner string, subscribers ...corecontracts.EventSubscriber) {
	for _, sub := range subscribers {
		if !auditTypePattern.MatchString(sub.Key) || len(sub.Types) == 0 || sub.Handle == nil {
			r.errors = append(r.errors, fmt.Errorf("invalid event subscriber %q from %s", sub.Key, owner))
			return
		}
		for _, existing := range r.subscribers {
			if existing.value.Key == sub.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate event subscriber %q from %s", sub.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.subscribers, owner, 0, subscribers)
}

// EventSubscriberList returns declared subscribers in owner order.
func (r *Registry) EventSubscriberList() ([]corecontracts.EventSubscriber, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.subscribers), nil
}

var sequenceKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]{0,40}$`)

// Sequences declares the reference sequences an owner issues through
// Numbering. Keys are "<owner>.<name>" and unique; Numbering validates the
// default formats at boot.
func (r *Registry) Sequences(owner string, definitions ...corecontracts.SequenceDefinition) {
	if !checkBatch(r, "sequence", owner, definitions, func(v corecontracts.SequenceDefinition) string { return v.Key }, true) {
		return
	}
	resets := map[string]bool{corecontracts.SequenceResetNone: true, corecontracts.SequenceResetYearly: true, corecontracts.SequenceResetMonthly: true}
	scopes := map[string]bool{corecontracts.SequenceScopeTenant: true, corecontracts.SequenceScopeUnit: true}
	for _, d := range definitions {
		if !sequenceKeyPattern.MatchString(d.Key) || d.Label == "" || d.Format == "" ||
			!resets[d.Reset] || !scopes[d.Scope] {
			r.errors = append(r.errors, fmt.Errorf("invalid sequence %q from %s", d.Key, owner))
			return
		}
		for _, existing := range r.sequences {
			if existing.value.Key == d.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate sequence %q from %s", d.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.sequences, owner, 0, definitions)
}

// SequenceList returns declared sequences in owner order.
func (r *Registry) SequenceList() ([]corecontracts.SequenceDefinition, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.sequences), nil
}

// TenantPermissions declares an owner's tenant permission catalogue: the
// permissions every tenant store installs (at tenant creation, by
// tenant:permissions and after tenant:migrate --all). Names are exactly
// <owner>.<resource>.<action>, unique, never a landlord platform_ resource.
func (r *Registry) TenantPermissions(owner string, definitions ...corecontracts.PermissionDefinition) {
	if !checkBatch(r, "tenant permission", owner, definitions, func(v corecontracts.PermissionDefinition) string { return v.Name }, true) {
		return
	}
	for _, d := range definitions {
		_, rest, _ := strings.Cut(d.Name, ".")
		resource, _, _ := strings.Cut(rest, ".")
		if len(d.Name) > 100 || !settingKeyPattern.MatchString(d.Name) || d.Module != owner || !strings.HasPrefix(d.Name, owner+".") ||
			strings.HasPrefix(resource, "platform_") || strings.TrimSpace(d.Description) == "" || len(d.Description) > 255 {
			r.errors = append(r.errors, fmt.Errorf("invalid tenant permission %q from %s", d.Name, owner))
			return
		}
		for _, existing := range r.tenantPermissions {
			if existing.value.Name == d.Name {
				r.errors = append(r.errors, fmt.Errorf("duplicate tenant permission %q from %s", d.Name, owner))
				return
			}
		}
	}
	appendItems(r, &r.tenantPermissions, owner, 0, definitions)
}

// TenantPermissionList returns every registered tenant permission in owner order.
func (r *Registry) TenantPermissionList() ([]corecontracts.PermissionDefinition, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.tenantPermissions), nil
}

// LandlordTables declares landlord tables an owner keeps with a tenant_id
// column (for example execution metadata), so the tenant store never
// mistakes them for unregistered tenant tables.
func (r *Registry) LandlordTables(owner string, names ...string) {
	appendItems(r, &r.landlordTables, owner, 0, names)
}

// LandlordTableList returns declared landlord tables in owner order.
func (r *Registry) LandlordTableList() ([]string, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.landlordTables), nil
}

// JobTypeList returns declared job types in owner order.
func (r *Registry) JobTypeList() ([]corecontracts.JobDefinition, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.jobTypes), nil
}

// AuditTypeList returns declared audit event types in owner order.
func (r *Registry) AuditTypeList() ([]corecontracts.AuditEventType, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.auditTypes), nil
}

// CatalogueList returns registered catalogues in owner order.
func (r *Registry) CatalogueList() ([]Catalogue, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.catalogues), nil
}
func orderedEntries[T any](r *Registry, entries []entry[T]) []entry[T] {
	entries = append([]entry[T](nil), entries...)
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].phase != entries[j].phase {
			return entries[i].phase < entries[j].phase
		}
		return r.owners[entries[i].owner] < r.owners[entries[j].owner]
	})
	return entries
}
func ordered[T any](r *Registry, entries []entry[T]) []T {
	if cached, ok := frozenOrdered(r, entries); ok {
		return cached
	}
	entries = orderedEntries(r, entries)
	out := make([]T, 0, len(entries))
	for _, x := range entries {
		out = append(out, x.value)
	}
	return out
}
func unique[T any](kind string, items []T, key func(T) string) error {
	seen := map[string]bool{}
	for _, v := range items {
		s := key(v)
		if s == "" || seen[s] {
			return fmt.Errorf("empty or duplicate %s signature %q", kind, s)
		}
		seen[s] = true
	}
	return nil
}
func (r *Registry) Validate() error {
	if r.finalized {
		// Finalize validated it and nothing can change afterwards (PERF-F6).
		return nil
	}
	if err := r.validateHelp(); err != nil {
		return err
	}
	if len(r.errors) > 0 {
		return r.errors[0]
	}
	if err := r.validateRolePresets(); err != nil {
		return err
	}
	if err := r.validateDescriptorOwnership(); err != nil {
		return err
	}
	if err := r.validateTableOwnership(); err != nil {
		return err
	}
	if err := r.validateRouteOwnership(); err != nil {
		return err
	}
	if err := r.validateAPIOperations(); err != nil {
		return err
	}
	for _, e := range r.migrations {
		if e.phase != 10 && e.phase != 20 && e.phase != 30 && e.phase != 40 {
			return fmt.Errorf("invalid migration phase %d", e.phase)
		}
	}
	for _, e := range r.tenants {
		if e.phase != 10 && e.phase != 20 && e.phase != 30 && e.phase != 40 {
			return fmt.Errorf("invalid tenant phase %d", e.phase)
		}
	}
	for _, e := range r.seeds {
		if e.phase != 10 && e.phase != 20 && e.phase != 30 && e.phase != 40 {
			return fmt.Errorf("invalid seed phase %d", e.phase)
		}
	}
	checks := []error{
		unique("migration", ordered(r, r.migrations), func(v schema.Migration) string { return v.Signature() }),
		unique("tenant migration", ordered(r, r.tenants), func(v corecontracts.TenantMigration) string { return v.Signature }),
		unique("seeder", ordered(r, r.seeds), func(v seeder.Seeder) string { return v.Signature() }),
		unique("command", ordered(r, r.commands), func(v console.Command) string { return v.Signature() }),
	}
	for _, err := range checks {
		if err != nil {
			return err
		}
	}
	tables := map[string]bool{}
	for _, m := range ordered(r, r.tenants) {
		if m.Up == nil {
			return fmt.Errorf("tenant migration %s has no Up", m.Signature)
		}
		for _, t := range m.Tables {
			if t.Name == "" || tables[t.Name] {
				return fmt.Errorf("duplicate tenant table %q", t.Name)
			}
			tables[t.Name] = true
		}
	}
	return nil
}
func (r *Registry) MigrationList() ([]schema.Migration, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.migrations), nil
}
func (r *Registry) SeederList() ([]seeder.Seeder, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return r.defaultSeeders(), nil
}

// Demo contributions remain in registry metadata for demo:seed, but are
// never registered in Goravel's ordinary db:seed runner (even by name).
func (r *Registry) defaultSeeders() []seeder.Seeder {
	out := []seeder.Seeder{}
	for _, item := range orderedEntries(r, r.seeds) {
		if item.phase != int(DemoSeeds) {
			out = append(out, item.value)
		}
	}
	return out
}

func (r *Registry) TenantMigrationList() ([]corecontracts.TenantMigration, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	out := ordered(r, r.tenants)
	for i := range out {
		out[i].Tables = append([]corecontracts.TenantTableDefinition(nil), out[i].Tables...)
		for j := range out[i].Tables {
			t := &out[i].Tables[j]
			t.Columns = append([]string(nil), t.Columns...)
			t.PrimaryKey = append([]string(nil), t.PrimaryKey...)
		}
	}
	return out, nil
}

// RegisterRoutes runs after provider Boot and before runner selection. Runtime
// contributions must not wait for the builder's later WithCallback stage.
func (r *Registry) RegisterRoutes(app foundation.Application) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if r.runtimeDone {
		return fmt.Errorf("runtime registrations already applied")
	}
	r.runtimeDone = true
	if len(r.commands) > 0 {
		app.Commands(ordered(r, r.commands))
	}
	// Each owner's routes are recorded so a disabled module's routes answer 404.
	router := routerOf(app)
	for _, e := range orderedEntries(r, r.routes) {
		r.recordRoutes(router, e.owner, e.value)
	}
	if err := r.validateRouteOwnership(); err != nil {
		return err
	}
	return r.collectNamedRoutes(router)
}
func (r *Registry) Finalize(app foundation.Application) error {
	if err := r.Validate(); err != nil {
		return err
	}
	if !r.runtimeDone {
		return fmt.Errorf("finalize before runtime registration")
	}
	if r.finalized {
		return fmt.Errorf("registrations already finalized")
	}
	r.finalized = true
	app.MakeSchema().Register(ordered(r, r.migrations))
	app.MakeSeeder().Register(r.defaultSeeders())
	return nil
}

// ValidateProviders supplements the installed sorter, which silently ignores
// missing dependency edges. Base framework bindings are supplied explicitly.
func ValidateProviders(providers []foundation.ServiceProvider, base ...string) error {
	if err := validateProviderBindings(providers, base...); err != nil {
		return err
	}
	bindings := map[string]bool{}
	for _, b := range base {
		bindings[b] = true
	}
	for _, p := range providers {
		if nilValue(p) {
			return fmt.Errorf("nil service provider")
		}
		relation, ok := p.(foundation.ServiceProviderWithRelations)
		if !ok {
			continue
		}
		for _, b := range relation.Relationship().Bindings {
			bindings[b] = true
		}
	}
	for _, p := range providers {
		relation, ok := p.(foundation.ServiceProviderWithRelations)
		if !ok {
			continue
		}
		for _, b := range relation.Relationship().Dependencies {
			if !bindings[b] {
				return fmt.Errorf("%T requires missing binding %q", p, b)
			}
		}
	}
	return nil
}
