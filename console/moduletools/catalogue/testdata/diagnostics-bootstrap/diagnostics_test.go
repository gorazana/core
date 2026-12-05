package bootstrap

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

var _ module.Module = (*owner)(nil)
var _ module.StoreInspection = (*owner)(nil)

func TestBootstrapPublicEntryUsesOneModuleOwnerWithoutRuntimeCalls(t *testing.T) {
	count := track(t)
	type contextKey struct{}
	ctx := context.WithValue(t.Context(), contextKey{}, "forwarded")
	wantRequest := module.TableRequest{Installation: []string{"present_rows", "missing_rows"}, Scoped: []string{"scoped_rows"}, ScopedMigrations: []string{"20270101000000_create_scoped_rows"}}
	request := `{"installation":["present_rows","missing_rows"],"scoped":["scoped_rows"],"scopedMigrations":["20270101000000_create_scoped_rows"]}`
	ownerValue := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
		return inspectFunc(func(gotContext context.Context, got module.TableRequest) ([]module.TableObservation, error) {
			count.inspect++
			if gotContext.Value(contextKey{}) != "forwarded" || !reflect.DeepEqual(got, wantRequest) {
				t.Fatalf("inspection lost context or neutral request: %#v", got)
			}
			return []module.TableObservation{
				observed(),
				{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Present: []string{"scoped_rows"}, Recorded: wantRequest.ScopedMigrations},
				{Scope: module.ScopedStore, Connection: "current", Tenant: 7, TenantStatus: "active", Placement: "current", Present: []string{"scoped_rows"}},
				{Scope: module.ScopedStore, Connection: "pending", Tenant: 7, TenantStatus: "moving", Placement: "pending", Missing: []string{"scoped_rows"}},
				{Scope: module.ScopedStore, Connection: "cleanup", Tenant: ^scope.TenantID(0), TenantStatus: "archived", Placement: "cleanup", Err: errs.Wrap(errors.New(privateDetail), errs.Unavailable, "fixture.store_unavailable")},
			}, nil
		}), nil
	}}
	registered := []module.Module{passiveModule{count: count}, ownerValue, configuredModule{passiveModule{count: count}}}
	response := invoke(t, ctx, request, registered, true)
	if count.factory != 1 || count.inspect != 1 || response.Error != "" || len(response.Observations) != 5 {
		t.Fatalf("factory/inspection counts or results: %#v; %#v", count, response)
	}
	for i, placement := range []string{"installation", "shared", "current", "pending", "cleanup"} {
		if response.Observations[i].Placement != placement {
			t.Fatalf("placement %d changed: %#v", i, response.Observations[i])
		}
	}
	if first := response.Observations[0]; first.Scope != "installation" || first.Connection != "central" || !reflect.DeepEqual(first.Present, []string{"present_rows"}) || !reflect.DeepEqual(first.Missing, []string{"missing_rows"}) {
		t.Fatalf("installation evidence changed: %#v", first)
	}
	if shared := response.Observations[1]; shared.Scope != "scoped" || shared.TenantID != 0 || !reflect.DeepEqual(shared.Recorded, wantRequest.ScopedMigrations) {
		t.Fatalf("shared evidence changed: %#v", shared)
	}
	if last := response.Observations[4]; last.Scope != "scoped" || last.TenantID != uint64(^scope.TenantID(0)) || last.TenantStatus != "archived" || last.Error != "fixture.store_unavailable" || len(last.Present)+len(last.Missing)+len(last.Recorded) != 0 {
		t.Fatalf("uninspectable archived placement changed: %#v", last)
	}
}

func TestBootstrapMigrationOnlyRequestStillInspects(t *testing.T) {
	count := track(t)
	ownerValue := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
		return inspectFunc(func(_ context.Context, got module.TableRequest) ([]module.TableObservation, error) {
			count.inspect++
			if len(got.Installation)+len(got.Scoped) != 0 || !reflect.DeepEqual(got.ScopedMigrations, []string{"20270101000000_retired"}) {
				t.Fatalf("migration-only request changed: %#v", got)
			}
			return []module.TableObservation{{Scope: module.ScopedStore, Connection: "shared", Placement: "shared", Recorded: got.ScopedMigrations}}, nil
		}), nil
	}}
	response := invoke(t, t.Context(), `{"installation":[],"scoped":[],"scopedMigrations":["20270101000000_retired"]}`, []module.Module{ownerValue}, false)
	if response.Error != "" || len(response.Observations) != 1 || count.factory != 1 || count.inspect != 1 {
		t.Fatalf("migration-only inspection was skipped: %#v; %#v", count, response)
	}
}

