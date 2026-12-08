package fake

import (
	"context"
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
)

// Tenants is an in-memory tenancy.Tenants with real operation locks: Enter
// takes a tenant's shared lock and Exclusive (a move, restore or purge) waits
// until every shared holder released. Hosts not added resolve to
// errs.NotFound unless they are installation hosts.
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
	for id := range f.tenants {
		if id > after {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids[:min(limit, len(ids))], nil
}

func (f *Tenants) Resolve(ctx context.Context, req security.Request) (scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.resolveAll {
		return f.single, nil
	}
	if req == nil {
		return 0, errs.New(errs.NotFound, "fake.tenancy.unknown_host", "")
	}
	host := strings.ToLower(req.Host())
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
// errs.NotFound for a removed one.
type Stores struct {
	mu       sync.Mutex
	fallback tenancy.Store
	placed   map[scope.TenantID]tenancy.Store
	busy     map[scope.TenantID]bool
	removed  map[scope.TenantID]bool
}

// NewStores returns a Stores fake placing every tenant in fallback.
func NewStores(fallback tenancy.Store) *Stores {
	return &Stores{fallback: fallback, placed: map[scope.TenantID]tenancy.Store{}, busy: map[scope.TenantID]bool{}, removed: map[scope.TenantID]bool{}}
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

// Remove makes a tenant unknown: Locate answers errs.NotFound.
func (f *Stores) Remove(id scope.TenantID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed[id] = true
}

var _ tenancy.Stores = (*Stores)(nil)

// Place puts a tenant in store.
func (f *Stores) Place(id scope.TenantID, store tenancy.Store) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.placed[id] = store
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
