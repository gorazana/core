package fake

import (
	"context"
	"net"
	"slices"
	"strings"
	"sync"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// State is a fake tenant's availability.
type State int

const (
	Active    State = iota // Enter succeeds
	Suspended              // Enter answers errs.Forbidden
	Moving                 // Enter answers errs.Unavailable
	Archived               // Enter answers errs.Forbidden; After omits it
)

// Tenants is an in-memory tenancy.Tenants with real operation locks: Enter
// and EnterHost take a tenant's shared lock and Exclusive (a move, restore or
// purge) waits until every shared holder released. Hosts not added answer
// errs.NotFound unless they are installation hosts. Reassign moves a host
// under its owner's exclusive lock, as ADR-23 R61.1 requires of every writer
// that takes a host away from a tenant.
type Tenants struct {
	mu           sync.Mutex
	changed      *sync.Cond
	tenants      map[scope.TenantID]*tenantState
	hosts        map[string]scope.TenantID
	installation map[string]bool
	single       scope.TenantID
	singleErr    error
	resolveAll   bool
}

type tenantState struct {
	tenant    tenancy.Tenant
	state     State
	shared    int
	exclusive bool
}

// NewTenants returns an empty Tenants fake.
func NewTenants() *Tenants {
	f := &Tenants{tenants: map[scope.TenantID]*tenantState{}, hosts: map[string]scope.TenantID{}, installation: map[string]bool{}}
	f.changed = sync.NewCond(&f.mu)
	return f
}

// NewSingleTenants returns the fake of an application with exactly one
// tenant: Single reports it and every host resolves to it.
func NewSingleTenants(id scope.TenantID, name string) *Tenants {
	f := NewTenants()
	f.Add(tenancy.Tenant{ID: id, Name: name, Active: true})
	f.single, f.resolveAll = id, true
	return f
}

var _ tenancy.Tenants = (*Tenants)(nil)

// Add stores tenant (Active decides Find's answer, never Enter's) with the
// hosts that resolve to it.
func (f *Tenants) Add(tenant tenancy.Tenant, hosts ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tenants[tenant.ID] = &tenantState{tenant: tenant}
	for _, host := range hosts {
		f.hosts[strings.ToLower(host)] = tenant.ID
	}
}

// Reassign moves host to tenant to. It takes the current owner's exclusive
// operation lock first, so it returns only once every request entered
// through the host released it, and the move has committed when it returns.
func (f *Tenants) Reassign(ctx context.Context, host string, to scope.TenantID) error {
	host = strings.ToLower(host)
	f.mu.Lock()
	owner, owned := f.hosts[host]
	_, known := f.tenants[to]
	f.mu.Unlock()
	if !known {
		return errs.New(errs.NotFound, "fake.tenancy.not_found", "")
	}
	if owned {
		release, err := f.Exclusive(ctx, owner)
		if err != nil {
			return err
		}
		defer release()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hosts[host] = to
	return nil
}

// Installation makes hosts resolve to 0.
func (f *Tenants) Installation(hosts ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, host := range hosts {
		f.installation[strings.ToLower(host)] = true
	}
}

// Set changes a tenant's availability.
func (f *Tenants) Set(id scope.TenantID, state State) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tenants[id]; ok {
		t.state = state
	}
}

// Held reports how many shared holders a tenant has now.
func (f *Tenants) Held(id scope.TenantID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t, ok := f.tenants[id]; ok {
		return t.shared
	}
	return 0
}

// Exclusive takes a tenant's exclusive operation lock, waiting for every
// shared holder to release. It fails with ctx's error when ctx ends first.
func (f *Tenants) Exclusive(ctx context.Context, id scope.TenantID) (release func(), err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	if !ok {
		return nil, errs.New(errs.NotFound, "fake.tenancy.not_found", "")
	}
	stop := context.AfterFunc(ctx, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.changed.Broadcast()
	})
	defer stop()
	for t.shared > 0 || t.exclusive {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		f.changed.Wait()
	}
	t.exclusive = true
	return f.releaser(func() { t.exclusive = false }), nil
}

// FailSingle makes Single answer (0, true, err), as a single-tenant
// application whose tenant is not provisioned yet (ADR-23 R60.1); nil
// restores the normal answer.
func (f *Tenants) FailSingle(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.singleErr = err
}

func (f *Tenants) Single(ctx context.Context) (scope.TenantID, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.singleErr != nil {
		return 0, true, f.singleErr
	}
	return f.single, f.single != 0, nil
}

func (f *Tenants) Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]tenancy.Tenant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	found := map[scope.TenantID]tenancy.Tenant{}
	for _, id := range ids {
		if t, ok := f.tenants[id]; ok {
			found[id] = t.tenant
		}
	}
	return found, nil
}

func (f *Tenants) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errs.New(errs.Invalid, "fake.tenancy.limit", "")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []scope.TenantID
	for id, t := range f.tenants {
		if id > after && t.state != Archived {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(limit, len(ids))], nil
}

