package audit_test

import (
	"testing"

	"github.com/gorazana/core/contracts/audit"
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

func TestTypesSubmitOwnedNamesForRegistryValidation(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	audit.Types.Add(r,
		audit.Type{Name: "alpha.recorded", Version: 1},
		audit.Type{Name: "alpha.recorded", Version: 2},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive an owner-keyed definition: %#v", d)
	}
	if !d.SameDefinition(audit.Types.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	if len(r.items) != 2 {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	for _, item := range r.items {
		if got := d.Key(item); got != "alpha.recorded" {
			t.Fatalf("duplicate audit name reached the registry as %q", got)
		}
	}
	if d.Key(nil) != "" || d.Key("alpha.recorded") != "" || d.Key(audit.Type{}) != "" {
		t.Fatal("an invalid item produced a registration key")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestTypesReadTheAuditCatalogueByNameAndOwner(t *testing.T) {
	t.Parallel()
	s := source{
		"core.audit": {
			{Owner: "beta", Item: audit.Type{Name: "beta.recorded", Version: 3}},
			{Owner: "alpha", Item: audit.Type{Name: "alpha.recorded", Version: 2}},
		},
	}
	got, found := audit.Types.Get(s, "alpha.recorded")
	if !found || got != (audit.Type{Name: "alpha.recorded", Version: 2}) {
		t.Fatalf("audit type = %#v, %v", got, found)
	}
	owned := audit.Types.ByOwner(s, "beta")
	if len(owned) != 1 || owned[0] != (audit.Type{Name: "beta.recorded", Version: 3}) {
		t.Fatalf("owned audit types = %#v", owned)
	}
}
