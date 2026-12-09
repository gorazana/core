package contracttest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// TenantsFixture adapts a Tenants provider to the suite (ADR-23 R45, R61.1).
//
// A provider that runs one tenant only (core's single-store default) reports
// Reduced true: the suite then needs no installation, unknown or invalid host
// and calls none of Suspend, Busy, Exclusive and Reassign.
type TenantsFixture interface {
	Tenants() tenancy.Tenants
	// Reduced reports a one-tenant provider.
	Reduced() bool
	// Create makes n usable tenants and returns their ids. A reduced fixture
	// is called with n == 1 only.
	Create(t *testing.T, n int) []scope.TenantID
	// Request returns a request for host; Host returns a host of tenant id.
	Request(host string) security.Request
	Host(t *testing.T, id scope.TenantID) string
	// InstallationHost and UnknownHost are hosts resolving to 0 and to none;
	// InvalidHost is a host the provider refuses as malformed.
	InstallationHost() string
	UnknownHost() string
	InvalidHost() string
	// Suspend makes a tenant suspended or outside its licence.
	Suspend(t *testing.T, id scope.TenantID)
	// Busy marks a tenant as moving or restoring until done is called.
	Busy(t *testing.T, id scope.TenantID) (done func())
	// Exclusive takes the tenant's exclusive operation lock (a move), waiting
	// until every holder of Enter released it or ctx ends.
	Exclusive(ctx context.Context, id scope.TenantID) (release func(), err error)
	// Reassign moves host to tenant to, as the provider's own domain
	// management does, and returns only once the move has committed.
	Reassign(t *testing.T, host string, to scope.TenantID) error
}

