package search_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gorazana/core/contracts/search"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/kernel/subject"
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

func TestProvidersSubmitOwnedNamesForRegistryValidation(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	search.Providers.Add(r,
		search.Provider{Name: "alpha.records", Kinds: []string{"alpha.record"}},
		search.Provider{Name: "alpha.records", Kinds: []string{"alpha.other"}},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("registry did not receive an owner-keyed definition: %#v", d)
	}
	if !d.SameDefinition(search.Providers.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	if len(r.items) != 2 {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	for _, item := range r.items {
		if got := d.Key(item); got != "alpha.records" {
			t.Fatalf("duplicate provider name reached the registry as %q", got)
		}
	}
	if d.Key(nil) != "" || d.Key("alpha.records") != "" || d.Key(search.Provider{}) != "" {
		t.Fatal("an invalid item produced a registration key")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestProvidersPreserveTheDeclaredSearchCallback(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cause := errors.New("search source unavailable")
	called := 0
	provider := search.Provider{
		Name:       "alpha.records",
		Kinds:      []string{"alpha.record"},
		Permission: "alpha.records.view",
		Search: func(got context.Context, q search.Query) ([]search.Hit, error) {
			called++
			if got != ctx || q != (search.Query{Text: "example", Limit: 4}) {
				t.Fatalf("search input = %v, %#v", got, q)
			}
			return []search.Hit{{
				Subject: subject.Ref{Module: "alpha", Type: "record", ID: "7", Tenant: 3},
				Label:   "Example", Detail: "Matching record", Score: 0.8,
			}}, cause
		},
	}
	r := new(registrar)
	search.Providers.Add(r, provider)
	if called != 0 || len(r.items) != 1 {
		t.Fatal("registration must pass the callback to the registry without executing it")
	}
	s := source{"core.search": {{Owner: "alpha", Item: r.items[0]}}}
	got, found := search.Providers.Get(s, "alpha.records")
	if !found || got.Name != "alpha.records" || got.Permission != "alpha.records.view" || !reflect.DeepEqual(got.Kinds, []string{"alpha.record"}) || got.Search == nil {
		t.Fatalf("search provider = %#v, %v", got, found)
	}
	if len(search.Providers.ByOwner(s, "beta")) != 0 || len(search.Providers.ByOwner(s, "alpha")) != 1 {
		t.Fatal("provider ownership was lost")
	}
	hits, err := got.Search(ctx, search.Query{Text: "example", Limit: 4})
	want := []search.Hit{{
		Subject: subject.Ref{Module: "alpha", Type: "record", ID: "7", Tenant: 3},
		Label:   "Example", Detail: "Matching record", Score: 0.8,
	}}
	if called != 1 || !errors.Is(err, cause) || !reflect.DeepEqual(hits, want) {
		t.Fatalf("search result = %#v, %v (calls %d)", hits, err, called)
	}
}
