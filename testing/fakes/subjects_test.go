package fakes_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/testing/fakes"
)

func TestSubjectsDescribeBatchesVisibleReferences(t *testing.T) {
	ctx := scope.With(context.Background(), scope.Scope{
		Tenant: 7,
		Actor:  scope.Actor{ID: 11, Kind: scope.User},
	})
	first := subject.New(ctx, "alpha", "item", "1")
	second := subject.New(ctx, "beta", "item", "2")
	third := subject.New(ctx, "alpha", "item", "3")
	denied := subject.New(ctx, "alpha", "item", "denied")
	foreign := first
	foreign.Tenant = 8
	var batches = make(map[string][][]string)
	var checked []subject.Ref
	canView := func(gotCtx context.Context, ref subject.Ref) (bool, error) {
		if got := scope.From(gotCtx); got != scope.From(ctx) {
			t.Fatalf("permission scope = %#v, want %#v", got, scope.From(ctx))
		}
		checked = append(checked, ref)
		return ref != denied, nil
	}
	want := []subject.Summary{
		{Ref: first, Label: "First", Exists: true},
		{Ref: second, Label: "Second", Exists: true},
		{Ref: third, Label: "Third", Exists: true},
	}
	registry := &fakes.Subjects{Types: []subject.Type{
		{
			Kind: "alpha.item", CanView: canView,
			Resolve: func(gotCtx context.Context, ids []string) ([]subject.Summary, error) {
				if scope.From(gotCtx) != scope.From(ctx) {
					t.Fatal("resolver did not receive the request scope")
				}
				batches["alpha.item"] = append(batches["alpha.item"], append([]string(nil), ids...))
				return []subject.Summary{want[2], want[0]}, nil
			},
		},
		{
			Kind: "beta.item", CanView: canView,
			Resolve: func(_ context.Context, ids []string) ([]subject.Summary, error) {
				batches["beta.item"] = append(batches["beta.item"], append([]string(nil), ids...))
				return []subject.Summary{want[1]}, nil
			},
		},
		{
			Kind: "private.item",
			Resolve: func(context.Context, []string) ([]subject.Summary, error) {
				t.Fatal("a type without CanView must not resolve records")
				return nil, nil
			},
		},
	}}

	got, err := registry.Describe(ctx, first, second, denied, third, foreign,
		subject.New(ctx, "unknown", "item", "1"),
		subject.New(ctx, "private", "item", "1"))
	if err != nil {
		t.Fatalf("Describe() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Describe() = %#v, want %#v", got, want)
	}
	wantBatches := map[string][][]string{
		"alpha.item": {{"1", "3"}},
		"beta.item":  {{"2"}},
	}
	if !reflect.DeepEqual(batches, wantBatches) {
		t.Fatalf("resolved batches = %#v, want %#v", batches, wantBatches)
	}
	if !reflect.DeepEqual(checked, []subject.Ref{first, second, denied, third}) {
		t.Fatalf("permission checks = %#v; foreign and unregistered references must be hidden", checked)
	}
}

func TestSubjectsDescribeRejectsUnrequestedSummaries(t *testing.T) {
	ctx := scope.WithTenant(context.Background(), 7)
	allowed := subject.New(ctx, "alpha", "item", "1")
	denied := subject.New(ctx, "alpha", "item", "denied")
	otherKind := subject.New(ctx, "beta", "item", "1")
	unknown := subject.New(ctx, "unknown", "item", "1")
	foreign := allowed
	foreign.Tenant = 8
	want := subject.Summary{Ref: allowed, Label: "Allowed", Exists: true}
	registry := &fakes.Subjects{Types: []subject.Type{
		{
			Kind: "alpha.item",
			CanView: func(_ context.Context, ref subject.Ref) (bool, error) {
				return ref != denied, nil
			},
			Resolve: func(context.Context, []string) ([]subject.Summary, error) {
				return []subject.Summary{
					want,
					{Ref: foreign, Label: "Foreign tenant", Exists: true},
					{Ref: denied, Label: "Denied", Exists: true},
					{Ref: otherKind, Label: "Wrong resolver", Exists: true},
					{Ref: unknown, Label: "Unknown kind", Exists: true},
					{Ref: subject.New(ctx, "alpha", "item", "unrequested"), Label: "Unrequested", Exists: true},
				}, nil
			},
		},
		{
			Kind:    "beta.item",
			CanView: func(context.Context, subject.Ref) (bool, error) { return true, nil },
			Resolve: func(context.Context, []string) ([]subject.Summary, error) { return nil, nil },
		},
	}}
	got, err := registry.Describe(ctx, allowed, denied, otherKind, unknown)
	if err != nil {
		t.Fatalf("Describe() error = %v", err)
	}
	if !reflect.DeepEqual(got, []subject.Summary{want}) {
		t.Fatalf("Describe() = %#v, want only %#v", got, want)
	}
}

