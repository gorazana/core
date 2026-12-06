package notify_test

import (
	"testing"

	"github.com/gorazana/core/contracts/notify"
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
	notify.Types.Add(r,
		notify.Type{Name: "alpha.ready", Label: "alpha.labels.ready"},
		notify.Type{Name: "alpha.ready", Label: "alpha.labels.updated"},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive an owner-keyed definition: %#v", d)
	}
	if !d.SameDefinition(notify.Types.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	if len(r.items) != 2 {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	for _, item := range r.items {
		if got := d.Key(item); got != "alpha.ready" {
			t.Fatalf("duplicate notification name reached the registry as %q", got)
		}
	}
	if d.Key(nil) != "" || d.Key("alpha.ready") != "" || d.Key(notify.Type{}) != "" {
		t.Fatal("an invalid item produced a registration key")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestTypesReadTheNotificationCatalogueByNameAndOwner(t *testing.T) {
	t.Parallel()
	s := source{
		"core.notifications": {
			{Owner: "beta", Item: notify.Type{Name: "beta.ready", Label: "beta.labels.ready"}},
			{Owner: "alpha", Item: notify.Type{Name: "alpha.ready", Label: "alpha.labels.ready"}},
		},
	}
	got, found := notify.Types.Get(s, "alpha.ready")
	if !found || got != (notify.Type{Name: "alpha.ready", Label: "alpha.labels.ready"}) {
		t.Fatalf("notification type = %#v, %v", got, found)
	}
	owned := notify.Types.ByOwner(s, "beta")
	if len(owned) != 1 || owned[0] != (notify.Type{Name: "beta.ready", Label: "beta.labels.ready"}) {
		t.Fatalf("owned notification types = %#v", owned)
	}
}
