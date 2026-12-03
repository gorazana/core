package providers

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

func TestCorePurgeSelectsOnlyTheRequestedStoreAndPreservesContext(t *testing.T) {
	for _, tenant := range []scope.TenantID{0, 7} {
		t.Run(map[bool]string{true: "installation", false: "scoped"}[tenant == 0], func(t *testing.T) {
			original := scope.With(context.Background(), scope.Scope{Tenant: 99, Correlation: "purge-proof"})
			req := module.PurgeRequest{Module: "ledger", Tenant: tenant, Names: []string{"ledger.items"}, ExactNames: true, Apply: true, Files: true}
			installation, scoped := 0, 0
			work := func(ctx context.Context, got module.PurgeRequest) (int64, error) {
				if got.Module != req.Module || got.Tenant != tenant || !got.Apply || !got.ExactNames || !got.Files || len(got.Names) != 1 {
					t.Fatalf("request changed: %#v", got)
				}
				if gotScope := scope.From(ctx); gotScope.Tenant != tenant || gotScope.Correlation != "purge-proof" {
					t.Fatalf("request scope = %#v", gotScope)
				}
				return 8, nil
			}
			reports, err := purgeWorkspace(original, req,
				func(ctx context.Context, req module.PurgeRequest) (int64, error) {
					installation++
					return work(ctx, req)
				},
				func(ctx context.Context, req module.PurgeRequest) (int64, error) { scoped++; return work(ctx, req) },
			)
			if err != nil || len(reports) != 1 || reports[0].Key != "core.workspace_apps" || reports[0].Rows != 8 || reports[0].Files != 0 || reports[0].Label != "core.purge_workspace_apps" {
				t.Fatalf("purge = %#v, %v", reports, err)
			}
			if tenant == 0 && (installation != 1 || scoped != 0) || tenant != 0 && (installation != 0 || scoped != 1) {
				t.Fatalf("wrong store callbacks: installation=%d scoped=%d", installation, scoped)
			}
			if scope.From(original).Tenant != 99 {
				t.Fatal("mutated caller scope")
			}
		})
	}
}

func TestCorePurgeKeepsPartialReportsAndThePrivateCause(t *testing.T) {
	cause := errors.New("private database detail")
	work := func(context.Context, module.PurgeRequest) (int64, error) { return 3, cause }
	reports, err := purgeWorkspace(context.Background(), module.PurgeRequest{Module: "ledger"}, work, work)
	if len(reports) != 1 || reports[0].Rows != 3 || !errors.Is(err, cause) || errs.KindOf(err) != errs.Unavailable || err.Error() == cause.Error() {
		t.Fatalf("partial result = %#v, %v", reports, err)
	}
}

func TestCorePurgeRejectsInvalidAndCancelledCallsBeforeStorage(t *testing.T) {
	calls := 0
	work := func(context.Context, module.PurgeRequest) (int64, error) { calls++; return 0, nil }
	for _, input := range []struct {
		ctx context.Context
		key string
	}{
		{context.Background(), ""},
		{context.Background(), "_bad"},
		{context.Background(), "A"},
		{context.Background(), "foreign.key"},
		{nil, "ledger"},
	} {
		if _, err := purgeWorkspace(input.ctx, module.PurgeRequest{Module: input.key}, work, work); errs.KindOf(err) != errs.Invalid {
			t.Errorf("invalid input (nil context=%v, module=%q) = %v", input.ctx == nil, input.key, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := purgeWorkspace(ctx, module.PurgeRequest{Module: "ledger"}, work, work); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled purge = %v", err)
	}
	if calls != 0 {
		t.Fatalf("invalid calls reached storage %d times", calls)
	}
}
