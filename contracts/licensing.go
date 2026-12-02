// licensing.go: module enablement, features, quotas and flags, implemented by Licensing.
//
// Contract      Binding key          Implemented by  Used by
// Feature       (registry value)     module owners   core/module.Features, Licensing
// ModuleInfo    (registry value)     bootstrap       core/module, Licensing (dependency checks)
// Entitlements  EntitlementsBinding  Licensing       core/module, core/authz, core/http, Files, Jobs
//
// Entitlement is separate from permission: a protected operation passes the
// Gate (permission) and, for a licensed feature, Entitlements.Allows. When
// Licensing is absent every module is enabled, every declared feature has
// its catalogue default and Consume always succeeds ("degrade to allowed").
package contracts

import (
	"context"
	"errors"
)

// EntitlementsBinding resolves Entitlements. Licensing binds it.
const EntitlementsBinding = "licensing.entitlements"

// Feature kinds.
const (
	FeatureBoolean  = "boolean"
	FeatureQuantity = "quantity"
)

// QuantityUnlimited is a quantity without a limit.
const QuantityUnlimited int64 = -1

// Feature is declared in code by its module (core/module.Features). Which
// tenant receives it, and how much, is configuration kept by Licensing.
type Feature struct {
	Key   string // "<module>.<feature>"
	Label string // catalogue key
	Kind  string // FeatureBoolean or FeatureQuantity
	// Unit names a quantity's unit ("count", "mb", "calls").
	Unit string
	// Default is a boolean feature's value when nothing grants or removes it.
	Default bool
	// Quantity is a quantity feature's default limit (QuantityUnlimited: none).
	Quantity int64
	// WarnPercent is the soft-warning threshold of a quantity (0 means 80).
	WarnPercent int
	// Measure reports the current use of a gauge (for example active accounts)
	// in ctx's tenant. Counters without Measure are kept by Consume/Release.
	Measure func(ctx context.Context) (int64, error)
}

// ModuleInfo describes a compiled-in module for enablement decisions.
type ModuleInfo struct {
	Key string
	// Requires are the modules whose bindings the non-optional providers
	// and declared runtime requirements need.
	Requires []string
	// Enhances are optional integration partners. They never constrain
	// enablement, protected-module closure or removal.
	Enhances []string
}

var (
	// ErrQuotaExceeded is the hard stop of a quantity: the request would
	// pass the tenant's limit.
	ErrQuotaExceeded = errors.New("the quota for this feature is used up")
	// ErrFeatureUnavailable reports a feature that is not entitled.
	ErrFeatureUnavailable = errors.New("this feature is not part of the plan")
	// ErrModuleDisabled reports work for a disabled module (jobs refuse it).
	ErrModuleDisabled = errors.New("this module is disabled")
)

// Entitlements answers for the tenant in ctx's trusted kernel scope (and the
// signed-in user in ctx, when there is one); without a scope it answers for
// the installation (platform realm).
type Entitlements interface {
	// ModuleEnabled reports installation-wide and tenant enablement.
	ModuleEnabled(ctx context.Context, module string) bool
	// Allows evaluates a feature: user setting > role setting > tenant
	// override (inside its window) > tier > catalogue default. A user or role
	// setting never exceeds what the tenant is entitled to.
	Allows(ctx context.Context, feature string) bool
	// Quantity is a quantity feature's limit for the tenant (QuantityUnlimited
	// when there is none); 0 when the feature is not entitled.
	Quantity(ctx context.Context, feature string) int64
	// Consume adds n to a counter (a quantity feature without Measure) or
	// returns ErrQuotaExceeded without changing it.
	Consume(ctx context.Context, counter string, n int64) error
	// Release subtracts n from a counter, never below zero.
	Release(ctx context.Context, counter string, n int64) error
	// Flag evaluates a platform feature flag for the tenant in ctx; unknown
	// flags are off.
	Flag(ctx context.Context, key string) bool
}
