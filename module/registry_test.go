package module

import (
	"context"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"reflect"
	"strings"
	"time"

	corecontracts "github.com/gorazana/core/contracts"
	"testing"
	"testing/fstest"
)

type migration string

func (m migration) Signature() string { return string(m) }
func (m migration) Up() error         { return nil }
func (m migration) Down() error       { return nil }

type seed string

func (s seed) Signature() string { return string(s) }
func (s seed) Run() error        { return nil }
func signatures[T interface{ Signature() string }](items []T) []string {
	r := []string{}
	for _, x := range items {
		r = append(r, x.Signature())
	}
	return r
}
func TestStablePhaseAndOwnerOrder(t *testing.T) {
	for i := 0; i < 10; i++ {
		r := New("core", "identity", "feature")
		r.Migrations("feature", FeatureMigrations, migration("feature"))
		r.Migrations("core", WorkspaceMigrations, migration("workspace"))
		r.Migrations("identity", IdentityMigrations, migration("identity"))
		r.Migrations("core", InfrastructureMigrations, migration("jobs"))
		r.Seeders("identity", AccountSeeds, seed("account"))
		r.Seeders("feature", CatalogueSeeds, seed("feature.permissions"))
		r.Seeders("identity", CatalogueSeeds, seed("identity.permissions"))
		m, err := r.MigrationList()
		if err != nil {
			t.Fatal(err)
		}
		if got := signatures[schema.Migration](m); !reflect.DeepEqual(got, []string{"jobs", "identity", "workspace", "feature"}) {
			t.Fatal(got)
		}
		s, err := r.SeederList()
		if err != nil {
			t.Fatal(err)
		}
		if got := signatures[seeder.Seeder](s); !reflect.DeepEqual(got, []string{"identity.permissions", "feature.permissions", "account"}) {
			t.Fatal(got)
		}
	}
}
func TestDuplicateAndUnknownOwnerRejected(t *testing.T) {
	r := New("core")
	r.Migrations("core", InfrastructureMigrations, migration("same"))
	r.Migrations("core", FeatureMigrations, migration("same"))
	if _, err := r.MigrationList(); err == nil {
		t.Fatal("duplicate accepted")
	}
	r = New("core")
	r.Routes("missing", func() {})
	if err := r.Validate(); err == nil {
		t.Fatal("unknown owner accepted")
	}
}