func TestSubjectsDescribePropagatesCallbackErrors(t *testing.T) {
	ctx := scope.WithTenant(context.Background(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	wantErr := errors.New("callback failed")
	for _, stage := range []string{"permission", "resolution"} {
		t.Run(stage, func(t *testing.T) {
			registry := &fakes.Subjects{Types: []subject.Type{{
				Kind: ref.Kind(),
				CanView: func(context.Context, subject.Ref) (bool, error) {
					if stage == "permission" {
						return false, wantErr
					}
					return true, nil
				},
				Resolve: func(context.Context, []string) ([]subject.Summary, error) {
					if stage == "permission" {
						t.Fatal("resolution must stop after a permission error")
					}
					return nil, wantErr
				},
			}}}
			got, err := registry.Describe(ctx, ref)
			if !errors.Is(err, wantErr) || len(got) != 0 {
				t.Fatalf("Describe() = %#v, %v; want no summaries and callback error", got, err)
			}
		})
	}
}

func TestSubjectsTypeAndUnconfiguredResolution(t *testing.T) {
	ctx := scope.WithTenant(context.Background(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	registry := &fakes.Subjects{Types: []subject.Type{{
		Kind: ref.Kind(), Label: "alpha.labels.item",
		CanView: func(context.Context, subject.Ref) (bool, error) { return true, nil },
	}}}
	gotType, ok := registry.Type(ref.Kind())
	if !ok || gotType.Label != "alpha.labels.item" {
		t.Fatalf("Type() = %#v, %t; want configured type", gotType, ok)
	}
	if _, ok := registry.Type("unknown.item"); ok {
		t.Fatal("Type() found an unregistered kind")
	}
	got, err := registry.Describe(ctx, ref)
	if err != nil || len(got) != 0 {
		t.Fatalf("Describe() without a resolver = %#v, %v; want no summaries", got, err)
	}
}

func TestSubjectsUsagesAndGuard(t *testing.T) {
	ctx := scope.WithTenant(context.Background(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	registry := &fakes.Subjects{References: []subject.Reference{
		{
			Name: "links.exact", Kinds: []string{"alpha.item"},
			Count: func(gotCtx context.Context, gotRef subject.Ref) (int, error) {
				if scope.From(gotCtx) != scope.From(ctx) || gotRef != ref {
					t.Fatalf("Count() received scope %#v, ref %#v", scope.From(gotCtx), gotRef)
				}
				return 0, nil
			},
		},
		{
			Name: "links.all", Kinds: []string{"*"},
			Count: func(context.Context, subject.Ref) (int, error) { return 2, nil },
			Purge: func(context.Context, subject.Ref) error {
				t.Fatal("reading usages or guarding deletion must not purge references")
				return nil
			},
		},
		{
			Name: "links.unrelated", Kinds: []string{"beta.item"},
			Count: func(context.Context, subject.Ref) (int, error) {
				t.Fatal("an unrelated reference must not be counted")
				return 0, nil
			},
		},
	}}
	got, err := registry.Usages(ctx, ref)
	want := []subject.Usage{{Reference: "links.exact", Count: 0}, {Reference: "links.all", Count: 2}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Usages() = %#v, %v; want %#v", got, err, want)
	}
	if err := registry.Guard(ctx, ref); errs.KindOf(err) != errs.Conflict || errs.CodeOf(err) != "core.subject.in_use" {
		t.Fatalf("Guard() = %v; want Conflict core.subject.in_use", err)
	}

	registry.References = registry.References[:1]
	if err := registry.Guard(ctx, ref); err != nil {
		t.Fatalf("Guard() with no usage = %v", err)
	}
	if err := (&fakes.Subjects{}).Guard(ctx, ref); err != nil {
		t.Fatalf("Guard() with no registered references = %v", err)
	}
}

func TestSubjectsRejectsForeignTenantUsageQueries(t *testing.T) {
	for _, test := range []struct {
		name                  string
		tenant, subjectTenant scope.TenantID
	}{
		{name: "another tenant", tenant: 7, subjectTenant: 8},
		{name: "installation from tenant", tenant: 7, subjectTenant: 0},
		{name: "tenant from installation", tenant: 0, subjectTenant: 7},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := scope.WithTenant(context.Background(), test.tenant)
			ref := subject.Ref{Module: "alpha", Type: "item", ID: "1", Tenant: test.subjectTenant}
			registry := &fakes.Subjects{References: []subject.Reference{{
				Name: "links.all", Kinds: []string{"*"},
				Count: func(context.Context, subject.Ref) (int, error) {
					t.Fatal("foreign-tenant usage query reached a counter")
					return 0, nil
				},
			}}}
			got, err := registry.Usages(ctx, ref)
			if len(got) != 0 || errs.KindOf(err) != errs.Forbidden {
				t.Fatalf("Usages() = %#v, %v; want no usages and Forbidden", got, err)
			}
			if err := registry.Guard(ctx, ref); errs.KindOf(err) != errs.Forbidden {
				t.Fatalf("Guard() = %v; want Forbidden", err)
			}
		})
	}
}

func TestSubjectsUsageFailuresCannotAuthorizeDeletion(t *testing.T) {
	ctx := scope.WithTenant(context.Background(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	wantErr := errors.New("counter unavailable")
	for _, test := range []struct {
		name  string
		count func(context.Context, subject.Ref) (int, error)
		code  string
	}{
		{name: "counter error", count: func(context.Context, subject.Ref) (int, error) { return 0, wantErr }},
		{name: "negative count", count: func(context.Context, subject.Ref) (int, error) { return -1, nil }, code: "core.subject.invalid_count"},
		{name: "missing counter", code: "core.subject.count_required"},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := &fakes.Subjects{References: []subject.Reference{{
				Name: "links.all", Kinds: []string{"*"}, Count: test.count,
			}}}
			got, usageErr := registry.Usages(ctx, ref)
			if len(got) != 0 {
				t.Fatalf("failed Usages() = %#v; want no usages", got)
			}
			for operation, err := range map[string]error{"Usages": usageErr, "Guard": registry.Guard(ctx, ref)} {
				if test.code == "" {
					if !errors.Is(err, wantErr) {
						t.Errorf("%s() = %v; want callback error", operation, err)
					}
				} else if errs.KindOf(err) != errs.Internal || errs.CodeOf(err) != test.code {
					t.Errorf("%s() = %v; want Internal %s", operation, err, test.code)
				}
			}
		})
	}
}

func TestSubjectsUnitOfPreservesScopeForOwnerCallback(t *testing.T) {
	current := scope.Scope{
		Tenant: 7, Actor: scope.Actor{ID: 11, Kind: scope.User},
		Correlation: "subject-unit-request", Locale: "fr-TG", TimeZone: "Africa/Lome",
	}
	ctx := scope.With(t.Context(), current)
	ref := subject.New(ctx, "alpha", "item", "42")
	calls := 0
	registry := &fakes.Subjects{Types: []subject.Type{{
		Kind: "alpha.item",
		CanView: func(context.Context, subject.Ref) (bool, error) {
			t.Fatal("UnitOf must not recurse into a permission check")
			return false, nil
		},
		UnitOf: func(gotCtx context.Context, ids []string) (map[string]string, error) {
			calls++
			if got := scope.From(gotCtx); got != current {
				t.Fatalf("owner callback scope = %#v, want %#v", got, current)
			}
			if !reflect.DeepEqual(ids, []string{"42"}) {
				t.Fatalf("owner callback IDs = %#v", ids)
			}
			return map[string]string{"42": "units.unit:parent@7", "other": "units.unit:unrequested@8"}, nil
		},
	}}}
	var port subject.Registry = registry
	unit, err := port.UnitOf(ctx, ref)
	if err != nil || unit != "units.unit:parent@7" || calls != 1 {
		t.Fatalf("UnitOf = %q, %v; callback calls = %d", unit, err, calls)
	}
}

func TestSubjectsUnitOfOptionalOwnerLookupIsTenantWide(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "42")
	for _, tt := range []struct {
		name   string
		lookup func(context.Context, []string) (map[string]string, error)
	}{
		{name: "absent callback"},
		{name: "nil map", lookup: func(context.Context, []string) (map[string]string, error) { return nil, nil }},
		{name: "omitted record", lookup: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"other": "units.unit:parent@7"}, nil
		}},
		{name: "explicit tenant wide", lookup: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"42": ""}, nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			registry := &fakes.Subjects{Types: []subject.Type{{Kind: "alpha.item", UnitOf: tt.lookup}}}
			if unit, err := registry.UnitOf(ctx, ref); unit != "" || err != nil {
				t.Fatalf("UnitOf = %q, %v; want tenant-wide", unit, err)
			}
		})
	}
}

