package module

import "sync"

// frozenLists caches each registration list in owner order once the
// registry is finalized (PERF-F6, PA-14). Before, every list call (for
// example each licensing decision) re-validated the registry, re-reading and
// parsing the help catalogues, and re-sorted the list. After Finalize no
// registration is accepted, so a list's order never changes; callers get a
// fresh copy of the slice and cannot change the cache through it.
type frozenLists struct {
	mu    sync.Mutex
	lists map[any]any // first entry's address → ordered values
}

// frozenOrdered returns a copy of the cached owner order of entries, building
// it on first use; ok is false before Finalize. The backing array of a frozen
// list never changes, so its first element's address identifies it.
func frozenOrdered[T any](r *Registry, entries []entry[T]) ([]T, bool) {
	if !r.finalized {
		return nil, false
	}
	if len(entries) == 0 {
		return []T{}, true
	}
	key := any(&entries[0])
	r.frozen.mu.Lock()
	cached, ok := r.frozen.lists[key].([]T)
	if !ok {
		sorted := orderedEntries(r, entries)
		cached = make([]T, 0, len(sorted))
		for _, x := range sorted {
			cached = append(cached, x.value)
		}
		if r.frozen.lists == nil {
			r.frozen.lists = map[any]any{}
		}
		r.frozen.lists[key] = cached
	}
	r.frozen.mu.Unlock()
	return append([]T(nil), cached...), true
}
