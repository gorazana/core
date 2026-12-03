package subjects_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/subjects"
)

type pointSource struct {
	values map[string][]extension.Contribution
}

func (s *pointSource) Contributions(name string) []extension.Contribution {
	return s.values[name]
}

type sourceFunc func(string) []extension.Contribution

func (f sourceFunc) Contributions(name string) []extension.Contribution { return f(name) }

func source(types []subject.Type, references []subject.Reference) *pointSource {
	s := &pointSource{values: map[string][]extension.Contribution{}}
	for _, typ := range types {
		s.values[subject.Types.Name()] = append(s.values[subject.Types.Name()], extension.Contribution{Item: typ})
	}
	for _, reference := range references {
		s.values[subject.References.Name()] = append(s.values[subject.References.Name()], extension.Contribution{Item: reference})
	}
	return s
}

func TestTypeReadsCurrentSource(t *testing.T) {
	src := source(nil, nil)
	registry := subjects.New(src)
	if _, ok := registry.Type("alpha.item"); ok {
		t.Fatal("an unregistered kind was found")
	}
	src.values[subject.Types.Name()] = []extension.Contribution{
		{Item: subject.Type{Kind: "alpha.item", Label: "alpha.first"}},
		{Item: subject.Type{Kind: "alpha.item", Label: "alpha.second"}},
	}
	if got, ok := registry.Type("alpha.item"); !ok || got.Label != "alpha.first" {
		t.Fatalf("Type() = %#v, %v; want the first current contribution", got, ok)
	}
}

func TestDescribeBatchesVisibleReferences(t *testing.T) {
	ctx := scope.With(t.Context(), scope.Scope{Tenant: 7, Actor: scope.Actor{ID: 11, Kind: scope.User}})
	first := subject.New(ctx, "alpha", "item", "1")
	second := subject.New(ctx, "beta", "item", "2")
	third := subject.New(ctx, "alpha", "item", "3")
	denied := subject.New(ctx, "alpha", "item", "denied")
	unknown := subject.New(ctx, "unknown", "item", "1")
	foreign := first
	foreign.Tenant = 8
	unrequested := subject.New(ctx, "alpha", "item", "extra")
	want := []subject.Summary{
		{Ref: first, Label: "First", Exists: true},
		{Ref: second, Label: "Second", Exists: true},
		{Ref: third, Label: "Missing", Exists: false},
		{Ref: first, Label: "First", Exists: true},
	}
	var checked []subject.Ref
	var resolvedKinds []string
	batches := map[string][]string{}
	canView := func(gotCtx context.Context, ref subject.Ref) (bool, error) {
		if gotCtx != ctx {
			t.Fatal("CanView did not receive the caller's context")
		}
		checked = append(checked, ref)
		return ref != denied, nil
	}
	resolve := func(kind string, output []subject.Summary) func(context.Context, []string) ([]subject.Summary, error) {
		return func(gotCtx context.Context, ids []string) ([]subject.Summary, error) {
			if gotCtx != ctx {
				t.Fatal("Resolve did not receive the caller's context")
			}
			resolvedKinds = append(resolvedKinds, kind)
			batches[kind] = append([]string(nil), ids...)
			return output, nil
		}
	}
	registry := subjects.New(source([]subject.Type{
		{Kind: "alpha.item", CanView: canView, Resolve: resolve("alpha.item", []subject.Summary{
			want[2], want[0], {Ref: denied}, {Ref: foreign}, {Ref: unrequested},
			{Ref: second, Label: "Wrong resolver"},
		})},
		{Kind: "beta.item", CanView: canView, Resolve: resolve("beta.item", []subject.Summary{want[1]})},
		{Kind: "private.item", Resolve: func(context.Context, []string) ([]subject.Summary, error) {
			t.Fatal("a missing CanView must deny resolution")
			return nil, nil
		}},
		{Kind: "missing.item", CanView: func(context.Context, subject.Ref) (bool, error) {
			t.Fatal("a missing resolver must omit the record")
			return false, nil
		}},
	}, nil))
	got, err := registry.Describe(ctx, first, second, denied, third, first, foreign, unknown,
		subject.New(ctx, "private", "item", "1"), subject.New(ctx, "missing", "item", "1"))
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Describe() = %#v, %v; want %#v", got, err, want)
	}
	if !reflect.DeepEqual(resolvedKinds, []string{"alpha.item", "beta.item"}) {
		t.Fatalf("resolver order = %#v", resolvedKinds)
	}
	if !reflect.DeepEqual(batches, map[string][]string{"alpha.item": {"1", "3"}, "beta.item": {"2"}}) {
		t.Fatalf("resolver batches = %#v", batches)
	}
	if !reflect.DeepEqual(checked, []subject.Ref{first, second, denied, third}) {
		t.Fatalf("permission checks = %#v", checked)
	}
}