func TestBootstrapMultipleOwnersFailBeforeAnyConstruction(t *testing.T) {
	for _, first := range []string{"success", "nil inspector", "error", "panic"} {
		t.Run(first, func(t *testing.T) {
			count := track(t)
			firstOwner := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
				switch first {
				case "nil inspector":
					return nil, nil
				case "error":
					return nil, errors.New(privateDetail)
				case "panic":
					panic(privateDetail)
				default:
					return inspectFunc(func(context.Context, module.TableRequest) ([]module.TableObservation, error) {
						count.inspect++
						return []module.TableObservation{observed()}, nil
					}), nil
				}
			}}
			secondOwner := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) { panic(privateDetail) }}
			response := invoke(t, t.Context(), installationRequest, []module.Module{firstOwner, passiveModule{count: count}, secondOwner}, false)
			requireCode(t, response, "inspection_ambiguous")
			if count.factory != 0 || count.inspect != 0 {
				t.Fatalf("constructed a factory before counting every owner: %#v", count)
			}
		})
	}
}

func TestBootstrapNilModulesFailWithoutCallingAnyFactory(t *testing.T) {
	var typedNil *nilOwner
	for _, value := range []struct {
		name   string
		module module.Module
	}{
		{"nil", nil}, {"typed nil owner", typedNil},
	} {
		for _, position := range []string{"alone", "before owner", "after owner"} {
			t.Run(value.name+"/"+position, func(t *testing.T) {
				count := track(t)
				nilFactoryCalls = 0
				validOwner := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) { panic(privateDetail) }}
				modules := []module.Module{value.module}
				if position == "before owner" {
					modules = append(modules, validOwner)
				}
				if position == "after owner" {
					modules = append([]module.Module{validOwner}, modules...)
				}
				response := invoke(t, t.Context(), installationRequest, modules, false)
				requireCode(t, response, "inspection_module")
				if count.factory != 0 || nilFactoryCalls != 0 {
					t.Fatalf("called a factory in invalid composition: %#v / %d", count, nilFactoryCalls)
				}
			})
		}
	}
}

func TestBootstrapFactoryFailuresAreSanitized(t *testing.T) {
	var pointer *nilPointerInspector
	var function nilFunctionInspector
	var mapping nilMapInspector
	for _, test := range []struct {
		name      string
		construct func() (module.StoreInspector, error)
	}{
		{"nil factory callback", nil},
		{"nil inspector", func() (module.StoreInspector, error) { return nil, nil }},
		{"typed nil pointer inspector", func() (module.StoreInspector, error) { return pointer, nil }},
		{"typed nil function inspector", func() (module.StoreInspector, error) { return function, nil }},
		{"typed nil map inspector", func() (module.StoreInspector, error) { return mapping, nil }},
		{"plain error", func() (module.StoreInspector, error) { return nil, errors.New(privateDetail) }},
		{"typed error", func() (module.StoreInspector, error) {
			return nil, errs.New(errs.Unavailable, "fixture.private_factory_code", privateDetail)
		}},
		{"panic", func() (module.StoreInspector, error) { panic(privateDetail) }},
		{"nil panic", func() (module.StoreInspector, error) { panic(nil) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			count := track(t)
			nilInspectorCalls = 0
			moduleValue := &owner{passiveModule: passiveModule{count: count}, construct: test.construct}
			response := invoke(t, t.Context(), installationRequest, []module.Module{moduleValue}, false)
			requireCode(t, response, "inspection_factory")
			if count.factory != 1 || count.inspect != 0 || nilInspectorCalls != 0 {
				t.Fatalf("factory/inspection counts = %#v / nil %d", count, nilInspectorCalls)
			}
		})
	}
}

