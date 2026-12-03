package entitlement_test

import (
	"testing"

	"github.com/gorazana/core/contracts/entitlement"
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

func TestFeaturesSubmitOwnedKeysForRegistryValidation(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	entitlement.Features.Add(r,
		entitlement.Feature{Key: "alpha.enabled", Label: "alpha.labels.enabled", Default: false},
		entitlement.Feature{Key: "alpha.enabled", Label: "alpha.labels.updated", Default: true},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive an owner-keyed definition: %#v", d)
	}
	if !d.SameDefinition(entitlement.Features.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	if len(r.items) != 2 {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	for _, item := range r.items {
		if got := d.Key(item); got != "alpha.enabled" {
			t.Fatalf("duplicate feature key reached the registry as %q", got)
		}
	}
	if d.Key(nil) != "" || d.Key("alpha.enabled") != "" || d.Key(entitlement.Feature{}) != "" {
		t.Fatal("an invalid item produced a registration key")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestFeaturesReadDefaultsByKeyAndOwner(t *testing.T) {
	t.Parallel()
	s := source{
		"core.features": {
			{Owner: "beta", Item: entitlement.Feature{Key: "beta.enabled", Label: "beta.labels.enabled", Default: true}},
			{Owner: "alpha", Item: entitlement.Feature{Key: "alpha.enabled", Label: "alpha.labels.enabled", Default: false}},
		},
	}
	got, found := entitlement.Features.Get(s, "alpha.enabled")
	if !found || got != (entitlement.Feature{Key: "alpha.enabled", Label: "alpha.labels.enabled", Default: false}) {
		t.Fatalf("feature = %#v, %v", got, found)
	}
	owned := entitlement.Features.ByOwner(s, "beta")
	if len(owned) != 1 || owned[0] != (entitlement.Feature{Key: "beta.enabled", Label: "beta.labels.enabled", Default: true}) {
		t.Fatalf("owned features = %#v", owned)
	}
}