func TestUsagesAndGuardUseMatchingReferences(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	count := 2
	var called []string
	counter := func(name string, value *int) func(context.Context, subject.Ref) (int, error) {
		return func(gotCtx context.Context, gotRef subject.Ref) (int, error) {
			if gotCtx != ctx || gotRef != ref {
				t.Fatal("Count did not receive the caller's context and reference")
			}
			called = append(called, name)
			return *value, nil
		}
	}
	zero := 0
	registry := subjects.New(source(nil, []subject.Reference{
		{Name: "unrelated.links", Kinds: []string{"beta.item"}},
		{Name: "all.links", Kinds: []string{"*"}, Count: counter("all.links", &zero)},
		{Name: "alpha.links", Kinds: []string{"alpha.item", "*"}, Count: counter("alpha.links", &count)},
	}))
	want := []subject.Usage{{Reference: "all.links", Count: 0}, {Reference: "alpha.links", Count: 2}}
	if got, err := registry.Usages(ctx, ref); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Usages() = %#v, %v; want %#v", got, err, want)
	}
	if !reflect.DeepEqual(called, []string{"all.links", "alpha.links"}) {
		t.Fatalf("counted references = %#v", called)
	}
	assertError(t, registry.Guard(ctx, ref), errs.Conflict, "core.subject.in_use")
	count = 0
	if err := registry.Guard(ctx, ref); err != nil {
		t.Fatalf("Guard() with no usages = %v", err)
	}
}

func TestUsageFailuresPreventDeletion(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	private := errors.New("private counter failure")
	tests := []struct {
		name  string
		count func(context.Context, subject.Ref) (int, error)
		code  string
	}{
		{name: "missing", code: "core.subject.count_required"},
		{name: "negative", count: func(context.Context, subject.Ref) (int, error) { return -1, nil }, code: "core.subject.invalid_count"},
		{name: "failure after positive count", count: func(context.Context, subject.Ref) (int, error) { return 0, private }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := subjects.New(source(nil, []subject.Reference{
				{Name: "first.links", Kinds: []string{"*"}, Count: func(context.Context, subject.Ref) (int, error) { return 1, nil }},
				{Name: "broken.links", Kinds: []string{"*"}, Count: tt.count},
			}))
			got, err := registry.Usages(ctx, ref)
			if len(got) != 0 {
				t.Fatalf("Usages returned partial results: %#v", got)
			}
			assertError(t, err, errs.Internal, tt.code)
			err = registry.Guard(ctx, ref)
			assertError(t, err, errs.Internal, tt.code)
			if tt.code == "" && !errors.Is(err, private) {
				t.Fatal("Guard lost the later counter failure")
			}
		})
	}
}

func TestForeignTenantReferencesNeverInvokeCallbacks(t *testing.T) {
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(scope.WithTenant(ctx, 8), "alpha", "item", "1")
	registry := subjects.New(source([]subject.Type{{
		Kind:    "alpha.item",
		CanView: func(context.Context, subject.Ref) (bool, error) { t.Fatal("foreign CanView"); return false, nil },
		Resolve: func(context.Context, []string) ([]subject.Summary, error) {
			t.Fatal("foreign Resolve")
			return nil, nil
		},
		UnitOf: func(context.Context, []string) (map[string]string, error) { t.Fatal("foreign UnitOf"); return nil, nil },
	}}, []subject.Reference{{
		Name: "all.links", Kinds: []string{"*"},
		Count: func(context.Context, subject.Ref) (int, error) { t.Fatal("foreign Count"); return 0, nil },
	}}))
	if got, err := registry.Describe(ctx, ref); err != nil || len(got) != 0 {
		t.Fatalf("foreign Describe() = %#v, %v", got, err)
	}
	_, err := registry.Usages(ctx, ref)
	assertError(t, err, errs.Forbidden, "core.subject.tenant_mismatch")
	assertError(t, registry.Guard(ctx, ref), errs.Forbidden, "core.subject.tenant_mismatch")
	_, err = registry.UnitOf(ctx, ref)
	assertError(t, err, errs.Forbidden, "core.subject.tenant_mismatch")
}

