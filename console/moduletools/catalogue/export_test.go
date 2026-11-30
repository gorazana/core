package catalogue

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

func exportFixture(key string) module.ModuleSnapshot {
	return module.ModuleSnapshot{
		Key:        key,
		Metadata:   module.CatalogueMetadata{Area: "records", Version: "1.0.0", Starter: ">=1.0.0", DefaultGroup: "records", Summary: "A synthetic test module.", Vocabulary: "neutral", Retainable: true},
		Catalogues: []module.CatalogueSnapshot{{Namespace: key, Title: strings.ToUpper(key)}},
	}
}

func TestBuildManifestsUsesLiveOwnershipAndSeparatesOptionalDependencies(t *testing.T) {
	a, b, c := exportFixture("alpha"), exportFixture("beta"), exportFixture("gamma")
	a.Metadata.Launcher = []string{"alpha"}
	a.Metadata.Env = []module.EnvironmentVariable{{Name: "ALPHA_FLAG", Default: json.RawMessage("false")}, {Name: "ALPHA_KEY", Secret: true}}
	a.Metadata.RuntimeRequires = []string{"beta.runtime"}
	a.Metadata.SoftBindings = []string{"gamma.soft", "uninstalled.port", "beta.optional"}
	a.Metadata.LandlordTables = []string{"alpha_parent", "alpha_child"}
	a.Providers = []module.ProviderSnapshot{
		{Bindings: []string{"alpha.service"}, Dependencies: []string{"orm", "beta.service"}},
		{Optional: true, Dependencies: []string{"gamma.service", "alpha.service"}, OptionalBindings: []string{"gamma.service"}},
	}
	b.Providers = []module.ProviderSnapshot{{Bindings: []string{"beta.service", "beta.runtime", "beta.optional"}}}
	c.Providers = []module.ProviderSnapshot{{Bindings: []string{"gamma.service", "gamma.soft"}}}
	a.Migrations = []module.MigrationSnapshot{{Signature: "z_parent", Phase: module.IdentityMigrations}, {Signature: "a_child", Phase: module.FeatureMigrations}}
	a.TenantMigrations = []module.TenantMigrationSnapshot{{Signature: "tenant_create", Tables: []corecontracts.TenantTableDefinition{{Name: "alpha_tenant_parent"}, {Name: "alpha_tenant_child"}}}}
	a.Seeders = []module.SeederSnapshot{{Signature: "AlphaPermissions", Phase: module.CatalogueSeeds}, {Signature: "AlphaDemo", Phase: module.DemoSeeds}}
	a.Permissions = []corecontracts.PermissionDefinition{{Name: "alpha.records.view", Module: "alpha"}}
	a.Routes = []module.RouteSnapshot{{Path: "/alpha", Method: "GET|HEAD"}, {Path: "/alpha", Method: "POST"}, {Path: "/api/alpha", Method: "GET|HEAD"}, {Path: "/api/admin/alpha", Method: "POST"}}
	got, err := BuildManifests([]module.ModuleSnapshot{{Key: "core"}, a, b, c}, []corecontracts.WorkspaceApp{{Key: "alpha", Icon: "alpha"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Key != "alpha" {
		t.Fatalf("module order or core filtering: %+v", got)
	}
	m := got[0]
	if !reflect.DeepEqual(m.Requires.Modules, []string{"beta"}) || !reflect.DeepEqual(m.Requires.Bindings, []string{"beta.runtime", "beta.service", "orm"}) || !reflect.DeepEqual(m.Enhances.Modules, []string{"gamma"}) || !reflect.DeepEqual(m.Enhances.Bindings, []string{"beta.optional", "gamma.service", "gamma.soft", "uninstalled.port"}) {
		t.Fatalf("dependency classes: requires=%+v enhances=%+v", m.Requires, m.Enhances)
	}
	if m.Title != "ALPHA" || m.Catalogue != "alpha" || !reflect.DeepEqual(m.Icons, []string{"alpha"}) || !reflect.DeepEqual(m.Migrations.Landlord, []string{"z_parent", "a_child"}) || !reflect.DeepEqual(m.Tables.Tenant, []string{"alpha_tenant_parent", "alpha_tenant_child"}) {
		t.Fatalf("live fields or lifecycle order: %+v", m)
	}
	if !reflect.DeepEqual(m.Seeders.Required, []string{"AlphaPermissions"}) || !reflect.DeepEqual(m.Seeders.Demo, []string{"AlphaDemo"}) || !reflect.DeepEqual(m.Routes.Web, []string{"/alpha"}) || !reflect.DeepEqual(m.Routes.API, []string{"/api/alpha"}) || !reflect.DeepEqual(m.Routes.Admin, []string{"/api/admin/alpha"}) {
		t.Fatalf("realm/classification: %+v", m)
	}
	encoded, err := json.Marshal(got)
	if err != nil || strings.Contains(string(encoded), ":null") {
		t.Fatalf("empty collections must export as arrays: %s %v", encoded, err)
	}
	if string(m.Env[0].Default) != "false" || m.Env[1].Default != nil {
		t.Fatal("literal false or omitted secret default was lost")
	}
	m.Env[0].Default[0] = 'x'
	if string(a.Metadata.Env[0].Default) != "false" {
		t.Fatal("export aliases input metadata")
	}
}

func TestBuildManifestsRejectsMissingOrAmbiguousEvidence(t *testing.T) {
	for name, change := range map[string]func(*module.ModuleSnapshot, *[]corecontracts.WorkspaceApp){
		"missing catalogue": func(s *module.ModuleSnapshot, _ *[]corecontracts.WorkspaceApp) { s.Catalogues = nil },
		"foreign catalogue": func(s *module.ModuleSnapshot, _ *[]corecontracts.WorkspaceApp) { s.Catalogues[0].Namespace = "other" },
		"missing launcher": func(s *module.ModuleSnapshot, _ *[]corecontracts.WorkspaceApp) {
			s.Metadata.Launcher = []string{"alpha"}
		},
		"placeholder launcher": func(s *module.ModuleSnapshot, apps *[]corecontracts.WorkspaceApp) {
			s.Metadata.Launcher = []string{"alpha"}
			*apps = []corecontracts.WorkspaceApp{{Key: "alpha", Icon: "alpha", Placeholder: true}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := exportFixture("alpha")
			var apps []corecontracts.WorkspaceApp
			change(&s, &apps)
			if _, err := BuildManifests([]module.ModuleSnapshot{s}, apps); err == nil || !strings.Contains(err.Error(), "alpha") {
				t.Fatalf("missing evidence was accepted or not attributed: %v", err)
			}
		})
	}
}

func TestBuildManifestsPreservesIndependentTargetAndSyncMetadata(t *testing.T) {
	s := exportFixture("native")
	s.Metadata.Kind = "target"
	s.Metadata.Target.Files = []module.TargetFileMetadata{{Source: "stubs/main", Destination: "cmd/native/main.go", Template: true}}
	s.Metadata.Sync.Entities = []module.SyncEntityMetadata{{Key: "notes", IDField: "id", RevisionField: "revision", ConflictPolicy: "manual"}}
	manifests, err := BuildManifests([]module.ModuleSnapshot{s}, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := manifests[0]
	if m.Kind != "target" || !reflect.DeepEqual(m.Target, s.Metadata.Target) || !reflect.DeepEqual(m.Sync, s.Metadata.Sync) {
		t.Fatalf("lost metadata: %+v", m)
	}
	m.Target.Files[0].Destination = "cmd/changed/main.go"
	m.Sync.Entities[0].ConflictPolicy = "server_wins"
	if s.Metadata.Target.Files[0].Destination != "cmd/native/main.go" || s.Metadata.Sync.Entities[0].ConflictPolicy != "manual" {
		t.Fatal("export aliases descriptor metadata")
	}
}
