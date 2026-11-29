// Package requestmemo keeps values read once per request or job attempt
// (PERF-F6, PA-06): effective settings, the reader's locale formats, a
// tenant's published translation overrides. A page that reads a setting or
// translates a string N times then makes one lookup, also from the search
// providers, jobs and detached goroutines that share the request's values.
//
// Scope: core/http.Correlation installs a fresh Memo for every request; the
// jobs worker installs one per attempt; requestcontext.Detach snapshots carry
// it. A Memo is never shared between requests, jobs or attempts. Inside one,
// every value is keyed by its name, the realm (landlord, or tenant and
// connection, from the context's tenant scope), a user and an optional
// extra part, so no value is reused for another tenant, realm or user.
// Without a Memo in the context, Load simply loads (console commands,
// seeders, tests).
//
// Invalidation: a write of anything memoised calls Forget on its context
// once it is done, which drops every value of the Memo; the request then
// reads its own change. Changes made by others are seen from the next
// request or attempt.
//
// Values are shared by every caller: store only values nobody mutates, and
// copy maps and slices before handing them out. Errors are returned unchanged
// and never stored; there is no single flight, so one goroutine's deadline
// never answers another's lookup.
package requestmemo

import (
	"context"
	"sync"

	"github.com/gorazana/core/contracts"
)

// MaxValues bounds the values one Memo stores; beyond it answers stay
// correct but are not stored.
const MaxValues = 1024

// Key identifies one memoised value.
type Key struct {
	Name       string
	scoped     bool
	connection string
	tenant     uint
	User       uint
	Extra      string
}

// KeyFor is the key of name for user (0: none) in ctx's realm.
func KeyFor(ctx context.Context, name string, user uint, extra string) Key {
	key := Key{Name: name, User: user, Extra: extra}
	if scope, ok := contracts.TenantScopeFrom(ctx); ok {
		key.scoped, key.connection, key.tenant = true, scope.Connection, scope.TenantID
	}
	return key
}

// Memo holds the values of one request or job attempt. It is safe for
// concurrent use.
type Memo struct {
	mu     sync.Mutex
	gen    uint64
	values map[Key]any
}

// New returns an empty Memo.
func New() *Memo { return &Memo{values: map[Key]any{}} }

type contextKey struct{}

// ContextKey is the key a Memo is installed under (core/http installs it on
// the request with WithValue).
func ContextKey() any { return contextKey{} }

// With returns ctx carrying a fresh Memo.
func With(ctx context.Context) context.Context { return context.WithValue(ctx, contextKey{}, New()) }

// From is ctx's Memo, or nil.
func From(ctx context.Context) *Memo {
	if ctx == nil {
		return nil
	}
	memo, _ := ctx.Value(contextKey{}).(*Memo)
	return memo
}

// Forget drops every value of ctx's Memo (a no-op without one).
func Forget(ctx context.Context) {
	if memo := From(ctx); memo != nil {
		memo.Forget()
	}
}

// Forget drops every value; a load in flight is not stored.
func (m *Memo) Forget() {
	m.mu.Lock()
	m.gen++
	clear(m.values)
	m.mu.Unlock()
}

// Load returns the value stored under key in ctx's Memo, or loads it and
// stores it unless a Forget ran meanwhile. A load error is returned
// unchanged and nothing is stored. Without a Memo it just loads.
func Load[T any](ctx context.Context, key Key, load func(context.Context) (T, error)) (T, error) {
	memo := From(ctx)
	if memo == nil {
		return load(ctx)
	}
	memo.mu.Lock()
	if value, ok := memo.values[key].(T); ok {
		memo.mu.Unlock()
		return value, nil
	}
	gen := memo.gen
	memo.mu.Unlock()
	value, err := load(ctx)
	if err != nil {
		return value, err
	}
	memo.mu.Lock()
	if memo.gen == gen && len(memo.values) < MaxValues {
		memo.values[key] = value
	}
	memo.mu.Unlock()
	return value, nil
}
