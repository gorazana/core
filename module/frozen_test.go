package module

import (
	"errors"
	"slices"
	"sync"
	"testing"
)

// PERF-F6 (PA-14): after Finalize the lists are validated once and cached;
// each call returns the same owner order in a fresh slice that callers can
// change without changing the registry.
func TestFrozenListsAreCachedCopies(t *testing.T) {
	r := New("core", "a", "b")
	r.LandlordTables("b", "b_items")
	r.LandlordTables("a", "a_items", "a_more")
	before, err := r.LandlordTableList()
	if err != nil {
		t.Fatal(err)
	}
	app := &runtimeApp{}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	first, err := r.LandlordTableList()
	if err != nil || !slices.Equal(first, before) || !slices.Equal(first, []string{"a_items", "a_more", "b_items"}) {
		t.Fatalf("frozen list = %v, %v; before Finalize %v", first, err, before)
	}
	first[0] = "changed"
	_ = append(first[:1], "appended")
	again, _ := r.LandlordTableList()
	if !slices.Equal(again, before) {
		t.Fatalf("a caller changed the cached list: %v", again)
	}
	empty, err := r.JobTypeList()
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty frozen list = %#v, %v", empty, err)
	}
	var wg sync.WaitGroup
	for range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 100 {
				list, err := r.LandlordTableList()
				if err != nil || !slices.Equal(list, before) {
					t.Errorf("concurrent read = %v, %v", list, err)
					return
				}
				list[2] = "mine"
			}
		}()
	}
	wg.Wait()
}

// After Finalize, Validate no longer re-checks (and re-parses the help
// catalogues): it already passed and the registry cannot change.
func TestFrozenRegistryValidatesOnce(t *testing.T) {
	r := New("core", "a")
	app := &runtimeApp{}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	// A defect injected behind the registry's back is not looked at again.
	r.errors = append(r.errors, errors.New("injected"))
	if err := r.Validate(); err != nil {
		t.Fatalf("frozen Validate re-checked: %v", err)
	}
}
