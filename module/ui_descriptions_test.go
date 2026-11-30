package module

import (
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/ui"
)

type describedModule struct{ id, describedID string }

func (m describedModule) Name() string                            { return m.id }
func (m describedModule) Providers() []foundation.ServiceProvider { return nil }
func (m describedModule) UIDescriptions() ui.Module {
	return ui.Module{ID: ui.ModuleID(m.describedID), Version: "0.1.0"}
}

func TestUIContributionsRequireTheirRegisteredOwner(t *testing.T) {
	for _, item := range []describedModule{{"access", "billing"}, {"unknown", "unknown"}} {
		r := New("core", "access")
		if err := r.CollectUIDescriptions([]Module{item}); err == nil {
			t.Fatalf("accepted UI declaration by %s for %s", item.id, item.describedID)
		}
	}
	r := New("core", "access")
	if err := r.CollectUIDescriptions([]Module{describedModule{"access", "access"}}); err != nil {
		t.Fatal(err)
	}
	r.UIDescriptions("access", ui.Module{ID: "access", Version: "0.1.0"})
	if err := r.Validate(); err == nil {
		t.Fatal("accepted two description sets for the same module")
	}
}

func TestUIInputsAreCollectedOnlyAfterRoutesAndFinalization(t *testing.T) {
	r := New("core", "access")
	if err := r.CollectUIDescriptions([]Module{describedModule{"access", "access"}}); err != nil {
		t.Fatal(err)
	}
	r.ObservePermissions([]corecontracts.PermissionDefinition{{Name: "access.read", Module: "access"}})
	r.TenantPermissions("access", corecontracts.PermissionDefinition{Name: "access.members.write", Module: "access", Description: "Write members"})
	r.UIRoutes("access", UIRoute{Key: "access.show"})
	if _, err := r.UIInputs(); err == nil {
		t.Fatal("allowed compilation before named routes were gathered")
	}
	app := &runtimeApp{}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if err := r.collectNamedRoutes(&routeTable{infos: []contractshttp.Info{
		info("GET|HEAD", "/members/{key}", "access.show"),
		info("POST", "/members", "access.create"),
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.UIInputs(); err == nil {
		t.Fatal("allowed compilation before finalization")
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	inputs, err := r.UIInputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs.Modules) != 1 || inputs.Modules[0].ID != "access" || len(inputs.Permissions) != 2 {
		t.Fatalf("missing authoritative module/permission registrations: %+v", inputs)
	}
	if len(inputs.Routes) != 2 || inputs.Routes[0].Name != "access.create" || inputs.Routes[0].Exposed ||
		inputs.Routes[1].Name != "access.show" || !inputs.Routes[1].Exposed || inputs.Routes[1].Method != "GET" {
		t.Fatalf("UI route snapshot lost registration or explicit exposure: %+v", inputs.Routes)
	}
	inputs.Routes[1].Parameters[0] = "changed"
	next, err := r.UIInputs()
	if err != nil || next.Routes[1].Parameters[0] != "key" {
		t.Fatalf("UI route snapshot mutated registry: %+v, %v", next, err)
	}
}

func TestUIDescriptionsStayOptionalAndFreezeWithModuleRegistry(t *testing.T) {
	r := New("core")
	if err := r.CollectUIDescriptions([]Module{Definition{Key: "core"}}); err != nil {
		t.Fatal(err)
	}
	app := &runtimeApp{}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	inputs, err := r.UIInputs()
	if err != nil || len(inputs.Modules) != 0 {
		t.Fatalf("legacy modules require UI: %+v, %v", inputs, err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("accepted descriptions after registry freeze")
		}
	}()
	r.UIDescriptions("core", ui.Module{ID: "core", Version: "0.1.0"})
}
