// Package fake supplies an in-memory units directory for consumers' tests.
//
// Layer: testing
package fake

import (
	"context"
	"slices"
	"sync"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/units"
	"github.com/gorazana/core/kernel/scope"
)

// SessionKey is the session value Resolve reads as the chosen working unit.
const SessionKey = "fake_units_unit"

// Directory is an in-memory units.Directory of one tenant. A unit covers
// itself, its descendants and, for a team, the units Cover links to it and
// their descendants.
type Directory struct {
	mu      sync.Mutex
	units   map[string]units.Unit
	covers  map[string][]string
	members map[scope.ActorID][]string
}

// NewDirectory returns an empty Directory.
func NewDirectory() *Directory {
	return &Directory{units: map[string]units.Unit{}, covers: map[string][]string{}, members: map[scope.ActorID][]string{}}
}

var _ units.Directory = (*Directory)(nil)

// Add stores units; a Parent must be added first or later, never be cyclic.
func (f *Directory) Add(list ...units.Unit) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range list {
		f.units[u.Ref] = u
	}
}

// Cover links team to the units it covers.
func (f *Directory) Cover(team string, covered ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.covers[team] = append(f.covers[team], covered...)
}

// Join makes actor a direct member of refs.
func (f *Directory) Join(actor scope.ActorID, refs ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[actor] = append(f.members[actor], refs...)
}

func (f *Directory) Find(ctx context.Context, refs ...string) (map[string]units.Unit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	found := map[string]units.Unit{}
	for _, ref := range refs {
		if u, ok := f.units[ref]; ok {
			found[ref] = u
		}
	}
	return found, nil
}

// MemberOf lists the actor's units and every ancestor of them.
func (f *Directory) MemberOf(ctx context.Context, actor scope.ActorID) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var refs []string
	for _, ref := range f.members[actor] {
		for ref != "" && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
			ref = f.units[ref].Parent
		}
	}
	slices.Sort(refs)
	return refs, nil
}

func (f *Directory) Within(ctx context.Context, unit, inner string) (bool, error) {
	covered, err := f.Covered(ctx, unit)
	return slices.Contains(covered, inner), err
}

func (f *Directory) Covered(ctx context.Context, unit string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.units[unit]; !ok {
		return nil, nil
	}
	seen := map[string]bool{}
	f.cover(unit, seen)
	refs := make([]string, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	return refs, nil
}

func (f *Directory) cover(unit string, seen map[string]bool) {
	if seen[unit] {
		return
	}
	seen[unit] = true
	for ref, u := range f.units {
		if u.Parent == unit {
			f.cover(ref, seen)
		}
	}
	for _, ref := range f.covers[unit] {
		f.cover(ref, seen)
	}
}

// Resolve returns the session's SessionKey value when the actor in ctx
// reaches it, else "".
func (f *Directory) Resolve(ctx context.Context, req security.Request) (string, error) {
	if req == nil {
		return "", nil
	}
	chosen := req.Session(SessionKey)
	if chosen == "" {
		return "", nil
	}
	member, err := f.MemberOf(ctx, scope.From(ctx).Actor.ID)
	if err != nil {
		return "", err
	}
	for _, m := range member {
		if ok, err := f.Within(ctx, m, chosen); err != nil || ok {
			if err != nil {
				return "", err
			}
			return chosen, nil
		}
	}
	return "", nil
}
