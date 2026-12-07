package standins

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
)

// Bench is the security of a disposable bench: one signed-in developer
// (UserID) in every realm. Permissions,
// catalogue and accounts are the security fakes; the developer holds exactly
// the finalized declarations of the configured real packages, taken once
// after boot so that pruning never restores a grant.
type Bench struct {
	mu       sync.Mutex
	app      foundation.Application
	store    *securityfake.Store
	packages []string
	loaded   map[kernelscope.TenantID]bool
}

// NewBench returns the bench security for packages' declarations.
func NewBench(packages []string) *Bench {
	return &Bench{store: securityfake.NewStore(), packages: packages, loaded: map[kernelscope.TenantID]bool{}}
}

var (
	_ security.Identity         = (*Bench)(nil)
	_ contracts.WorkspaceActors = (*Bench)(nil)
)

func contextError(ctx context.Context) error {
	if ctx == nil {
		return fmt.Errorf("testbench needs a context")
	}
	return ctx.Err()
}

// Authenticate signs every request in as the bench developer.
func (b *Bench) Authenticate(ctx context.Context, _ security.Request) (kernelscope.Actor, error) {
	if err := contextError(ctx); err != nil {
		return kernelscope.Actor{}, err
	}
	if err := b.load(ctx); err != nil {
		return kernelscope.Actor{}, err
	}
	return kernelscope.Actor{ID: kernelscope.ActorID(UserID), Kind: kernelscope.User}, nil
}

// load grants the configured packages' declarations in the realm of ctx once
// the registry has finalized successfully. A failed early read can retry.
func (b *Bench) load(ctx context.Context) error {
	realm := kernelscope.From(ctx).Tenant
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.loaded[realm] {
		return nil
	}
	registry, err := module.Of(b.app)
	if err != nil {
		return err
	}
	if _, err := registry.Observe(); err != nil {
		return err
	}
	b.store.Put(realm, security.Account{ID: kernelscope.ActorID(UserID), Name: "Test bench developer", Email: Email, Active: true})
	for _, key := range b.packages {
		for _, permission := range security.Declarations.ByOwner(registry, key) {
			b.store.Grant(realm, kernelscope.ActorID(UserID), permission.Name)
		}
	}
	b.loaded[realm] = true
	return nil
}

// permissions is the fake Permissions after the bench grants are taken.
type permissions struct {
	bench *Bench
	inner security.Permissions
}

func (p permissions) Allows(ctx context.Context, permission string, refs ...subject.Ref) (bool, error) {
	if err := p.bench.load(ctx); err != nil {
		return false, err
	}
	return p.inner.Allows(ctx, permission, refs...)
}

func (p permissions) AllowsEach(ctx context.Context, names []string) (map[string]bool, error) {
	if err := p.bench.load(ctx); err != nil {
		return nil, err
	}
	return p.inner.AllowsEach(ctx, names)
}

func (p permissions) Where(ctx context.Context, permission string) ([]string, bool, error) {
	if err := p.bench.load(ctx); err != nil {
		return nil, false, err
	}
	return p.inner.Where(ctx, permission)
}

// catalogue is the fake Catalogue after the bench grants are taken, so a
// prune before the first permission check never restores a grant.
type catalogue struct {
	bench *Bench
	inner security.Catalogue
}

func (c catalogue) Sync(ctx context.Context, module string, declared []security.Permission) (int, error) {
	if err := c.bench.load(ctx); err != nil {
		return 0, err
	}
	return c.inner.Sync(ctx, module, declared)
}

func (c catalogue) Prune(ctx context.Context, module string, keep []string, apply bool) (security.Pruned, error) {
	if err := c.bench.load(ctx); err != nil {
		return security.Pruned{}, err
	}
	return c.inner.Prune(ctx, module, keep, apply)
}

// binding returns the value bound for a supported security capability.
func (b *Bench) binding(key string) (any, bool) {
	switch key {
	case security.IdentityBinding, contracts.WorkspaceActorsBinding:
		return b, true
	case security.PermissionsBinding:
		return permissions{bench: b, inner: securityfake.NewPermissions(b.store)}, true
	case security.CatalogueBinding:
		return catalogue{bench: b, inner: securityfake.NewCatalogue(b.store)}, true
	case security.AccountsBinding:
		return securityfake.NewAccounts(b.store), true
	}
	return nil, false
}

func (b *Bench) Find(ctx context.Context, user uint) (*contracts.WorkspaceActor, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if user != UserID {
		return nil, nil
	}
	return &contracts.WorkspaceActor{ID: UserID, Name: "Test bench developer", Email: Email, Roles: []string{"Package developer"}}, nil
}

func (b *Bench) FindByEmail(ctx context.Context, email string) (*contracts.WorkspaceActor, error) {
	if !strings.EqualFold(strings.TrimSpace(email), Email) {
		return nil, contextError(ctx)
	}
	return b.Find(ctx, UserID)
}
