package extension_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/extension"
)

type item struct {
	Key   string
	Value string
}

type recordedRegistration struct {
	point extension.Descriptor
	items []any
}

type registrar struct {
	owner         string
	registrations []recordedRegistration
}

func (r *registrar) Owner() string { return r.owner }

func (r *registrar) Contribute(point extension.Descriptor, items []any) {
	r.registrations = append(r.registrations, recordedRegistration{point: point, items: items})
}

type source map[string][]extension.Contribution

func (s source) Contributions(point string) []extension.Contribution { return s[point] }

type pointerSource struct{ values []extension.Contribution }

func (s *pointerSource) Contributions(string) []extension.Contribution { return s.values }

func TestDefineKeyRules(t *testing.T) {
	key := func(v item) string { return v.Key }
	for _, tt := range []struct {
		name string
		opt  extension.Options[item]
		keys extension.KeyRule
	}{
		{"owner default", extension.Options[item]{Key: key}, extension.OwnerKeys},
		{"shared", extension.Options[item]{Key: key, Keys: extension.SharedKeys}, extension.SharedKeys},
		{"unkeyed", extension.Options[item]{Keys: extension.Unkeyed}, extension.Unkeyed},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := extension.Define("core.data.sources", tt.opt)
			d := p.Descriptor()
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			if p.Name() != "core.data.sources" || d.Name != "core.data.sources" || d.Keys != tt.keys {
				t.Fatalf("definition = %#v, name = %q", d, p.Name())
			}
			if d.Validate != nil {
				t.Fatal("omitted validation must stay optional")
			}
			if tt.keys == extension.Unkeyed {
				if d.Key != nil {
					t.Fatal("unkeyed point has a key callback")
				}
			} else if d.Key == nil || d.Key(item{Key: "other.name"}) != "other.name" {
				t.Fatal("typed key extraction failed; ownership belongs to the registry")
			}
		})
	}
}

func TestDefineRecordsMalformedNamesAndOptions(t *testing.T) {
	key := func(v item) string { return v.Key }
	for _, name := range []string{
		"", "core", ".items", "core.", "core..items", "Core.items", "core.Items",
		"core.item-name", "core.item name", "core.items\n", "1core.items",
		"c.items", strings.Repeat("a", 33) + ".items",
	} {
		t.Run("name/"+name, func(t *testing.T) {
			p := extension.Define(name, extension.Options[item]{Key: key})
			if p.Descriptor().Err == nil {
				t.Fatalf("accepted invalid point name %q", name)
			}
			r := &registrar{owner: "core"}
			p.Add(r, item{Key: "core.one"})
			if len(r.registrations) != 1 || r.registrations[0].point.Err == nil {
				t.Fatal("invalid definition was not delivered for boot error reporting")
			}
		})
	}
	for _, tt := range []struct {
		name string
		opt  extension.Options[item]
	}{
		{"missing owner key", extension.Options[item]{}},
		{"missing shared key", extension.Options[item]{Keys: extension.SharedKeys}},
		{"unkeyed with key", extension.Options[item]{Keys: extension.Unkeyed, Key: key}},
		{"unknown key rule", extension.Options[item]{Keys: extension.KeyRule(255), Key: key}},
	} {
		t.Run("options/"+tt.name, func(t *testing.T) {
			if d := extension.Define("core.items", tt.opt).Descriptor(); d.Err == nil {
				t.Fatal("accepted invalid options")
			}
		})
	}
}

func TestDescriptorAdaptersCheckDynamicTypesAndPreserveValidationErrors(t *testing.T) {
	denied := errors.New("item denied")
	p := extension.Define("core.items", extension.Options[*item]{
		Key: func(v *item) string { return v.Key },
		Validate: func(owner string, v *item) error {
			if owner != "alpha" || v.Value != "accepted" {
				return denied
			}
			return nil
		},
	})
	d := p.Descriptor()
	for _, value := range []any{nil, (*item)(nil), item{Key: "alpha.one"}, "wrong type"} {
		if got := d.Key(value); got != "" {
			t.Fatalf("key for invalid %T = %q", value, got)
		}
		if err := d.Validate("alpha", value); err == nil {
			t.Fatalf("validation accepted invalid %T", value)
		}
	}
	valid := &item{Key: "alpha.one", Value: "accepted"}
	if got := d.Key(valid); got != "alpha.one" {
		t.Fatalf("key = %q", got)
	}
	if err := d.Validate("alpha", valid); err != nil {
		t.Fatal(err)
	}
	if err := d.Validate("beta", valid); !errors.Is(err, denied) {
		t.Fatalf("lost validation cause: %v", err)
	}
}