func TestUnitOfUsesOwnerLookupWithoutPermissionRecursion(t *testing.T) {
	ctx := scope.With(t.Context(), scope.Scope{Tenant: 7, Actor: scope.Actor{ID: 11, Kind: scope.User}})
	ref := subject.New(ctx, "alpha", "item", "1")
	registry := subjects.New(source([]subject.Type{{
		Kind:    "alpha.item",
		CanView: func(context.Context, subject.Ref) (bool, error) { t.Fatal("UnitOf called CanView"); return false, nil },
		UnitOf: func(gotCtx context.Context, ids []string) (map[string]string, error) {
			if gotCtx != ctx || !reflect.DeepEqual(ids, []string{"1"}) {
				t.Fatalf("UnitOf arguments = %v, %#v", gotCtx, ids)
			}
			return map[string]string{"1": "core.unit:2@7", "other": "core.unit:3@7"}, nil
		},
	}}, nil))
	if got, err := registry.UnitOf(ctx, ref); err != nil || got != "core.unit:2@7" {
		t.Fatalf("UnitOf() = %q, %v", got, err)
	}
}

func TestUnitOfValidatesOnlyTheReturnedUnit(t *testing.T) {
	tests := []struct {
		name   string
		tenant scope.TenantID
		unit   string
		kind   errs.Kind
		code   string
	}{
		{name: "tenant wide", tenant: 7},
		{name: "canonical", tenant: 7, unit: "core.unit:1@7"},
		{name: "installation", unit: "core.unit:1@0"},
		{name: "malformed", tenant: 7, unit: "not a reference", kind: errs.Invalid, code: "core.subject.invalid"},
		{name: "noncanonical", tenant: 7, unit: "core.unit:1@07", kind: errs.Invalid, code: "core.subject.invalid"},
		{name: "foreign", tenant: 7, unit: "core.unit:1@8", kind: errs.Forbidden, code: "core.subject.tenant_mismatch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := scope.WithTenant(t.Context(), tt.tenant)
			ref := subject.New(ctx, "alpha", "item", "1")
			registry := subjects.New(source([]subject.Type{{Kind: "alpha.item", UnitOf: func(context.Context, []string) (map[string]string, error) {
				return map[string]string{"1": tt.unit}, nil
			}}}, nil))
			got, err := registry.UnitOf(ctx, ref)
			if tt.code != "" {
				assertError(t, err, tt.kind, tt.code)
				if got != "" {
					t.Fatalf("UnitOf leaked invalid unit %q", got)
				}
			} else if err != nil || got != tt.unit {
				t.Fatalf("UnitOf() = %q, %v; want %q", got, err, tt.unit)
			}
		})
	}
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	for _, typ := range []subject.Type{
		{Kind: "alpha.item"},
		{Kind: "alpha.item", UnitOf: func(context.Context, []string) (map[string]string, error) { return nil, nil }},
	} {
		if got, err := subjects.New(source([]subject.Type{typ}, nil)).UnitOf(ctx, ref); err != nil || got != "" {
			t.Fatalf("optional UnitOf() = %q, %v", got, err)
		}
	}
	_, err := subjects.New(source(nil, nil)).UnitOf(ctx, ref)
	assertError(t, err, errs.NotFound, "core.subject.type_not_found")
}

func TestMissingSourceFailsClosed(t *testing.T) {
	var pointer *pointSource
	var function sourceFunc
	for name, src := range map[string]extension.Source{"nil": nil, "typed nil pointer": pointer, "typed nil function": function} {
		t.Run(name, func(t *testing.T) {
			registry := subjects.New(src)
			if _, ok := registry.Type("alpha.item"); ok {
				t.Fatal("Type found a kind without a source")
			}
			for operation := range readOperations(t) {
				t.Run(operation, func(t *testing.T) {
					assertError(t, readOperations(t)[operation](registry), errs.Unavailable, "core.subjects.unavailable")
				})
			}
		})
	}
}

func TestSourcePanicsAreContained(t *testing.T) {
	private := errors.New("secret source detail")
	registry := subjects.New(sourceFunc(func(string) []extension.Contribution { panic(private) }))
	if _, ok := registry.Type("alpha.item"); ok {
		t.Fatal("Type succeeded after a source panic")
	}
	for name := range readOperations(t) {
		t.Run(name, func(t *testing.T) {
			err := readOperations(t)[name](registry)
			assertError(t, err, errs.Internal, "")
			if !errors.Is(err, private) {
				t.Fatal("source panic cause was lost")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("source panic was exposed: %v", err)
			}
		})
	}
}

