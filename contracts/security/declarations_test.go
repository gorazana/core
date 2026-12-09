package security_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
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

func TestDeclarationsSubmitOwnedPermissionsWithoutChangingTheirAvailability(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	security.Declarations.Add(r,
		security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view"},
		security.Permission{Name: "alpha.records.manage", Label: "alpha.permissions.manage", Available: security.InstallationOnly},
		security.Permission{Name: "alpha.records.export", Label: "alpha.permissions.export", Available: security.Everywhere},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Name != "core.permissions" || d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive the owner-keyed permission point: %#v", d)
	}
	if d.Validate == nil {
		t.Fatal("permission point must reject invalid availability during registration")
	}
	if !d.SameDefinition(security.Declarations.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	want := []security.Permission{
		{Name: "alpha.records.view", Label: "alpha.permissions.view"},
		{Name: "alpha.records.manage", Label: "alpha.permissions.manage", Available: security.InstallationOnly},
		{Name: "alpha.records.export", Label: "alpha.permissions.export", Available: security.Everywhere},
	}
	if len(r.items) != len(want) {
		t.Fatalf("registry received %d items, want all three declarations", len(r.items))
	}
	for i, item := range r.items {
		got, ok := item.(security.Permission)
		if !ok || got != want[i] {
			t.Fatalf("declaration %d = %#v, want %#v", i, item, want[i])
		}
		// Availability and translated labels do not change permission identity.
		if key := d.Key(item); key != want[i].Name {
			t.Fatalf("permission reached the registry with key %q", key)
		}
	}
}

func TestDeclarationsValidateAvailability(t *testing.T) {
	t.Parallel()
	definition := security.Declarations.Descriptor()
	if definition.Validate == nil {
		t.Fatal("permission point has no item validator")
	}
	for _, tc := range []struct {
		availability security.Availability
		valid        bool
	}{
		{security.TenantOnly, true},
		{security.InstallationOnly, true},
		{security.Everywhere, true},
		{security.Availability(3), false},
		{security.Availability(255), false},
	} {
		t.Run(fmt.Sprint(tc.availability), func(t *testing.T) {
			permission := security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view", Available: tc.availability}
			err := definition.Validate("alpha", permission)
			if tc.valid {
				if err != nil {
					t.Fatalf("valid availability was rejected: %v", err)
				}
			} else if !errs.Is(err, "core.permissions.invalid_availability") || errs.KindOf(err) != errs.Invalid {
				t.Fatalf("invalid availability was not classified: %v", err)
			}
		})
	}
	if (security.Permission{}).Available != security.TenantOnly || security.TenantOnly != 0 || security.InstallationOnly != 1 || security.Everywhere != 2 {
		t.Fatal("availability values changed the default tenant catalogue")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestDeclarationsLookUpPermissionsByExactName(t *testing.T) {
	t.Parallel()
	s := source{
		"core.permissions": {
			{Owner: "alpha", Item: security.Permission{Name: "alpha.records.view_all", Label: "alpha.permissions.view_all", Available: security.Everywhere}},
			{Owner: "alpha", Item: security.Permission{Name: "alpha.records.view", Label: "alpha.permissions.view"}},
			{Owner: "beta", Item: security.Permission{Name: "beta.installation.manage", Label: "beta.permissions.manage", Available: security.InstallationOnly}},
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
	if len(owned) != 1 || owned[0] != (security.Permission{Name: "beta.installation.manage", Label: "beta.permissions.manage", Available: security.InstallationOnly}) {
		t.Fatalf("installation permission owner or declaration changed: %#v", owned)
	}
}

func TestDeclarationsValidateNameAgainstContributingModule(t *testing.T) {
	t.Parallel()
	validate := security.Declarations.Descriptor().Validate
	long := "alpha.records." + strings.Repeat("a", 100-len("alpha.records."))
	for _, tc := range []struct {
		owner, name string
		valid       bool
	}{
		{"alpha", "alpha.records.view", true},
		{"alpha", long, true},
		{"alpha", long + "a", false},
		{"alpha", "beta.records.view", false},
		{"alpha", "alpha.records", false},
		{"alpha", "alpha.records.view.all", false},
		{"alpha", "Alpha.records.view", false},
		{"alpha", "alpha.records-x.view", false},
		{"Alpha", "Alpha.records.view", false},
	} {
		err := validate(tc.owner, security.Permission{Name: tc.name, Label: "alpha.permissions.view"})
		if tc.valid != (err == nil) {
			t.Errorf("%s/%s: err = %v, want valid %v", tc.owner, tc.name, err, tc.valid)
		}
		if !tc.valid && (!errs.Is(err, "core.permissions.invalid_name") || errs.KindOf(err) != errs.Invalid) {
			t.Errorf("%s/%s: error not classified: %v", tc.owner, tc.name, err)
		}
	}
}
