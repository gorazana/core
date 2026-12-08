package tenancy

import (
	"context"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
)

// Tenant is what core needs to know about one tenant.
type Tenant struct {
	ID     scope.TenantID
	Name   string
	Active bool
}

// Tenants lists, resolves and enters tenants (ADR-23 R45).
//
//   - Single reports whether the application runs exactly one tenant and,
//     when it does, which one (ADR-23 R60.1). single is fixed for the
//     process; id is 0 whenever single is false or err is not nil. A
//     single-tenant application whose tenant is not provisioned yet, or whose
//     selection cannot be read, answers (0, true, errs.Unavailable). Once it
//     answered (id, true, nil), every later call returns exactly that. It
//     needs no tenant in scope and takes no lock.
//   - Find omits unknown ids.
//   - After walks tenant ids in ascending order, after the given id (0 starts
//     the walk), with no gaps or repeats; limit outside 1…1000 is errs.Invalid.
//   - Resolve returns 0 for an installation host, the tenant of a tenant host,
//     and errs.NotFound for an unknown host.
//   - Enter checks that the tenant may be used now, takes its shared operation
//     lock (moves, restores and purges take it exclusively) and returns ctx
//     with scope.Tenant set. Id 0 is errs.Invalid, an unknown tenant
//     errs.NotFound, a suspended tenant or one outside its licence
//     errs.Forbidden, a moving or restoring tenant errs.Unavailable. release
//     is idempotent; the caller calls it after its last tenant query or write.
type Tenants interface {
	Single(ctx context.Context) (id scope.TenantID, single bool, err error)
	Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]Tenant, error)
	After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error)
	Resolve(ctx context.Context, req security.Request) (scope.TenantID, error)
	Enter(ctx context.Context, id scope.TenantID) (scoped context.Context, release func(), err error)
}
