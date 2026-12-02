// Package permissionset keeps the effective permission names of the actors
// checked during one request or one job attempt (PERF-F4, PA-05), so a page
// that checks N abilities makes one grant lookup per actor instead of N.
//
// Scope: core/http.Correlation installs a fresh Cache for every request (any
// method); the jobs worker installs one per attempt. A Cache is never shared
// between requests, jobs or attempts, and inside one it keys every set by
// realm (installation, or tenant and unit) and user, so no set is reused
// for another user, tenant or realm. Without a Cache in the context, callers
// fall back to their uncached lookup (console commands, seeders).
//
// Invalidation rule: every method that writes account existence, status or
// password, role membership, grants or the permission catalogue calls Forget
// on its context once the write is done (the access repositories defer
// grantsChanged). A request that changes grants and checks again therefore
// sees its own change; changes made by others are seen from the next request
// or job attempt.
//
// Errors are returned unchanged and never stored; there is no single-flight,
// so one goroutine's deadline or cancellation never answers another's check.
//
// Identity snapshots (PERF-F5, PA-04): the same Cache also keeps the signed-in
// identity of each actor looked up during the request (Actor), so the shell,
// audit, support and licensing share one account read. Snapshots share the
// sets' scope (request, job attempt or report schedule), key (realm and user)
// and invalidation: every repository method that writes account existence,
// status, name, email or roles calls Forget (grantsChanged), as does a
// credential change (forgetValidated). Copies are returned, so a caller that
// edits its answer never changes another's.
package permissionset

import (
	"context"
	"slices"
	"sync"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
)

// MaxSets bounds the sets one Cache stores; beyond it answers stay correct
// but are not stored.
const MaxSets = 256

// Key identifies one actor's set: the realm (installation, or tenant and
// unit) and the user.
type Key struct {
	tenant kernelscope.TenantID
	unit   string
	user   uint
}

// KeyFor is the key of user's set in ctx's realm. It uses the same test as
// the permission checker to tell the tenant realm from the landlord realm.
func KeyFor(ctx context.Context, user uint) Key {
	key := Key{user: user}
	if scope := kernelscope.From(ctx); scope.Tenant != 0 {
		key.tenant, key.unit = scope.Tenant, scope.Unit
	}
	return key
}

// Loader returns the effective permission names of user in ctx's realm.
type Loader func(ctx context.Context, user uint) ([]string, error)

// Cache holds immutable permission sets for one request or job attempt. It is
// safe for concurrent use.
type Cache struct {
	mu     sync.Mutex
	gen    uint64
	sets   map[Key]map[string]struct{}
	actors map[Key]*contracts.WorkspaceActor
}

// New returns an empty Cache.
func New() *Cache {
	return &Cache{sets: map[Key]map[string]struct{}{}, actors: map[Key]*contracts.WorkspaceActor{}}
}

type contextKey struct{}

// ContextKey is the context key a Cache is installed under (core/http
// installs it on the request with WithValue).
func ContextKey() any { return contextKey{} }

// With returns ctx carrying a fresh Cache.
func With(ctx context.Context) context.Context {
	return context.WithValue(ctx, contextKey{}, New())
}

// From is ctx's Cache, or nil.
func From(ctx context.Context) *Cache {
	if ctx == nil {
		return nil
	}
	cache, _ := ctx.Value(contextKey{}).(*Cache)
	return cache
}

// Forget drops every set of ctx's Cache (a no-op without one): the next check
// reloads.
func Forget(ctx context.Context) {
	if cache := From(ctx); cache != nil {
		cache.Forget()
	}
}

// Forget drops every set; a load in flight is not stored.
func (c *Cache) Forget() {
	c.mu.Lock()
	c.gen++
	clear(c.sets)
	clear(c.actors)
	c.mu.Unlock()
}

// Generation counts Forget calls.
func (c *Cache) Generation() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen
}

// Allows reports whether user holds permission in ctx's realm, loading the
// user's set at most once until the next Forget. User 0 and an empty
// permission deny without a load. A load error is returned unchanged and
// nothing is stored.
func (c *Cache) Allows(ctx context.Context, user uint, permission string, load Loader) (bool, error) {
	if user == 0 || permission == "" {
		return false, nil
	}
	key := KeyFor(ctx, user)
	c.mu.Lock()
	set, ok := c.sets[key]
	gen := c.gen
	c.mu.Unlock()
	if ok {
		_, allowed := set[permission]
		return allowed, nil
	}
	names, err := load(ctx, user)
	if err != nil {
		return false, err
	}
	set = make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	c.mu.Lock()
	if c.gen == gen && len(c.sets) < MaxSets {
		c.sets[key] = set
	}
	c.mu.Unlock()
	_, allowed := set[permission]
	return allowed, nil
}

// Peek answers from a stored set only: found is false when user's set in
// ctx's realm has not been loaded (or was forgotten). It never loads and
// never stores, so batch checks (PERF-F15a) can answer the users already
// known and read the rest together. A nil Cache, user 0 and an empty
// permission are never found.
func (c *Cache) Peek(ctx context.Context, user uint, permission string) (allowed, found bool) {
	if c == nil || user == 0 || permission == "" {
		return false, false
	}
	key := KeyFor(ctx, user)
	c.mu.Lock()
	set, ok := c.sets[key]
	c.mu.Unlock()
	if !ok {
		return false, false
	}
	_, allowed = set[permission]
	return allowed, true
}

// ActorLoader returns the identity of user in ctx's realm, or nil when there
// is no active account.
type ActorLoader func(ctx context.Context, user uint) (*contracts.WorkspaceActor, error)

// Actor returns user's identity in ctx's realm, loading it at most once until
// the next Forget. A nil answer (no active account) is kept too. User 0 and a
// nil Cache always load and keep nothing; a load error is returned unchanged
// and nothing is stored. The answer is a copy.
func (c *Cache) Actor(ctx context.Context, user uint, load ActorLoader) (*contracts.WorkspaceActor, error) {
	if c == nil || user == 0 {
		return load(ctx, user)
	}
	key := KeyFor(ctx, user)
	c.mu.Lock()
	actor, ok := c.actors[key]
	gen := c.gen
	c.mu.Unlock()
	if ok {
		return copyActor(actor), nil
	}
	actor, err := load(ctx, user)
	if err != nil {
		return nil, err
	}
	stored := copyActor(actor)
	c.mu.Lock()
	if c.gen == gen && len(c.actors) < MaxSets {
		c.actors[key] = stored
	}
	c.mu.Unlock()
	return copyActor(stored), nil
}

func copyActor(actor *contracts.WorkspaceActor) *contracts.WorkspaceActor {
	if actor == nil {
		return nil
	}
	out := *actor
	out.Roles = slices.Clone(actor.Roles)
	return &out
}