func TestSubjectsUnitOfRejectsUnknownTypesAndForeignTenants(t *testing.T) {
	for _, tt := range []struct {
		name      string
		tenant    scope.TenantID
		refTenant scope.TenantID
		module    string
		kind      errs.Kind
		code      string
	}{
		{"unknown type", 7, 7, "unknown", errs.NotFound, "core.subject.type_not_found"},
		{"another tenant", 7, 8, "alpha", errs.Forbidden, "core.subject.tenant_mismatch"},
		{"installation from tenant", 7, 0, "alpha", errs.Forbidden, "core.subject.tenant_mismatch"},
		{"tenant from installation", 0, 7, "alpha", errs.Forbidden, "core.subject.tenant_mismatch"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := scope.WithTenant(t.Context(), tt.tenant)
			ref := subject.Ref{Module: tt.module, Type: "item", ID: "42", Tenant: tt.refTenant}
			registry := &fakes.Subjects{Types: []subject.Type{{
				Kind: "alpha.item",
				UnitOf: func(context.Context, []string) (map[string]string, error) {
					t.Fatal("invalid lookup reached an owner callback")
					return nil, nil
				},
			}}}
			unit, err := registry.UnitOf(ctx, ref)
			if unit != "" || errs.KindOf(err) != tt.kind || errs.CodeOf(err) != tt.code {
				t.Fatalf("UnitOf = %q, %v; want %v %s", unit, err, tt.kind, tt.code)
			}
		})
	}
}