// EnterHost maps the request's host and enters its tenant (ADR-23 R61.1):
// the binding is read again under the tenant's shared lock, and one change
// is retried before it answers errs.Unavailable tenancy.host.changing.
func (f *Tenants) EnterHost(ctx context.Context, req security.Request) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	host := ""
	if req != nil {
		host = strings.ToLower(req.Host())
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
	}
	if host == "" {
		return nil, nil, errs.New(errs.Invalid, "fake.tenancy.host.invalid", "")
	}
	for range 2 {
		id, err := f.owner(host)
		if err != nil {
			return nil, nil, err
		}
		if id == 0 {
			return ctx, func() {}, nil
		}
		scoped, release, err := f.Enter(ctx, id)
		if err != nil {
			return nil, nil, err
		}
		if again, err := f.owner(host); err == nil && again == id {
			return scoped, release, nil
		}
		release()
	}
	return nil, nil, errs.New(errs.Unavailable, "tenancy.host.changing", "")
}

// owner is the tenant a host maps to now: 0 for an installation host.
func (f *Tenants) owner(host string) (scope.TenantID, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.resolveAll {
		return f.single, nil
	}
	if f.installation[host] {
		return 0, nil
	}
	if id, ok := f.hosts[host]; ok {
		return id, nil
	}
	return 0, errs.New(errs.NotFound, "fake.tenancy.unknown_host", "")
}

func (f *Tenants) Enter(ctx context.Context, id scope.TenantID) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if id == 0 {
		return nil, nil, errs.New(errs.Invalid, "fake.tenancy.tenant_required", "")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.tenants[id]
	switch {
	case !ok:
		return nil, nil, errs.New(errs.NotFound, "fake.tenancy.not_found", "")
	case t.state == Suspended:
		return nil, nil, errs.New(errs.Forbidden, "fake.tenancy.suspended", "")
	case t.state == Archived:
		return nil, nil, errs.New(errs.Forbidden, "fake.tenancy.archived", "")
	case t.state == Moving || t.exclusive:
		return nil, nil, errs.New(errs.Unavailable, "fake.tenancy.busy", "")
	}
	t.shared++
	return scope.WithTenant(ctx, id), f.releaser(func() { t.shared-- }), nil
}

// releaser runs undo once, under the fake's lock, and wakes waiters.
func (f *Tenants) releaser(undo func()) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			undo()
			f.changed.Broadcast()
		})
	}
}

// Stores is an in-memory tenancy.Stores: each tenant's store is the one Place
// set, else the default store. It answers without Enter (ADR-23 R60.8),
// refuses tenant 0, answers errs.Unavailable for a busy tenant and
// errs.NotFound for a removed one. After lists the tenants Add or Place
// named and Remove did not (archived ones included: the fake keeps no
// tenant status, ADR-23 R61.5).
type Stores struct {
	mu       sync.Mutex
	fallback tenancy.Store
	placed   map[scope.TenantID]tenancy.Store
	existing map[scope.TenantID]bool
	busy     map[scope.TenantID]bool
	removed  map[scope.TenantID]bool
}

// NewStores returns a Stores fake placing every tenant in fallback.
func NewStores(fallback tenancy.Store) *Stores {
	return &Stores{fallback: fallback, placed: map[scope.TenantID]tenancy.Store{}, existing: map[scope.TenantID]bool{}, busy: map[scope.TenantID]bool{}, removed: map[scope.TenantID]bool{}}
}

// Add makes tenants exist in fallback, so that After lists them.
func (f *Stores) Add(ids ...scope.TenantID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		f.existing[id] = true
	}
}

// Busy marks a tenant as moving or restoring until done is called.
func (f *Stores) Busy(id scope.TenantID) (done func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.busy[id] = true
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.busy, id)
	}
}

// Remove makes a tenant unknown: Locate answers errs.NotFound and After omits
// it.
func (f *Stores) Remove(id scope.TenantID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed[id] = true
}

var _ tenancy.Stores = (*Stores)(nil)

// Place puts a tenant in store; After lists it.
func (f *Stores) Place(id scope.TenantID, store tenancy.Store) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.placed[id] = store
	f.existing[id] = true
}

func (f *Stores) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errs.New(errs.Invalid, "fake.tenancy.limit", "")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var ids []scope.TenantID
	for id := range f.existing {
		if id > after && !f.removed[id] {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(limit, len(ids))], nil
}

func (f *Stores) Locate(ctx context.Context, id scope.TenantID) (tenancy.Store, error) {
	if err := ctx.Err(); err != nil {
		return tenancy.Store{}, err
	}
	if id == 0 {
		return tenancy.Store{}, errs.New(errs.Invalid, "fake.tenancy.tenant_required", "")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case f.removed[id]:
		return tenancy.Store{}, errs.New(errs.NotFound, "fake.tenancy.not_found", "")
	case f.busy[id]:
		return tenancy.Store{}, errs.New(errs.Unavailable, "fake.tenancy.busy", "")
	}
	if store, ok := f.placed[id]; ok {
		return store, nil
	}
	return f.fallback, nil
}