// Tenants runs the Tenants suite against a fresh fixture per case.
func Tenants(t *testing.T, newFixture func(t *testing.T) TenantsFixture) {
	t.Helper()
	t.Run("Single is stable", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Create(t, 1)
		first, one, err := f.Tenants().Single(t.Context())
		if err != nil {
			t.Fatalf("Single = %v", err)
		}
		for range 3 {
			again, still, err := f.Tenants().Single(t.Context())
			if err != nil || again != first || still != one {
				t.Fatalf("Single changed: (%d, %v, nil) then (%d, %v, %v)", first, one, again, still, err)
			}
		}
		if f.Reduced() && (!one || first != ids[0]) {
			t.Fatalf("Single = (%d, %v, nil); want (%d, true, nil)", first, one, ids[0])
		}
		if !f.Reduced() && (one || first != 0) {
			t.Fatalf("Single = (%d, %v, nil); want (0, false, nil) for a multi-tenant provider", first, one)
		}
	})
	t.Run("Find omits unknown ids", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Create(t, 1)
		unknown := unknownID(ids)
		found, err := f.Tenants().Find(t.Context(), ids[0], unknown)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 || found[ids[0]].ID != ids[0] || !found[ids[0]].Active {
			t.Fatalf("Find = %+v; want only active tenant %d", found, ids[0])
		}
	})
	t.Run("After walks ascending without gaps or repeats", func(t *testing.T) {
		f := newFixture(t)
		n := 5
		if f.Reduced() {
			n = 1
		}
		created := f.Create(t, n)
		var walked []scope.TenantID
		after := scope.TenantID(0)
		for range 100 {
			page, err := f.Tenants().After(t.Context(), after, 2)
			if err != nil {
				t.Fatal(err)
			}
			if len(page) > 2 {
				t.Fatalf("After returned %d ids; limit 2", len(page))
			}
			if len(page) == 0 {
				break
			}
			walked = append(walked, page...)
			after = page[len(page)-1]
		}
		if !slices.IsSorted(walked) || len(slices.Compact(slices.Clone(walked))) != len(walked) {
			t.Fatalf("walk %v is not strictly ascending", walked)
		}
		for _, id := range created {
			if !slices.Contains(walked, id) {
				t.Fatalf("walk %v misses tenant %d", walked, id)
			}
		}
	})
	t.Run("After refuses a limit outside 1 to 1000", func(t *testing.T) {
		f := newFixture(t)
		f.Create(t, 1)
		for _, limit := range []int{0, -1, 1001} {
			if _, err := f.Tenants().After(t.Context(), 0, limit); errs.KindOf(err) != errs.Invalid {
				t.Fatalf("After(limit %d) error = %v; want Invalid", limit, err)
			}
		}
		if _, err := f.Tenants().After(t.Context(), 0, 1000); err != nil {
			t.Fatalf("After(limit 1000) = %v", err)
		}
	})
	t.Run("EnterHost enters a tenant host", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Create(t, 1)
		ctx := scope.With(t.Context(), scope.Scope{Correlation: "contracttest"})
		scoped, release, err := f.Tenants().EnterHost(ctx, f.Request(f.Host(t, ids[0])))
		if err != nil {
			t.Fatalf("EnterHost(tenant host) = %v", err)
		}
		if got := scope.From(scoped); got.Tenant != ids[0] || got.Correlation != "contracttest" {
			t.Fatalf("EnterHost scope = %+v; want tenant %d with the caller's scope", got, ids[0])
		}
		release()
		release()
	})
	t.Run("EnterHost leaves an installation host unscoped", func(t *testing.T) {
		f := newFixture(t)
		if f.Reduced() {
			return
		}
		f.Create(t, 1)
		ctx := scope.With(t.Context(), scope.Scope{Correlation: "contracttest"})
		scoped, release, err := f.Tenants().EnterHost(ctx, f.Request(f.InstallationHost()))
		if err != nil {
			t.Fatalf("EnterHost(installation host) = %v", err)
		}
		if got := scope.From(scoped); got.Tenant != 0 || got.Correlation != "contracttest" {
			t.Fatalf("EnterHost(installation host) scope = %+v; want tenant 0 with the caller's scope", got)
		}
		release()
		release()
	})
	t.Run("EnterHost refuses unknown and invalid hosts", func(t *testing.T) {
		f := newFixture(t)
		if f.Reduced() {
			return
		}
		f.Create(t, 1)
		if _, _, err := f.Tenants().EnterHost(t.Context(), f.Request(f.UnknownHost())); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("EnterHost(unknown host) error = %v; want NotFound", err)
		}
		if _, _, err := f.Tenants().EnterHost(t.Context(), f.Request(f.InvalidHost())); errs.KindOf(err) != errs.Invalid {
			t.Fatalf("EnterHost(invalid host) error = %v; want Invalid", err)
		}
	})
	t.Run("a host does not leave an entered tenant", func(t *testing.T) {
		f := newFixture(t)
		if f.Reduced() {
			return
		}
		ids := f.Create(t, 2)
		host := f.Host(t, ids[0])
		scoped, release, err := f.Tenants().EnterHost(t.Context(), f.Request(host))
		if err != nil {
			t.Fatal(err)
		}
		if got := scope.From(scoped).Tenant; got != ids[0] {
			t.Fatalf("EnterHost entered %d; want %d", got, ids[0])
		}
		moved := make(chan error, 1)
		go func() { moved <- f.Reassign(t, host, ids[1]) }()
		select {
		case err := <-moved:
			release()
			t.Fatalf("the host moved while a request entered through it ran (err %v)", err)
		case <-time.After(200 * time.Millisecond):
		}
		release()
		select {
		case err := <-moved:
			if err != nil {
				t.Fatalf("Reassign after release = %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the host did not move after release")
		}
		scoped, release, err = f.Tenants().EnterHost(t.Context(), f.Request(host))
		if err != nil {
			t.Fatalf("EnterHost after the move = %v", err)
		}
		defer release()
		if got := scope.From(scoped).Tenant; got != ids[1] {
			t.Fatalf("EnterHost after the move entered %d; want %d", got, ids[1])
		}
	})
	t.Run("Enter sets the tenant and release is idempotent", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Create(t, 1)
		ctx := scope.With(t.Context(), scope.Scope{Correlation: "contracttest"})
		scoped, release, err := f.Tenants().Enter(ctx, ids[0])
		if err != nil {
			t.Fatal(err)
		}
		if got := scope.From(scoped); got.Tenant != ids[0] || got.Correlation != "contracttest" {
			t.Fatalf("entered scope = %+v; want tenant %d with the caller's scope", got, ids[0])
		}
		release()
		release()
	})
	t.Run("Enter refuses tenant 0 and unknown tenants", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Create(t, 1)
		if _, _, err := f.Tenants().Enter(t.Context(), 0); errs.KindOf(err) != errs.Invalid {
			t.Fatalf("Enter(0) error = %v; want Invalid", err)
		}
		if _, _, err := f.Tenants().Enter(t.Context(), unknownID(ids)); errs.KindOf(err) != errs.NotFound {
			t.Fatalf("Enter(unknown) error = %v; want NotFound", err)
		}
	})
	t.Run("Enter refuses suspended and busy tenants", func(t *testing.T) {
		f := newFixture(t)
		if f.Reduced() {
			return
		}
		ids := f.Create(t, 2)
		f.Suspend(t, ids[0])
		if _, _, err := f.Tenants().Enter(t.Context(), ids[0]); errs.KindOf(err) != errs.Forbidden {
			t.Fatalf("Enter(suspended) error = %v; want Forbidden", err)
		}
		done := f.Busy(t, ids[1])
		if _, _, err := f.Tenants().Enter(t.Context(), ids[1]); errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("Enter(busy) error = %v; want Unavailable", err)
		}
		done()
		_, release, err := f.Tenants().Enter(t.Context(), ids[1])
		if err != nil {
			t.Fatalf("Enter after the move = %v", err)
		}
		release()
	})
	t.Run("a move waits for every Enter to release", func(t *testing.T) {
		f := newFixture(t)
		if f.Reduced() {
			return
		}
		ids := f.Create(t, 1)
		_, release, err := f.Tenants().Enter(t.Context(), ids[0])
		if err != nil {
			t.Fatal(err)
		}
		acquired := make(chan func(), 1)
		failed := make(chan error, 1)
		go func() {
			unlock, err := f.Exclusive(t.Context(), ids[0])
			if err != nil {
				failed <- err
				return
			}
			acquired <- unlock
		}()
		select {
		case unlock := <-acquired:
			unlock()
			t.Fatal("the move took the tenant while it was entered")
		case err := <-failed:
			t.Fatal(err)
		case <-time.After(100 * time.Millisecond):
		}
		release()
		select {
		case unlock := <-acquired:
			unlock()
		case err := <-failed:
			t.Fatal(err)
		case <-time.After(5 * time.Second):
			t.Fatal("the move did not start after release")
		}
	})
}

