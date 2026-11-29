package module

import (
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
)

func TestConfigWriteClaimsRespectOwnerPaths(t *testing.T) {
	r := New("core", "alpha", "beta", "access", "notifications")
	r.SetDescriptors([]Module{
		Definition{Key: "alpha", Catalogue: CatalogueMetadata{LegacyNames: []string{"oldroot", "app", "auth"}}},
		Definition{Key: "beta"},
		Definition{Key: "access", Catalogue: CatalogueMetadata{LegacyNames: []string{"auth"}}},
		Definition{Key: "notifications"},
	})
	for _, tc := range []struct{ owner, key, claim string }{
		{"alpha", "alpha.enabled", "alpha"},
		{"alpha", "ALPHA.Enabled", "alpha"},
		{"alpha", "oldroot.enabled", "oldroot"},
		{"alpha", "database.connections.alpha.database", "database.connections.alpha"},
		{"alpha", "DATABASE.connections.Mixed.Driver", "database.connections.mixed"},
		{"core", "database.connections.sqlite.database", "database.connections.sqlite"},
		{"notifications", "http.clients.notifications.timeout", "http.clients.notifications"},
		{"core", "http.clients.default.timeout", "http.clients.default"},
		{"access", "auth", "auth"},
		{"access", "auth.guards.web", "auth"},
		{"core", "app.name", "app"},
		{"core", "APP_KEY", "app_key"},
	} {
		claim, err := r.ConfigWriteClaim(tc.owner, tc.key)
		if err != nil || claim != tc.claim {
			t.Errorf("%s writing %s: claim=%q, error=%v; want %q", tc.owner, tc.key, claim, err, tc.claim)
		}
	}
	for _, tc := range []struct{ owner, key string }{
		{"alpha", "beta.enabled"}, {"core", "alpha.enabled"},
		{"core", "ALPHA.Enabled"}, {"core", "Auth.Guards.web"},
		{"alpha", "app.name"}, {"alpha", "auth.guards.web"}, {"core", "auth.guards.web"},
		{"alpha", "http.clients.beta.timeout"}, {"alpha", "database.default"},
		{"alpha", "database.connections"}, {"alpha", "alpha_other.enabled"},
		{"unknown", "unknown.value"}, {"alpha", "alpha..value"}, {"alpha", ""},
	} {
		if claim, err := r.ConfigWriteClaim(tc.owner, tc.key); err == nil {
			t.Errorf("%s writing %s acquired %q", tc.owner, tc.key, claim)
		}
	}
}

func TestDescriptorBindingsAndLauncherNamesHaveOneOwner(t *testing.T) {
	for _, tc := range []struct {
		name       string
		definition Definition
	}{
		{"foreign binding", Definition{Key: "alpha", Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"beta.service"}}}}}},
		{"foreign launcher", Definition{Key: "alpha", Catalogue: CatalogueMetadata{Launcher: []string{"beta"}}}},
		{"overlapping launcher", Definition{Key: "alpha", Catalogue: CatalogueMetadata{Launcher: []string{"alphabeta"}}}},
		{"duplicate launcher", Definition{Key: "alpha", Catalogue: CatalogueMetadata{Launcher: []string{"alpha", "alpha"}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New("alpha", "beta")
			r.SetDescriptors([]Module{tc.definition})
			if err := r.Validate(); err == nil {
				t.Fatal("invalid declaration accepted")
			}
		})
	}
	r := New("alpha")
	r.SetDescriptors([]Module{Definition{Key: "alpha", Catalogue: CatalogueMetadata{Launcher: []string{"alpha", "alpha-tools", "legacy"}, LegacyNames: []string{"legacy", "old.service"}}, Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"old.service"}}}}}})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"alpha", "alpha-tools", "legacy"} {
		if err := r.ValidateWorkspaceApp(corecontracts.WorkspaceApp{Key: key}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.ValidateWorkspaceApp(corecontracts.WorkspaceApp{Key: "unclaimed"}); err == nil {
		t.Fatal("undeclared live launcher accepted")
	}
	if err := r.ValidateWorkspaceApp(corecontracts.WorkspaceApp{Key: "planned", Placeholder: true}); err != nil {
		t.Fatal(err)
	}
}
