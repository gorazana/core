package authz

import (
	"context"
	"fmt"
	"testing"

	"github.com/goravel/framework/auth/access"
	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type registrationGrants map[uint]map[string]bool

func (g registrationGrants) Allows(_ context.Context, userID uint, permission string) (bool, error) {
	return g[userID][permission], nil
}

func permissionsFixture(t *testing.T, owners ...string) foundation.Application {
	t.Helper()
	app := fakes.App(t)
	installed := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, owner := range owners {
		if owner == "core" {
			continue
		}
		installed = append(installed, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.8.0","title":%q,"summary":%q}`, owner, "example.test/"+owner, owner+".title", owner+".summary"))))
	}
	r := module.NewRegistry(installed...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestRegisterPermissionsRejectsInvalidBatchBeforeChangingGate(t *testing.T) {
	for _, test := range []struct {
		name       string
		owner      string
		definition security.Permission
	}{
		{"missing name", "standalone", security.Permission{}},
		{"two segments", "standalone", security.Permission{Name: "standalone.view"}},
		{"foreign owner", "foreign", security.Permission{Name: "standalone.records.view"}},
		{"missing owner", "", security.Permission{Name: "standalone.records.view"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := permissionsFixture(t, "standalone")
			gate := access.NewGate(context.Background())
			valid := security.Permission{Name: "standalone.records.update"}
			for _, ability := range []string{valid.Name, test.definition.Name} {
				gate.Define(ability, func(context.Context, map[string]any) contractsaccess.Response {
					return access.NewDenyResponse("existing policy")
				})
			}
			grants := registrationGrants{7: {valid.Name: true, test.definition.Name: true}}
			err := RegisterPermissions(app, gate, test.owner, []security.Permission{valid, test.definition}, func(context.Context) (uint, error) { return 7, nil }, grants, &countingLog{})
			if errs.KindOf(err) != errs.Invalid {
				t.Fatalf("invalid permission batch error = %v", err)
			}
			for _, ability := range []string{valid.Name, test.definition.Name} {
				result := gate.Inspect(ability, nil)
				if result.Allowed() || result.Message() != "existing policy" {
					t.Errorf("rejected batch changed %q: allowed=%v message=%q", ability, result.Allowed(), result.Message())
				}
			}
		})
	}
}

func TestRegisterPermissionsAllowsRepeatedSameOwnerInstallation(t *testing.T) {
	app := permissionsFixture(t, "standalone")
	gate := access.NewGate(context.Background())
	// The owner is installed explicitly; Gate registration needs no seed label.
	definitions := []security.Permission{{Name: "standalone.records.view"}}
	grants := registrationGrants{7: {"standalone.records.view": true}}
	if err := RegisterPermissions(app, gate, "standalone", definitions, func(context.Context) (uint, error) { return 7, nil }, grants, &countingLog{}); err != nil {
		t.Fatal(err)
	}
	if !gate.Allows("standalone.records.view", nil) {
		t.Fatal("valid standalone permission did not grant access")
	}
	// Landlord and tenant installation can bind the same owned ability to the
	// appropriate identity resolver; the replacement still requires its grant.
	if err := RegisterPermissions(app, gate, "standalone", definitions, func(context.Context) (uint, error) { return 9, nil }, grants, &countingLog{}); err != nil {
		t.Fatal(err)
	}
	if gate.Allows("standalone.records.view", nil) {
		t.Fatal("repeated installation retained the previous identity's grant")
	}
}

func TestRegisterPermissionsReadsOnlyItsOwningApplication(t *testing.T) {
	installed, absent := permissionsFixture(t, "standalone"), permissionsFixture(t)
	grants := registrationGrants{7: {"standalone.records.view": true}}
	for _, test := range []struct {
		app  foundation.Application
		want bool
	}{{installed, true}, {absent, false}} {
		gate := access.NewGate(context.Background())
		if err := RegisterPermissions(test.app, gate, "standalone", []security.Permission{{Name: "standalone.records.view"}}, func(context.Context) (uint, error) { return 7, nil }, grants, &countingLog{}); err != nil {
			t.Fatal(err)
		}
		if got := gate.Allows("standalone.records.view", nil); got != test.want {
			t.Fatalf("application allow=%v, want %v", got, test.want)
		}
	}
}
