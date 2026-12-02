// help.go: guided Help definitions owned by contributing modules.
// Contract               Binding                       Implemented by          Used by
// HelpRegistry           HelpRegistryBinding           core/module             module providers
// HelpReader             HelpReaderBinding             core/module (bound by Help) core shell, adapters
// HelpTenantOwnerStatus  HelpTenantOwnerStatusBinding  Access                  Tenancy
package contracts

import (
	"context"
	"errors"
	"io/fs"

	kernelscope "github.com/gorazana/core/kernel/scope"
)

const HelpRegistryBinding = "help.registry"
const HelpReaderBinding = "help.reader"

type HelpAudience string

const (
	HelpPlatformOperator HelpAudience = "platform_operator"
	HelpTenantAdmin      HelpAudience = "tenant_admin"
	HelpMember           HelpAudience = "member"
)

// HelpActor is an immutable request authorization snapshot. The HTTP adapter
// derives every input from native identity, trusted scope, Gate and enablement.
// No browser fields or request callbacks are retained.
type HelpActor struct {
	userID, tenantID  uint
	audience          HelpAudience
	abilities, owners map[string]bool
}

func NewHelpActor(user, tenant uint, audience HelpAudience, abilities, owners []string) HelpActor {
	a := HelpActor{userID: user, tenantID: tenant, audience: audience, abilities: map[string]bool{}, owners: map[string]bool{}}
	for _, v := range abilities {
		a.abilities[v] = true
	}
	for _, v := range owners {
		a.owners[v] = true
	}
	return a
}
func (a HelpActor) UserID() uint           { return a.userID }
func (a HelpActor) TenantID() uint         { return a.tenantID }
func (a HelpActor) Audience() HelpAudience { return a.audience }
func (a HelpActor) Allows(v string) bool   { return a.abilities[v] }
func (a HelpActor) Enabled(v string) bool  { return a.owners[v] }

type HelpTask struct {
	// RequiresAbilities adds explicit AND requirements for the actual native flow.
	// Self content cannot carry business permission requirements.
	RequiresAbilities []string
	// Self explicitly describes native own-account capabilities and is mutually
	// exclusive with Ability. Help validates own-route targets at boot.
	Self                              bool
	Key                               string
	Audience                          HelpAudience
	Ability, Title, Body, Href, Guide string
	Order                             int
	Done                              func(context.Context, HelpActor) (bool, error)
}

const (
	HelpRealmTenant   = "tenant"
	HelpRealmPlatform = "platform"
	HelpRealmAny      = "any"
)

// HelpGuide declares a required realm and an optional exact audience restriction.
// With no audience restriction it serves all authorized people in that realm.
type HelpGuide struct {
	// RequiresAbilities adds explicit AND requirements for the actual native flow.
	// Self content cannot carry business permission requirements.
	RequiresAbilities                  []string
	Self                               bool
	Key, Module, Ability, Title, Realm string
	Audience                           HelpAudience
	Steps                              []HelpStep
}
type HelpStep struct{ Key, Path, Title, Body, Placement, Advance string }

// HelpArticle has the same realm/audience rules as HelpGuide. Body contains
// en.md and fr.md; the lifecycle registry snapshots both files at registration.
type HelpArticle struct {
	// RequiresAbilities adds explicit AND requirements for the actual native flow.
	// Self content cannot carry business permission requirements.
	RequiresAbilities                           []string
	Self                                        bool
	Key, Module, Ability, Title, Summary, Realm string
	Audience                                    HelpAudience
	Body                                        fs.FS
	Keywords                                    []string
}
type HelpDefinitions struct {
	Tasks    []HelpTask
	Guides   []HelpGuide
	Articles []HelpArticle
}
type HelpRegistry interface {
	AddTasks(...HelpTask) error
	AddGuides(...HelpGuide) error
	AddArticles(...HelpArticle) error
}

// HelpReader returns code-owned definitions, not authorized browser data.
// Adapters must filter using a fresh actor snapshot before returning content.
// Concrete safe HTTP DTOs live in core/http.
type HelpReader interface {
	Definitions() (HelpDefinitions, error)
}

// HelpTenantOwnerStatus is Access's boolean-only onboarding read. Tenancy calls
// it after authorizing a platform operator, selecting owned tenant metadata and
// entering that tenant through TenantOperations. The trusted scope, never a
// browser tenant ID, identifies the target. No account metadata is returned.
const HelpTenantOwnerStatusBinding = "help.tenant_owner_status"

type HelpTenantOwnerStatus interface {
	HasOwner(context.Context, HelpActor) (bool, error)
}

// CheckContext validates an owning callback against the immutable request
// snapshot. It neither grants abilities nor consults/retains a pooled HTTP
// context. Call it before opening an owning repository; cancellation and the
// native actor/realm must survive the adapter boundary.
func (a HelpActor) CheckContext(ctx context.Context, owner string, audience HelpAudience, abilities ...string) error {
	if ctx == nil {
		return ErrHelpCheckUnauthorized
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	scope := kernelscope.From(ctx)
	scoped := scope.Tenant != 0
	if a.UserID() == 0 || !a.Enabled(owner) || a.Audience() != audience {
		return ErrHelpCheckUnauthorized
	}
	switch audience {
	case HelpPlatformOperator:
		if scoped || a.TenantID() != 0 {
			return ErrHelpCheckUnauthorized
		}
	case HelpTenantAdmin, HelpMember:
		if !scoped || uint(scope.Tenant) != a.TenantID() {
			return ErrHelpCheckUnauthorized
		}
	default:
		return ErrHelpCheckUnauthorized
	}
	for _, ability := range abilities {
		if ability != "" && !a.Allows(ability) {
			return ErrHelpCheckUnauthorized
		}
	}
	return nil
}

var ErrHelpCheckUnauthorized = errors.New("help check not authorized")