func TestBootstrapInspectionPanicsAreSanitized(t *testing.T) {
	for _, payload := range []any{privateDetail, nil} {
		name := "private payload"
		if payload == nil {
			name = "nil payload"
		}
		t.Run(name, func(t *testing.T) {
			count := track(t)
			moduleValue := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
				return inspectFunc(func(context.Context, module.TableRequest) ([]module.TableObservation, error) {
					count.inspect++
					panic(payload)
				}), nil
			}}
			response := invoke(t, t.Context(), installationRequest, []module.Module{moduleValue}, false)
			requireCode(t, response, "inspection_incomplete")
			if count.factory != 1 || count.inspect != 1 {
				t.Fatalf("wrong call counts: %#v", count)
			}
		})
	}
}

func TestBootstrapPartialObservationsSurviveMethodErrorsAndCancellation(t *testing.T) {
	for _, test := range []struct {
		name    string
		failure error
		want    string
	}{
		{"plain method error", errors.New(privateDetail), "database inspection did not complete"},
		{"typed method error", errs.Wrap(errors.New(privateDetail), errs.Unavailable, "fixture.partial_enumeration"), "fixture.partial_enumeration"},
		{"cancellation", context.Canceled, context.Canceled.Error()},
		{"deadline", context.DeadlineExceeded, context.DeadlineExceeded.Error()},
	} {
		t.Run(test.name, func(t *testing.T) {
			count := track(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			moduleValue := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
				return inspectFunc(func(got context.Context, _ module.TableRequest) ([]module.TableObservation, error) {
					count.inspect++
					if test.failure == context.Canceled {
						cancel()
						if got.Err() != context.Canceled {
							t.Fatal("inspection context did not receive cancellation")
						}
					}
					return []module.TableObservation{observed()}, test.failure
				}), nil
			}}
			response := invoke(t, ctx, installationRequest, []module.Module{moduleValue}, false)
			if response.Error != test.want || len(response.Observations) != 1 || !reflect.DeepEqual(response.Observations[0].Present, []string{"present_rows"}) || !reflect.DeepEqual(response.Observations[0].Missing, []string{"missing_rows"}) || count.factory != 1 || count.inspect != 1 {
				t.Fatalf("partial observations or method error changed: %#v; %#v", count, response)
			}
		})
	}
}

func TestBootstrapInvalidEmptyAndCancelledRequestsSkipConstruction(t *testing.T) {
	for name, request := range map[string]string{
		"missing JSON": "", "null": "null", "missing fields": "{}",
		"unknown secret":  `{"installation":[],"scoped":[],"scopedMigrations":[],"dsn":"` + privateDetail + `"}`,
		"wrong case":      `{"Installation":[],"scoped":[],"scopedMigrations":[]}`,
		"duplicate field": `{"installation":[],"installation":[],"scoped":[],"scopedMigrations":[]}`,
		"invalid table":   `{"installation":[""],"scoped":[],"scopedMigrations":[]}`,
		"removed names":   `{"landlord":[],"tenant":[],"tenantMigrations":[]}`,
		"trailing JSON":   installationRequest + " {}",
		"empty":           `{"installation":[],"scoped":[],"scopedMigrations":[]}`,
		"canceled":        installationRequest, "expired deadline": installationRequest,
	} {
		t.Run(name, func(t *testing.T) {
			count := track(t)
			ctx := t.Context()
			want := "core.module.inspection_request"
			if name == "empty" {
				want = ""
			}
			if name == "canceled" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				want = context.Canceled.Error()
			}
			if name == "expired deadline" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, time.Now().Add(-time.Second))
				defer cancel()
				want = context.DeadlineExceeded.Error()
			}
			moduleValue := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) { panic(privateDetail) }}
			response := invoke(t, ctx, request, []module.Module{moduleValue}, false)
			if response.Error != want || len(response.Observations) != 0 || count.factory != 0 || count.inspect != 0 {
				t.Fatalf("invalid/empty/cancelled request constructed a factory or changed the error: %#v; %#v", count, response)
			}
		})
	}
}
