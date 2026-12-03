package events_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gorazana/core/events"
	"github.com/gorazana/core/kernel/extension"
)

type pointTestRegistrar struct {
	point extension.Descriptor
	items []any
}

func (*pointTestRegistrar) Owner() string { return "invoices" }
func (r *pointTestRegistrar) Contribute(point extension.Descriptor, items []any) {
	r.point = point
	r.items = append(r.items, items...)
}

type pointTestSource map[string][]extension.Contribution

func (s pointTestSource) Contributions(name string) []extension.Contribution { return s[name] }

func TestCatalogueSubmitsNameAndVersionForRegistryValidation(t *testing.T) {
	t.Parallel()
	r := new(pointTestRegistrar)
	events.Catalogue.Add(r,
		events.Definition{Name: "invoices.invoice.posted", Version: 1},
		events.Definition{Name: "invoices.invoice.posted", Version: 12},
		events.Definition{Name: "invoices.invoice.posted", Version: 1, Description: "Duplicate identity"},
		events.Definition{Name: "invoices.invoice.voided", Version: 1},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Name != "core.events" || d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("catalogue descriptor = %#v", d)
	}
	if !d.SameDefinition(events.Catalogue.Descriptor()) {
		t.Fatal("registration changed the catalogue definition")
	}
	want := []string{
		"invoices.invoice.posted@1",
		"invoices.invoice.posted@12",
		"invoices.invoice.posted@1",
		"invoices.invoice.voided@1",
	}
	if len(r.items) != len(want) {
		t.Fatalf("registry received %d items, want %d", len(r.items), len(want))
	}
	for i, item := range r.items {
		if got := d.Key(item); got != want[i] {
			t.Errorf("item %d key = %q, want %q", i, got, want[i])
		}
	}
}

func TestCatalogueLooksUpTheExactNameAndVersion(t *testing.T) {
	t.Parallel()
	definitions := []events.Definition{
		{Name: "invoices.invoice.posted", Version: 1, Description: "Original payload"},
		{Name: "invoices.invoice.posted", Version: 12, Description: "Current payload", Sync: true},
		{Name: "invoices.invoice.voided", Version: 1, Description: "A different event"},
	}
	source := pointTestSource{"core.events": {
		{Owner: "invoices", Item: definitions[1]},
		{Owner: "invoices", Item: definitions[2]},
		{Owner: "invoices", Item: definitions[0]},
	}}
	for _, want := range definitions {
		key := events.Key(want.Name, want.Version)
		got, found := events.Catalogue.Get(source, key)
		if !found || !reflect.DeepEqual(got, want) {
			t.Errorf("Catalogue.Get(%q) = %#v, %v; want %#v, true", key, got, found, want)
		}
	}
	for _, key := range []string{"invoices.invoice.posted", "invoices.invoice.posted@2", "ledger.invoice.posted@1"} {
		if got, found := events.Catalogue.Get(source, key); found || !reflect.DeepEqual(got, events.Definition{}) {
			t.Errorf("Catalogue.Get(%q) = %#v, %v; want zero, false", key, got, found)
		}
	}
}

func TestListenersSubmitOwnedNamesAndPreserveTheHandler(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	wantEnvelope := events.Envelope{ID: "event-7", Name: "invoices.invoice.posted", Version: 12}
	cause := errors.New("listener failed")
	called := 0
	listener := events.Listener{
		Name:   "invoices.refresh",
		Events: []string{"invoices.invoice.*"},
		Handle: func(got context.Context, envelope events.Envelope) error {
			called++
			if got != ctx || !reflect.DeepEqual(envelope, wantEnvelope) {
				t.Fatalf("listener input = %v, %#v", got, envelope)
			}
			return cause
		},
	}
	r := new(pointTestRegistrar)
	events.Listeners.Add(r, listener, events.Listener{Name: listener.Name})
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Name != "core.listeners" || d.Keys != extension.OwnerKeys || d.Key == nil {
		t.Fatalf("listener descriptor = %#v", d)
	}
	if !d.SameDefinition(events.Listeners.Descriptor()) {
		t.Fatal("registration changed the listeners definition")
	}
	if called != 0 || len(r.items) != 2 {
		t.Fatal("registration must submit both declarations without invoking the handler")
	}
	for _, item := range r.items {
		if key := d.Key(item); key != listener.Name {
			t.Errorf("listener key = %q, want %q", key, listener.Name)
		}
	}
	source := pointTestSource{"core.listeners": {{Owner: "invoices", Item: r.items[0]}}}
	got, found := events.Listeners.Get(source, listener.Name)
	if !found || got.Name != listener.Name || !reflect.DeepEqual(got.Events, listener.Events) || got.Handle == nil {
		t.Fatalf("listener = %#v, %v", got, found)
	}
	if called != 0 {
		t.Fatal("reading a listener must not invoke its handler")
	}
	if err := got.Handle(ctx, wantEnvelope); !errors.Is(err, cause) || called != 1 {
		t.Fatalf("handler result = %v (calls %d)", err, called)
	}
}
