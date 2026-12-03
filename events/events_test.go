package events_test

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/events"
	"github.com/gorazana/core/kernel/extension"
)

func TestKeyIncludesTheExactNameAndDecimalVersion(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name    string
		version int
		want    string
	}{
		{"invoices.invoice.posted", 1, "invoices.invoice.posted@1"},
		{"invoices.invoice.posted", 12, "invoices.invoice.posted@12"},
		{"invoices.invoice.voided", 1, "invoices.invoice.voided@1"},
	} {
		if got := events.Key(tt.name, tt.version); got != tt.want {
			t.Errorf("Key(%q, %d) = %q, want %q", tt.name, tt.version, got, tt.want)
		}
	}
}

func TestLatestFindsTheHighestVersionForTheExactNameInAnyOrder(t *testing.T) {
	t.Parallel()
	const name = "invoices.invoice.posted"
	definitions := []events.Definition{
		{Name: name, Version: 2, Description: "Version two"},
		{Name: name, Version: 9, Description: "Version nine"},
		{Name: name, Version: 12, Description: "Version twelve", Payload: struct{ Number string }{}, Sync: true},
		{Name: "invoices.invoice.posted.receipt", Version: 200},
		{Name: "invoices.invoice.voided", Version: 300},
	}
	for _, tt := range []struct {
		label string
		order []int
	}{
		{"ascending", []int{3, 0, 1, 2, 4}},
		{"descending", []int{4, 2, 1, 0, 3}},
		{"mixed", []int{1, 3, 2, 4, 0}},
	} {
		t.Run(tt.label, func(t *testing.T) {
			source := pointTestSource{"core.events": nil}
			for _, index := range tt.order {
				source["core.events"] = append(source["core.events"], extension.Contribution{
					Owner: "invoices", Item: definitions[index],
				})
			}
			got, found := events.Latest(source, name)
			if !found || !reflect.DeepEqual(got, definitions[2]) {
				t.Fatalf("Latest(%q) = %#v, %v; want %#v, true", name, got, found, definitions[2])
			}
		})
	}
}

func TestLatestReturnsAbsentWhenNoExactNameExists(t *testing.T) {
	t.Parallel()
	const name = "invoices.invoice.posted"
	for _, source := range []pointTestSource{
		{},
		{"core.events": {{Owner: "invoices", Item: events.Definition{Name: name + ".receipt", Version: 12}}}},
	} {
		if got, found := events.Latest(source, name); found || !reflect.DeepEqual(got, events.Definition{}) {
			t.Errorf("Latest(%q) = %#v, %v; want zero, false", name, got, found)
		}
	}
}

func TestListenerZeroValueUsesAsyncAndBlockSubject(t *testing.T) {
	t.Parallel()
	var listener events.Listener
	if listener.Mode != events.Async {
		t.Errorf("zero listener mode = %v, want Async", listener.Mode)
	}
	if listener.OnDead != events.BlockSubject {
		t.Errorf("zero listener dead policy = %v, want BlockSubject", listener.OnDead)
	}
	if events.Skip == events.BlockSubject {
		t.Error("Skip must be a distinct opt-in dead policy")
	}
}