func TestSubjectsUnitOfPropagatesCallbackErrors(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "42")
	unavailable := errs.New(errs.Unavailable, "alpha.units.unavailable", "alpha.errors.units_unavailable")
	registry := &fakes.Subjects{Types: []subject.Type{{
		Kind: "alpha.item",
		UnitOf: func(context.Context, []string) (map[string]string, error) {
			return map[string]string{"42": "units.unit:parent@7"}, unavailable
		},
	}}}
	unit, err := registry.UnitOf(ctx, ref)
	if unit != "" || !errors.Is(err, unavailable) || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("UnitOf = %q, %v; want no unit and original Unavailable error", unit, err)
	}
}

func TestSubjectsUnitOfRejectsMalformedAndForeignUnits(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "42")
	for _, tt := range []struct {
		name string
		unit string
		kind errs.Kind
		code string
	}{
		{"missing tenant", "units.unit:parent", errs.Invalid, "core.subject.invalid"},
		{"short module", "u.unit:parent@7", errs.Invalid, "core.subject.invalid"},
		{"noncanonical tenant", "units.unit:parent@07", errs.Invalid, "core.subject.invalid"},
		{"another tenant", "units.unit:parent@8", errs.Forbidden, "core.subject.tenant_mismatch"},
		{"installation unit", "units.unit:parent@0", errs.Forbidden, "core.subject.tenant_mismatch"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			registry := &fakes.Subjects{Types: []subject.Type{{
				Kind: "alpha.item",
				UnitOf: func(context.Context, []string) (map[string]string, error) {
					return map[string]string{"42": tt.unit}, nil
				},
			}}}
			unit, err := registry.UnitOf(ctx, ref)
			if unit != "" || errs.KindOf(err) != tt.kind || errs.CodeOf(err) != tt.code {
				t.Fatalf("UnitOf = %q, %v; want %v %s", unit, err, tt.kind, tt.code)
			}
		})
	}
}