func TestCallbackErrorsAreTypedAndKeepCauses(t *testing.T) {
	private := errors.New("secret callback detail")
	typed := errs.Wrap(private, errs.Forbidden, "alpha.denied")
	for _, tt := range []struct {
		name string
		err  error
		kind errs.Kind
		code string
	}{
		{name: "raw", err: private, kind: errs.Internal},
		{name: "typed", err: typed, kind: errs.Forbidden, code: "alpha.denied"},
		{name: "canceled", err: context.Canceled, kind: errs.Timeout},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for name := range callbackOperations(t) {
				t.Run(name, func(t *testing.T) {
					err := callbackOperations(t)[name](func() error { return tt.err })
					assertError(t, err, tt.kind, tt.code)
					if !errors.Is(err, tt.err) {
						t.Fatalf("callback cause was lost: %v", err)
					}
					if tt.err == typed && err != typed {
						t.Fatal("typed error metadata was replaced")
					}
					if strings.Contains(err.Error(), "secret") {
						t.Fatalf("callback detail was exposed: %v", err)
					}
				})
			}
		})
	}
}

func TestCallbackPanicsAreContained(t *testing.T) {
	private := errors.New("secret panic detail")
	for name, value := range map[string]any{"error": private, "string": "secret panic detail", "nil": nil} {
		t.Run(name, func(t *testing.T) {
			for operation := range callbackOperations(t) {
				t.Run(operation, func(t *testing.T) {
					err := callbackOperations(t)[operation](func() error { panic(value) })
					assertError(t, err, errs.Internal, "")
					if value == private && !errors.Is(err, private) {
						t.Fatal("panic cause was lost")
					}
					if strings.Contains(err.Error(), "secret") {
						t.Fatalf("panic detail was exposed: %v", err)
					}
				})
			}
		})
	}
}

func readOperations(t *testing.T) map[string]func(subject.Registry) error {
	t.Helper()
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	return map[string]func(subject.Registry) error{
		"Describe": func(registry subject.Registry) error {
			got, err := registry.Describe(ctx, ref)
			if len(got) != 0 {
				t.Fatalf("Describe returned partial results: %#v", got)
			}
			return err
		},
		"Usages": func(registry subject.Registry) error {
			got, err := registry.Usages(ctx, ref)
			if len(got) != 0 {
				t.Fatalf("Usages returned partial results: %#v", got)
			}
			return err
		},
		"Guard": func(registry subject.Registry) error { return registry.Guard(ctx, ref) },
		"UnitOf": func(registry subject.Registry) error {
			got, err := registry.UnitOf(ctx, ref)
			if got != "" {
				t.Fatalf("UnitOf returned a result after failure: %q", got)
			}
			return err
		},
	}
}

func callbackOperations(t *testing.T) map[string]func(func() error) error {
	t.Helper()
	ctx := scope.WithTenant(t.Context(), 7)
	ref := subject.New(ctx, "alpha", "item", "1")
	return map[string]func(func() error) error{
		"CanView": func(fail func() error) error {
			registry := subjects.New(source([]subject.Type{{Kind: "alpha.item",
				CanView: func(context.Context, subject.Ref) (bool, error) { return false, fail() },
				Resolve: func(context.Context, []string) ([]subject.Summary, error) {
					t.Fatal("resolver ran after permission failure")
					return nil, nil
				},
			}}, nil))
			return readOperations(t)["Describe"](registry)
		},
		"Resolve": func(fail func() error) error {
			registry := subjects.New(source([]subject.Type{{Kind: "alpha.item",
				CanView: func(context.Context, subject.Ref) (bool, error) { return true, nil },
				Resolve: func(context.Context, []string) ([]subject.Summary, error) {
					return []subject.Summary{{Ref: ref}}, fail()
				},
			}}, nil))
			return readOperations(t)["Describe"](registry)
		},
		"Count": func(fail func() error) error {
			registry := subjects.New(source(nil, []subject.Reference{{Name: "all.links", Kinds: []string{"*"},
				Count: func(context.Context, subject.Ref) (int, error) { return 0, fail() },
			}}))
			return readOperations(t)["Usages"](registry)
		},
		"Guard": func(fail func() error) error {
			registry := subjects.New(source(nil, []subject.Reference{{Name: "all.links", Kinds: []string{"*"},
				Count: func(context.Context, subject.Ref) (int, error) { return 0, fail() },
			}}))
			return registry.Guard(ctx, ref)
		},
		"UnitOf": func(fail func() error) error {
			registry := subjects.New(source([]subject.Type{{Kind: "alpha.item", UnitOf: func(context.Context, []string) (map[string]string, error) {
				return map[string]string{"1": "core.unit:1@7"}, fail()
			}}}, nil))
			return readOperations(t)["UnitOf"](registry)
		},
	}
}

func assertError(t *testing.T, err error, kind errs.Kind, code string) {
	t.Helper()
	var typed *errs.Error
	if !errors.As(err, &typed) || typed == nil || typed.Kind != kind || typed.Code != code {
		t.Fatalf("error = %#v; want non-nil *errs.Error with kind %v and code %q", err, kind, code)
	}
}