func TestCataloguesAreValidatedAndOrdered(t *testing.T) {
	r := New("core", "access")
	files := fstest.MapFS{"en.json": {Data: []byte(`{"hello":"Hello"}`)}}
	r.Catalogues("access", "access", files)
	r.Catalogues("core", "core", files)
	list, err := r.CatalogueList()
	if err != nil || len(list) != 2 || list[0].Namespace != "core" || list[1].Namespace != "access" {
		t.Fatalf("catalogues %+v %v", list, err)
	}
	for name, register := range map[string]func(*Registry){
		"bad namespace": func(r *Registry) { r.Catalogues("core", "Core!", files) },
		"duplicate":     func(r *Registry) { r.Catalogues("core", "core", files); r.Catalogues("access", "core", files) },
		"nil files":     func(r *Registry) { r.Catalogues("core", "core", nil) },
	} {
		r := New("core", "access")
		register(r)
		if _, err := r.CatalogueList(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestJobTypesAreValidatedAndUnique(t *testing.T) {
	handle := func(context.Context, corecontracts.JobRun) error { return nil }
	valid := corecontracts.JobDefinition{Type: "files.scan", Version: 1, Timeout: time.Second, MaxAttempts: 3, Handle: handle}
	r := New("files", "other")
	r.JobTypes("files", valid)
	if list, err := r.JobTypeList(); err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	for name, mutate := range map[string]func(*corecontracts.JobDefinition){
		"no handler":  func(d *corecontracts.JobDefinition) { d.Handle = nil },
		"no attempts": func(d *corecontracts.JobDefinition) { d.MaxAttempts = 0 },
		"no timeout":  func(d *corecontracts.JobDefinition) { d.Timeout = 0 },
		"bad type":    func(d *corecontracts.JobDefinition) { d.Type = "Files" },
		"bad limit":   func(d *corecontracts.JobDefinition) { d.Concurrency = "global" },
	} {
		d := valid
		mutate(&d)
		r := New("files", "other")
		r.JobTypes("files", d)
		if _, err := r.JobTypeList(); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	r = New("files", "other")
	r.JobTypes("files", valid)
	r.JobTypes("other", valid)
	if _, err := r.JobTypeList(); err == nil {
		t.Error("duplicate type accepted")
	}
}

func TestEventSubscribersAndScheduledTasksAreValidated(t *testing.T) {
	handle := func(context.Context, corecontracts.DeliveredEvent) error { return nil }
	r := New("files")
	r.EventSubscribers("files", corecontracts.EventSubscriber{Key: "files.index", Types: []string{"files.file.added"}, Handle: handle})
	r.ScheduledTasks("files", corecontracts.ScheduledTask{Key: "files.sweep", Job: "files.sweep", Cron: "0 * * * *", Scope: corecontracts.SchedulePlatform})
	if subs, err := r.EventSubscriberList(); err != nil || len(subs) != 1 {
		t.Fatalf("subscribers = %v, %v", subs, err)
	}
	if tasks, err := r.ScheduledTaskList(); err != nil || len(tasks) != 1 {
		t.Fatalf("tasks = %v, %v", tasks, err)
	}
	for name, register := range map[string]func(*Registry){
		"subscriber without types": func(r *Registry) {
			r.EventSubscribers("files", corecontracts.EventSubscriber{Key: "files.x", Handle: handle})
		},
		"duplicate subscriber": func(r *Registry) {
			r.EventSubscribers("files", corecontracts.EventSubscriber{Key: "files.x", Types: []string{"a.b"}, Handle: handle})
			r.EventSubscribers("files", corecontracts.EventSubscriber{Key: "files.x", Types: []string{"a.b"}, Handle: handle})
		},
		"task without scope": func(r *Registry) {
			r.ScheduledTasks("files", corecontracts.ScheduledTask{Key: "files.y", Job: "files.y", Cron: "* * * * *"})
		},
	} {
		r := New("files")
		register(r)
		if r.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestFilePoliciesNeedAccessDecisions(t *testing.T) {
	allow := func(context.Context, corecontracts.FileInfo) bool { return true }
	valid := corecontracts.FilePolicy{Owner: "files.library", Types: []string{"application/pdf"}, MaxBytes: 1, CanRead: allow, CanWrite: allow}
	r := New("files")
	r.FilePolicies("files", valid)
	if list, err := r.FilePolicyList(); err != nil || len(list) != 1 {
		t.Fatalf("policies = %v, %v", list, err)
	}
	noRead := valid
	noRead.CanRead = nil
	r = New("files")
	r.FilePolicies("files", noRead)
	if r.Validate() == nil {
		t.Fatal("a policy without a read decision was accepted")
	}
}

func TestSearchProvidersAreValidatedAndUnique(t *testing.T) {
	search := func(context.Context, corecontracts.SearchActor, corecontracts.SearchQuery) (corecontracts.SearchHits, error) {
		return corecontracts.SearchHits{}, nil
	}
	valid := corecontracts.SearchProvider{Kind: "feature.records", Labels: corecontracts.SearchLabels{One: "feature.record", Many: "feature.records"},
		Realm: corecontracts.SearchTenant, Ability: "sample.records.view", Search: search,
		Facets: []corecontracts.SearchFacet{{Key: "status", Label: "feature.status"}}}
	r := New("core", "feature")
	r.SearchProviders("feature", valid)
	list, err := r.SearchProviderList()
	if err != nil || len(list) != 1 || list[0].Kind != "feature.records" || list[0].Owner != "feature" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	invalid := []corecontracts.SearchProvider{
		{Kind: "Records", Labels: valid.Labels, Realm: valid.Realm, Search: search},
		{Kind: "feature.other", Labels: valid.Labels, Realm: "elsewhere", Search: search},
		{Kind: "feature.other", Labels: valid.Labels, Realm: valid.Realm},
		{Kind: "feature.other", Realm: valid.Realm, Search: search},
		{Kind: "feature.other", Labels: valid.Labels, Realm: valid.Realm, Search: search, Facets: []corecontracts.SearchFacet{{Key: "a", Label: "x"}, {Key: "a", Label: "y"}}},
		valid,
	}
	for _, p := range invalid {
		r := New("core", "feature")
		r.SearchProviders("feature", valid)
		r.SearchProviders("feature", p)
		if _, err := r.SearchProviderList(); err == nil {
			t.Fatalf("accepted %q", p.Kind)
		}
	}
}

func TestSequencesAreValidatedOwnedAndUnique(t *testing.T) {
	valid := corecontracts.SequenceDefinition{Key: "numbering.reference", Label: "numbering.sequence_reference", Format: "{prefix}{seq:5}",
		Reset: corecontracts.SequenceResetNone, Scope: corecontracts.SequenceScopeTenant}
	r := New("core", "numbering")
	unit := valid
	unit.Key, unit.Scope = "numbering.desk", corecontracts.SequenceScopeUnit
	r.Sequences("numbering", valid, unit)
	if list, err := r.SequenceList(); err != nil || len(list) != 2 || list[0].Key != "numbering.reference" || list[1].Key != "numbering.desk" {
		t.Fatalf("sequences = %v, %v", list, err)
	}
	for name, change := range map[string]func(*corecontracts.SequenceDefinition){
		"another owner's key": func(d *corecontracts.SequenceDefinition) { d.Key = "billing.invoices" },
		"no name":             func(d *corecontracts.SequenceDefinition) { d.Key = "numbering" },
		"no label":            func(d *corecontracts.SequenceDefinition) { d.Label = "" },
		"no format":           func(d *corecontracts.SequenceDefinition) { d.Format = "" },
		"unknown reset":       func(d *corecontracts.SequenceDefinition) { d.Reset = "weekly" },
		"unknown scope":       func(d *corecontracts.SequenceDefinition) { d.Scope = "user" },
	} {
		d := valid
		change(&d)
		r := New("core", "numbering")
		r.Sequences("numbering", d)
		if r.Validate() == nil {
			t.Fatalf("%s: accepted %+v", name, d)
		}
	}
	r = New("core", "numbering")
	r.Sequences("numbering", valid)
	r.Sequences("numbering", valid)
	if r.Validate() == nil {
		t.Fatal("a duplicate sequence was accepted")
	}
	r = New("core")
	r.Sequences("numbering", valid)
	if r.Validate() == nil {
		t.Fatal("an unknown owner was accepted")
	}
}

func TestTenantPermissionsAreValidatedOwnedAndUnique(t *testing.T) {
	valid := corecontracts.PermissionDefinition{Name: "directory.people.view", Module: "directory", Description: "View people"}
	r := New("core", "directory", "files")
	r.TenantPermissions("files", corecontracts.PermissionDefinition{Name: "files.files.view", Module: "files", Description: "View files"})
	r.TenantPermissions("directory", valid)
	if list, err := r.TenantPermissionList(); err != nil || len(list) != 2 || list[0].Name != "directory.people.view" || list[1].Name != "files.files.view" {
		t.Fatalf("tenant permissions = %v, %v", list, err)
	}
	for name, change := range map[string]func(*corecontracts.PermissionDefinition){
		"another owner's name": func(d *corecontracts.PermissionDefinition) { d.Name = "files.people.view" },
		"another owner module": func(d *corecontracts.PermissionDefinition) { d.Module = "files" },
		"two segments":         func(d *corecontracts.PermissionDefinition) { d.Name = "directory.view" },
		"four segments":        func(d *corecontracts.PermissionDefinition) { d.Name = "directory.people.all.view" },
		"landlord resource":    func(d *corecontracts.PermissionDefinition) { d.Name = "directory.platform_people.view" },
		"no description":       func(d *corecontracts.PermissionDefinition) { d.Description = " " },
		"uppercase":            func(d *corecontracts.PermissionDefinition) { d.Name = "directory.People.view" },
		"long description":     func(d *corecontracts.PermissionDefinition) { d.Description = strings.Repeat("x", 256) },
	} {
		d := valid
		change(&d)
		r := New("core", "directory")
		r.TenantPermissions("directory", d)
		if r.Validate() == nil {
			t.Fatalf("%s: accepted %+v", name, d)
		}
	}
	r = New("core", "directory")
	r.TenantPermissions("directory", valid)
	r.TenantPermissions("directory", valid)
	if r.Validate() == nil {
		t.Fatal("a duplicate tenant permission was accepted")
	}
	r = New("core")
	r.TenantPermissions("directory", valid)
	if r.Validate() == nil {
		t.Fatal("an unknown owner was accepted")
	}
}
