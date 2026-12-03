// Package fake supplies programmable tenancy ports for consumers' tests.
package fake

import (
	"context"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// StorePurges delegates each operation to its configured function. An
// unconfigured operation is unavailable; it never reports a successful purge.
type StorePurges struct {
	InspectFunc func(context.Context, tenancy.StorePurge, func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error)
	PurgeFunc   func(context.Context, tenancy.StorePurge, func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error)
}

var _ tenancy.StorePurges = (*StorePurges)(nil)

func (f *StorePurges) Inspect(ctx context.Context, p tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	if f == nil || f.InspectFunc == nil {
		return tenancy.StorePurgeReport{}, errs.New(errs.Unavailable, "", "")
	}
	return f.InspectFunc(ctx, p, each)
}

func (f *StorePurges) Purge(ctx context.Context, p tenancy.StorePurge, each func(context.Context, scope.TenantID) error) (tenancy.StorePurgeReport, error) {
	if f == nil || f.PurgeFunc == nil {
		return tenancy.StorePurgeReport{}, errs.New(errs.Unavailable, "", "")
	}
	return f.PurgeFunc(ctx, p, each)
}