func TestDescriptorCallbacksFailClosed(t *testing.T) {
	p := extension.Define("core.items", extension.Options[item]{
		Key: func(item) string { panic("broken key callback") },
		Validate: func(string, item) error {
			panic("broken validation callback")
		},
	})
	d := p.Descriptor()
	if got := d.Key(item{}); got != "" {
		t.Fatalf("panicking key callback returned %q", got)
	}
	if err := d.Validate("alpha", item{}); err == nil {
		t.Fatal("panicking validator did not return an error")
	}
	s := source{"core.items": {{Owner: "alpha", Item: item{Key: "alpha.one"}}}}
	if _, found := p.Get(s, "alpha.one"); found {
		t.Fatal("panicking key callback matched an item")
	}
	if _, found := p.Get(s, ""); found {
		t.Fatal("failed key extraction matched the empty key")
	}
}

func TestAddPassesOwnedCopiesAndLeavesValidationToRegistry(t *testing.T) {
	p := extension.Define("core.items", extension.Options[item]{
		Key: func(item) string { t.Fatal("Add must not extract keys"); return "" },
		Validate: func(string, item) error {
			t.Fatal("Add must not validate contributions")
			return nil
		},
	})
	r := &registrar{owner: "alpha"}
	input := []item{{Key: "beta.foreign"}, {Key: "beta.foreign"}}
	p.Add(r, input...)
	if len(r.registrations) != 1 {
		t.Fatalf("registrations = %d", len(r.registrations))
	}
	got := r.registrations[0]
	if got.point.Name != "core.items" || !reflect.DeepEqual(got.items, []any{item{Key: "beta.foreign"}, item{Key: "beta.foreign"}}) {
		t.Fatalf("registration = %#v", got)
	}
	input[0].Key = "alpha.changed"
	if got.items[0].(item).Key != "beta.foreign" {
		t.Fatal("Add retained the caller's slice")
	}
	got.items[1] = item{Key: "alpha.replaced"}
	if input[1].Key != "beta.foreign" {
		t.Fatal("registrar mutation changed the caller's slice")
	}
}

func TestReadsKeepSourceOrderAndDoNotExposeSourceSlices(t *testing.T) {
	p := extension.Define("core.items", extension.Options[item]{Key: func(v item) string { return v.Key }})
	s := source{
		"core.items": {
			{Owner: "beta", Item: item{Key: "beta.one", Value: "first"}},
			{Owner: "alpha", Item: "wrong type"},
			{Owner: "alpha", Item: item{Key: "alpha.one", Value: "second"}},
			{Owner: "alpha", Item: nil},
			{Owner: "alpha", Item: item{Key: "alpha.two", Value: "third"}},
		},
		"core.other": {{Owner: "alpha", Item: item{Key: "alpha.unrelated"}}},
	}
	want := []item{{Key: "beta.one", Value: "first"}, {Key: "alpha.one", Value: "second"}, {Key: "alpha.two", Value: "third"}}
	all := p.All(s)
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("All = %#v", all)
	}
	owned := p.ByOwner(s, "alpha")
	if !reflect.DeepEqual(owned, []item{{Key: "alpha.one", Value: "second"}, {Key: "alpha.two", Value: "third"}}) {
		t.Fatalf("ByOwner = %#v", owned)
	}
	if got, found := p.Get(s, "alpha.one"); !found || got != (item{Key: "alpha.one", Value: "second"}) {
		t.Fatalf("Get = %#v, %v", got, found)
	}
	if got, found := p.Get(s, "alpha.missing"); found || got != (item{}) {
		t.Fatalf("missing Get = %#v, %v", got, found)
	}
	if got := p.ByOwner(s, "alph"); len(got) != 0 {
		t.Fatalf("owner prefix matched: %#v", got)
	}
	all[0].Value = "mutated"
	owned[0].Value = "mutated"
	if got := p.All(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("returned slice mutation reached the source: %#v", got)
	}
	d := p.Descriptor()
	d.Name, d.Keys, d.Err = "core.other", extension.Unkeyed, errors.New("changed copy")
	if got := p.All(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("descriptor mutation changed the point: %#v", got)
	}
	if _, found := p.Get(s, "alpha.one"); !found {
		t.Fatal("descriptor mutation changed lookup options")
	}
}

