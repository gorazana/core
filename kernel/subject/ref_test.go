package subject_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

func TestNewTakesTenantAndPreservesOwnerIdentity(t *testing.T) {
	t.Parallel()
	ctx := scope.WithTenant(context.Background(), 7)
	r := subject.New(ctx, "records", "item", "42")
	want := subject.Ref{Module: "records", Type: "item", ID: "42", Tenant: 7}
	if r != want || r.Kind() != "records.item" || r.String() != "records.item:42@7" || r.IsZero() {
		t.Fatalf("New() = %#v, kind %q, text %q", r, r.Kind(), r.String())
	}
	if got := subject.New(context.Background(), "records", "item", "42"); got.Tenant != 0 {
		t.Fatalf("absent scope tenant = %d", got.Tenant)
	}
	// Construction is a value operation; parsing is the validation boundary.
	if got := subject.New(ctx, "", "", ""); got != (subject.Ref{Tenant: 7}) {
		t.Fatalf("New changed supplied owner identity: %#v", got)
	}
}

func TestZeroRef(t *testing.T) {
	t.Parallel()
	var r subject.Ref
	if !r.IsZero() || r.String() != "" || r.Kind() != "" {
		t.Fatalf("zero Ref = %#v, kind %q, text %q", r, r.Kind(), r.String())
	}
	for _, partial := range []subject.Ref{{Module: "records"}, {Type: "item"}, {ID: "42"}, {Tenant: 7}} {
		if partial.IsZero() {
			t.Errorf("partially populated Ref must not be the zero value: %#v", partial)
		}
	}
}

func TestParseRoundTripsCompositeIDsAndRecordTypes(t *testing.T) {
	t.Parallel()
	refs := []subject.Ref{
		{Module: "records", Type: "item", ID: "42", Tenant: 7},
		{Module: "records", Type: "item", ID: "key:part@owner", Tenant: 0},
		{Module: "records", Type: "item", ID: "email@example.test:segment@", Tenant: 1<<64 - 1},
		{Module: "records_2", Type: "nested.item-with-dash", ID: "a/b c%20d", Tenant: 25},
		{Module: "ab", Type: "élément", ID: "键:值@所有者", Tenant: 7},
		{Module: strings.Repeat("a", 32), Type: "item", ID: "42", Tenant: 0},
	}
	for _, want := range refs {
		text := want.String()
		got, err := subject.Parse(text)
		if err != nil || got != want {
			t.Errorf("Parse(%q) = %#v, %v, want %#v", text, got, err, want)
		}
	}
}

func TestParseRejectsMalformedReferences(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"", "records.item", "records.item:42", "records.item:42@", "records.item:42@-1", "records.item:42@+1",
		"records.item:42@18446744073709551616", "records.item:42@seven", "records.item:@7",
		"records:42@7", ".item:42@7", "records.:42@7", "a.item:42@7", "Records.item:42@7",
		"two-words.item:42@7", "1records.item:42@7", strings.Repeat("a", 33) + ".item:42@7",
	} {
		got, err := subject.Parse(input)
		if got != (subject.Ref{}) || err == nil || errs.KindOf(err) != errs.Invalid || !errs.Is(err, "core.subject.invalid") {
			t.Errorf("Parse(%q) = %#v, %v; want zero Ref and Invalid core.subject.invalid", input, got, err)
		}
		if err != nil && input != "" && strings.Contains(err.Error(), input) {
			t.Errorf("Parse error must not echo supplied reference: %q", err.Error())
		}
	}
}

func FuzzParseCanonicalRoundTrip(f *testing.F) {
	for _, seed := range []string{
		"records.item:42@7", "records.item:key:part@owner@0", "records.nested.item-with-dash:42@18446744073709551615",
		"records.élément:键:值@所有者@7", "", "records.item:42", "a.item:42@7",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		r, err := subject.Parse(input)
		if err != nil {
			if r != (subject.Ref{}) || errs.KindOf(err) != errs.Invalid {
				t.Fatalf("invalid input returned populated reference or wrong error: %#v, %v", r, err)
			}
			return
		}
		got, err := subject.Parse(r.String())
		if err != nil || got != r {
			t.Fatalf("canonical round trip failed: %#v → %q → %#v, %v", r, r.String(), got, err)
		}
	})
}
