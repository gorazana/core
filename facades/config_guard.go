package facades

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
)

// The private container key cannot collide with a module binding string.
type configGuardBinding struct{}

type configGuardHolder struct {
	mu     sync.Mutex
	states []*configWriteState
}

type configWriteState struct {
	mu     sync.Mutex
	config config.Config
	policy func(owner, key string) (string, error)
	claims map[string]string
}

type configView struct {
	config.Config
	application foundation.Application
	owner       string
}

// Only first-time private binding creation is process-serialized. Policies and
// claims belong to their application/config holder, never to this lock.
var configGuardCreation sync.Mutex

// GuardConfigWrites activates or updates the current application's policy.
// The policy validates a writer and key and returns their canonical ownership
// claim. An empty claim permits the write without recording an owner. Claims
// survive policy updates and Refresh when the config instance is retained.
func GuardConfigWrites(policy func(owner, key string) (claim string, err error)) {
	if policy == nil {
		panic("configuration write policy is nil")
	}
	app := App()
	state := configState(app, app.MakeConfig())
	state.mu.Lock()
	defer state.mu.Unlock()
	state.policy = policy
}

func (view *configView) Add(key string, value any) {
	state := configState(view.application, view.Config)
	state.mu.Lock()
	defer state.mu.Unlock()
	if state.policy == nil {
		// Root initialization and pre-boot fixture configuration run before
		// descriptors are available. They make no module ownership claims.
		view.Config.Add(key, value)
		return
	}
	claim, err := state.policy(view.owner, key)
	if err != nil {
		panic(err)
	}
	if _, claimed := state.claims[claim]; !claimed && strings.Contains(claim, ".") && view.Config.Get(claim) != nil {
		// Shared profiles that predate policy activation belong to core.
		// Check presence only; configuration values never enter diagnostics.
		state.claims[claim] = "core"
	}
	if previous, exists := state.claims[claim]; claim != "" && exists && previous != view.owner {
		panic(fmt.Errorf("%s writes configuration %q, owned by %s", view.owner, claim, previous))
	}
	writeKey := strings.ToLower(key)
	for existing, previous := range state.claims {
		if previous != view.owner && strings.HasPrefix(existing, writeKey+".") {
			panic(fmt.Errorf("%s writes configuration %q, replacing %q owned by %s", view.owner, key, existing, previous))
		}
	}
	view.Config.Add(key, value)
	if claim != "" {
		state.claims[claim] = view.owner
	}
}

func configState(app foundation.Application, cfg config.Config) *configWriteState {
	// Goravel's config is a pointer. Refuse an adapter without comparable
	// instance identity instead of silently sharing or discarding its claims.
	if cfg == nil || !reflect.TypeOf(cfg).Comparable() {
		panic("configuration write guards require a config with comparable instance identity")
	}
	holder := configHolder(app)
	holder.mu.Lock()
	defer holder.mu.Unlock()
	for _, state := range holder.states {
		if state.config == cfg {
			return state
		}
	}
	state := &configWriteState{config: cfg, claims: map[string]string{}}
	holder.states = append(holder.states, state)
	return state
}

func configHolder(app foundation.Application) *configGuardHolder {
	if holder := existingConfigHolder(app); holder != nil {
		return holder
	}
	configGuardCreation.Lock()
	defer configGuardCreation.Unlock()
	if holder := existingConfigHolder(app); holder != nil {
		return holder
	}
	holder := &configGuardHolder{}
	// Instance stores the concrete holder in the binding table as well as
	// permitting later cached resolution. Refresh clears the instance cache,
	// but leaves this binding and the retained config's claims intact.
	app.Instance(configGuardBinding{}, holder)
	return holder
}

func existingConfigHolder(app foundation.Application) *configGuardHolder {
	value, err := app.Make(configGuardBinding{})
	if err != nil {
		var missing *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &missing) {
			if _, ours := missing.Key.(configGuardBinding); ours {
				return nil
			}
		}
		panic(fmt.Errorf("resolve configuration write guard: %w", err))
	}
	holder, ok := value.(*configGuardHolder)
	if !ok || holder == nil {
		panic("invalid configuration write guard binding")
	}
	return holder
}