// walkAll pages through walk with limit 2 and checks the ids ascend without
// repeats.
func walkAll(t *testing.T, name string, walk func(context.Context, scope.TenantID, int) ([]scope.TenantID, error)) []scope.TenantID {
	t.Helper()
	var walked []scope.TenantID
	after := scope.TenantID(0)
	for range 1000 {
		page, err := walk(t.Context(), after, 2)
		if err != nil {
			t.Fatalf("%s = %v", name, err)
		}
		if len(page) > 2 {
			t.Fatalf("%s returned %d ids; limit 2", name, len(page))
		}
		if len(page) == 0 {
			break
		}
		walked = append(walked, page...)
		after = page[len(page)-1]
	}
	if !slices.IsSorted(walked) || len(slices.Compact(slices.Clone(walked))) != len(walked) {
		t.Fatalf("%s walk %v is not strictly ascending", name, walked)
	}
	return walked
}

// unknownID returns an id none of ids uses.
func unknownID(ids []scope.TenantID) scope.TenantID {
	return slices.Max(ids) + 1000
}

// StoresFixture adapts a Stores provider to the suite (ADR-23 R45, R60.8,
// R61.5). Write and Read reach the store through database.Scoped in the
// provider's application, on a table of the fixture's choosing.
type StoresFixture interface {
	Stores() tenancy.Stores
	// WorkTenants is the same provider's Tenants, whose After (the work walk)
	// the suite compares with Stores.After.
	WorkTenants() tenancy.Tenants
	// Reduced reports a one-tenant provider: the suite then calls none of
	// Suspend, Busy and Archive.
	Reduced() bool
	// Tenants returns the fixture's tenants: two, or one for a reduced
	// (single-store) provider.
	Tenants(t *testing.T) []scope.TenantID
	// Suspend makes a tenant suspended or outside its licence.
	Suspend(t *testing.T, id scope.TenantID)
	// Busy marks a tenant as moving or restoring until done is called.
	Busy(t *testing.T, id scope.TenantID) (done func())
	// Archive archives a tenant.
	Archive(t *testing.T, id scope.TenantID)
	// Enter returns ctx entered into tenant id; the fixture releases it when
	// the test ends.
	Enter(t *testing.T, id scope.TenantID) context.Context
	// Write stores value for the tenant in ctx; Read lists the values the
	// tenant in ctx sees.
	Write(t *testing.T, ctx context.Context, value string)
	Read(t *testing.T, ctx context.Context) []string
}