func TestUnkeyedPreservesDuplicatesWithoutLookup(t *testing.T) {
	p := extension.Define[item]("core.items", extension.Options[item]{Keys: extension.Unkeyed})
	s := source{"core.items": {
		{Owner: "alpha", Item: item{Value: "repeat"}},
		{Owner: "alpha", Item: item{Value: "repeat"}},
	}}
	if got := p.All(s); !reflect.DeepEqual(got, []item{{Value: "repeat"}, {Value: "repeat"}}) {
		t.Fatalf("All = %#v", got)
	}
	if got, found := p.Get(s, ""); found || got != (item{}) {
		t.Fatalf("unkeyed Get = %#v, %v", got, found)
	}
}

func TestReadsSkipTypedNilContributions(t *testing.T) {
	p := extension.Define("core.items", extension.Options[*item]{Key: func(v *item) string { return v.Key }})
	valid := &item{Key: "alpha.valid"}
	s := source{"core.items": {
		{Owner: "alpha", Item: (*item)(nil)},
		{Owner: "alpha", Item: "wrong type"},
		{Owner: "alpha", Item: nil},
		{Owner: "alpha", Item: valid},
	}}
	if got := p.All(s); !reflect.DeepEqual(got, []*item{valid}) {
		t.Fatalf("All = %#v", got)
	}
	if got := p.ByOwner(s, "alpha"); !reflect.DeepEqual(got, []*item{valid}) {
		t.Fatalf("ByOwner = %#v", got)
	}
	if got, found := p.Get(s, "alpha.valid"); !found || got != valid {
		t.Fatalf("Get = %#v, %v", got, found)
	}
}

func TestNilAndInvalidBoundariesFailClosed(t *testing.T) {
	p := extension.Define("core.items", extension.Options[item]{Key: func(v item) string { return v.Key }})
	var typedNilSource *pointerSource
	for _, s := range []extension.Source{nil, typedNilSource} {
		if got := p.All(s); len(got) != 0 {
			t.Fatalf("All = %#v", got)
		}
		if got := p.ByOwner(s, "alpha"); len(got) != 0 {
			t.Fatalf("ByOwner = %#v", got)
		}
		if got, found := p.Get(s, "alpha.one"); found || got != (item{}) {
			t.Fatalf("Get = %#v, %v", got, found)
		}
	}
	var typedNilRegistrar *registrar
	p.Add(nil, item{})
	p.Add(typedNilRegistrar, item{})

	var nilPoint *extension.Point[item]
	zeroPoint := new(extension.Point[item])
	invalid := extension.Define[item]("core.items", extension.Options[item]{})
	s := source{"core.items": {{Owner: "alpha", Item: item{Key: "alpha.one"}}}}
	for _, bad := range []*extension.Point[item]{nilPoint, zeroPoint, invalid} {
		if bad.Descriptor().Err == nil {
			t.Fatal("unusable point has no definition error")
		}
		if got := bad.All(s); len(got) != 0 {
			t.Fatalf("invalid All = %#v", got)
		}
		if got := bad.ByOwner(s, "alpha"); len(got) != 0 {
			t.Fatalf("invalid ByOwner = %#v", got)
		}
		if got, found := bad.Get(s, "alpha.one"); found || got != (item{}) {
			t.Fatalf("invalid Get = %#v, %v", got, found)
		}
		r := &registrar{owner: "alpha"}
		bad.Add(r, item{Key: "alpha.one"})
		if len(r.registrations) != 1 || r.registrations[0].point.Err == nil {
			t.Fatal("invalid point did not reach boot error reporting")
		}
	}
	if nilPoint.Name() != "" || zeroPoint.Name() != "" {
		t.Fatal("uninitialized point has a name")
	}
}

func TestDefinitionIdentityDistinguishesIndependentDefinitions(t *testing.T) {
	options := extension.Options[item]{Key: func(v item) string { return v.Key }}
	first := extension.Define("core.items", options)
	second := extension.Define("core.items", options)
	descriptor := first.Descriptor()
	copyOfDescriptor := descriptor
	if !descriptor.SameDefinition(copyOfDescriptor) || !descriptor.SameDefinition(first.Descriptor()) {
		t.Fatal("copies of one definition lost their identity")
	}
	if descriptor.SameDefinition(second.Descriptor()) || second.Descriptor().SameDefinition(descriptor) {
		t.Fatal("independent definitions with the same name share identity")
	}
	var zero extension.Descriptor
	if zero.SameDefinition(zero) || zero.SameDefinition(descriptor) || descriptor.SameDefinition(zero) {
		t.Fatal("a zero descriptor has a definition identity")
	}
}
