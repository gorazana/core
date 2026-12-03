package security_test

import (
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/extension"
)

type registrar struct {
	point extension.Descriptor
	items []any
}

func (*registrar) Owner() string { return "alpha" }
func (r *registrar) Contribute(point extension.Descriptor, items []any) {
	r.point = point
	r.items = append(r.items, items...)
}

func TestDeclarationsSubmitOwnedPermissionsWithoutChangingTheirScope(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	security.Declarations.Add(r,
		security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view"},
		security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.installation_view", Installation: true},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Name != "core.permissions" || d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive the owner-keyed permission point: %#v", d)
	}
	if !d.SameDefinition(security.Declarations.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	want := []security.Permission{
		{Name: "alpha.records.view", Label: "alpha.permissions.view"},
		{Name: "alpha.records.view", Label: "alpha.permissions.installation_view", Installation: true},
	}
	if len(r.items) != len(want) {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	for i, item := range r.items {
		got, ok := item.(security.Permission)
		if !ok || got != want[i] {
			t.Fatalf("declaration %d = %#v, want %#v", i, item, want[i])
		}
		// Scope and translated labels do not change the permission identity.
		if key := d.Key(item); key != "alpha.records.view" {
			t.Fatalf("permission reached the registry with key %q", key)
		}
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestDeclarationsLookUpPermissionsByExactName(t *testing.T) {
	t.Parallel()
	s := source{
		"core.permissions": {
			{Owner: "alpha", Item: security.Permission{Name: "alpha.records.view_all", Label: "alpha.permissions.view_all", Installation: true}},
			{Owner: "alpha", Item: security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view"}},
			{Owner: "beta", Item: security.Permission{Name: "beta.installation.manage", Label: "beta.permissions.manage", Installation: true}},
		},
	}
	got, found := security.Declarations.Get(s, "alpha.records.view")
	want := security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view"}
	if !found || got != want {
		t.Fatalf("permission = %#v, %v; want %#v", got, found, want)
	}
	for _, key := range []string{"alpha.records", "alpha.permissions.view", "ALPHA.records.view", "missing.records.view"} {
		if got, found := security.Declarations.Get(s, key); found {
			t.Errorf("lookup %q returned %#v without an exact permission name", key, got)
		}
	}
	owned := security.Declarations.ByOwner(s, "beta")
	if len(owned) != 1 || owned[0] != (security.Permission{Name: "beta.installation.manage", Label: "beta.permissions.manage", Installation: true}) {
		t.Fatalf("installation permission owner or declaration changed: %#v", owned)
	}
}