// Stores runs the Stores suite against a fresh fixture per case.
func Stores(t *testing.T, newFixture func(t *testing.T) StoresFixture) {
	t.Helper()
	t.Run("every tenant has a store", func(t *testing.T) {
		f := newFixture(t)
		for _, id := range f.Tenants(t) {
			store, err := f.Stores().Locate(f.Enter(t, id), id)
			if err != nil || store.Connection == "" {
				t.Fatalf("Locate(%d) = %+v, %v; want a connection", id, store, err)
			}
		}
	})
	t.Run("Locate does not need Enter", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Tenants(t)
		installation := scope.With(t.Context(), scope.Scope{Actor: scope.Actor{Kind: scope.System}})
		locate := func(id scope.TenantID) tenancy.Store {
			t.Helper()
			store, err := f.Stores().Locate(installation, id)
			if err != nil {
				t.Fatalf("Locate(%d) outside Enter = %v", id, err)
			}
			return store
		}
		want := map[scope.TenantID]tenancy.Store{}
		for _, id := range ids {
			entered, err := f.Stores().Locate(f.Enter(t, id), id)
			if err != nil {
				t.Fatal(err)
			}
			if got := locate(id); got != entered {
				t.Fatalf("Locate(%d) outside Enter = %+v; inside = %+v", id, got, entered)
			}
			want[id] = entered
		}
		if f.Reduced() {
			return
		}
		f.Suspend(t, ids[0])
		if got := locate(ids[0]); got != want[ids[0]] {
			t.Fatalf("Locate(suspended %d) = %+v; want %+v", ids[0], got, want[ids[0]])
		}
		done := f.Busy(t, ids[1])
		if _, err := f.Stores().Locate(installation, ids[1]); errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("Locate(busy %d) error = %v; want Unavailable", ids[1], err)
		}
		done()
		if got := locate(ids[1]); got != want[ids[1]] {
			t.Fatalf("Locate(%d) after the move = %+v; want %+v", ids[1], got, want[ids[1]])
		}
	})
	t.Run("both walks list every tenant and Stores.After keeps archived ones", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Tenants(t)
		for name, walk := range map[string]func(context.Context, scope.TenantID, int) ([]scope.TenantID, error){
			"Stores.After": f.Stores().After, "Tenants.After": f.WorkTenants().After,
		} {
			for _, limit := range []int{0, -1, 1001} {
				if _, err := walk(t.Context(), 0, limit); errs.KindOf(err) != errs.Invalid {
					t.Fatalf("%s(limit %d) error = %v; want Invalid", name, limit, err)
				}
			}
			walked := walkAll(t, name, walk)
			for _, id := range ids {
				if !slices.Contains(walked, id) {
					t.Fatalf("%s walk %v misses tenant %d", name, walked, id)
				}
			}
			if f.Reduced() && !slices.Equal(walked, ids) {
				t.Fatalf("%s walk = %v; want %v", name, walked, ids)
			}
		}
		if f.Reduced() {
			return
		}
		f.Archive(t, ids[0])
		if walked := walkAll(t, "Stores.After", f.Stores().After); !slices.Contains(walked, ids[0]) {
			t.Fatalf("Stores.After walk %v misses archived tenant %d", walked, ids[0])
		}
		if walked := walkAll(t, "Tenants.After", f.WorkTenants().After); slices.Contains(walked, ids[0]) {
			t.Fatalf("Tenants.After walk %v lists archived tenant %d", walked, ids[0])
		}
		installation := scope.With(t.Context(), scope.Scope{Actor: scope.Actor{Kind: scope.System}})
		if store, err := f.Stores().Locate(installation, ids[0]); err != nil || store.Connection == "" {
			t.Fatalf("Locate(archived %d) = %+v, %v; want its store", ids[0], store, err)
		}
	})
	t.Run("tenants are isolated", func(t *testing.T) {
		f := newFixture(t)
		ids := f.Tenants(t)
		a := f.Enter(t, ids[0])
		f.Write(t, a, "contracttest-a")
		if !slices.Contains(f.Read(t, a), "contracttest-a") {
			t.Fatal("a tenant does not read its own write")
		}
		if len(ids) < 2 {
			return
		}
		b := f.Enter(t, ids[1])
		if slices.Contains(f.Read(t, b), "contracttest-a") {
			t.Fatal("another tenant reads the write")
		}
	})
}
