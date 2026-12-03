package module

import (
	"context"
	"fmt"
	"reflect"
	"slices"

	"github.com/goravel/framework/contracts/config"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// SensitiveContext declares samples of private context key types. The method
// is static: it must not read configuration or resolve application services.
type SensitiveContext interface {
	SensitiveContextKeys() []any
}

func (plan *providerPlan) prepareSensitiveContext(declarations []providerDeclaration, cfg config.Config) []providerDeclaration {
	unavailable := map[string]bool{}
	eligible := declarations[:0]
	for _, declaration := range declarations {
		provider, ok := declaration.provider.(SensitiveContext)
		if !ok {
			eligible = append(eligible, declaration)
			continue
		}
		before := len(plan.issues)
		problem := func(cause error) {
			plan.issues = append(plan.issues, capabilityIssue(declaration.owner, declaration.index, "",
				errs.New(errs.Invalid, "core.module.sensitive_key", "core.module.sensitive_key"),
				map[string]string{"module": declaration.owner, "provider": fmt.Sprintf("%T", declaration.provider)}, cause))
		}
		keys, err := providerSensitiveKeys(provider)
		if err != nil {
			problem(err)
		}
		for _, key := range keys {
			typ := reflect.TypeOf(key)
			if nilValue(key) || typ.Name() == "" || typ.PkgPath() == "" {
				problem(nil)
				continue
			}
			declaration.sensitiveKeys = append(declaration.sensitiveKeys, typ.PkgPath()+"."+typ.Name())
		}
		if len(plan.issues) == before {
			eligible = append(eligible, declaration)
			continue
		}
		for _, key := range declaration.bindings {
			unavailable[key] = true
		}
	}
	eligible = plan.independentProviders(eligible, unavailable)
	if len(plan.issues) != 0 && !slices.ContainsFunc(eligible, func(d providerDeclaration) bool {
		_, ok := d.provider.(Configurer)
		return ok
	}) {
		return nil // No eligible Configurer can yield further diagnostics.
	}
	var names []string
	for _, declaration := range eligible {
		names = append(names, declaration.sensitiveKeys...)
	}
	if err := writeContextExclusions(cfg, names); err != nil {
		plan.issues = append(plan.issues, selectionIssue{index: -1,
			err: bootProblem("core.module.invalid_provider", "logging exclusions could not be configured", err)})
		return nil
	}
	return eligible
}

func providerSensitiveKeys(provider SensitiveContext) (keys []any, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "sensitive context declaration panicked")
		}
	}()
	return slices.Clone(provider.SensitiveContextKeys()), nil
}

func writeContextExclusions(cfg config.Config, names []string) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "logging exclusions could not be configured")
		}
	}()
	keys := append(slices.Clone(cfg.GetStringSlice("logging.context.exclude")), names...)
	slices.Sort(keys)
	// Goravel v1.18.0's IOHandler reads the raw value as []any at its first
	// contextual entry. Its config preserves the concrete slice type.
	keys = slices.Compact(keys)
	values := make([]any, len(keys))
	for i, key := range keys {
		values[i] = key
	}
	cfg.Add("logging.context.exclude", values)
	return nil
}

// Installer is implemented by a Module with an installation hook.
type Installer interface {
	Install(ctx context.Context) error
}

// Upgrader is implemented by a Module with a version upgrade hook.
type Upgrader interface {
	Upgrade(ctx context.Context, from, to Version) error
}

// Remover is implemented by a Module with a removal hook.
type Remover interface {
	Remove(ctx context.Context) error
}

// Activator is implemented by a Module with tenant or unit activation hooks.
type Activator interface {
	Enable(ctx context.Context, tenant scope.TenantID, unit string) error
	Disable(ctx context.Context, tenant scope.TenantID, unit string) error
}

// Purger is implemented by a Module that keeps records about other modules.
// Purge may return partial reports together with a classified error.
type Purger interface {
	Purge(ctx context.Context, req PurgeRequest) ([]PurgeReport, error)
}

// PurgeRequest selects another module's records for counting or deletion.
type PurgeRequest struct {
	Module     string
	Names      []string       // Registered names recorded in the lock.
	ExactNames bool           // Match only Names, never the module key prefix.
	Tenant     scope.TenantID // Zero for installation rows; otherwise the caller holds the tenant's operation lock.
	Apply      bool           // False counts only.
	Files      bool           // Delete stored files too; otherwise count them only.
}

// PurgeReport reports counted or deleted records under the purger's owned key.
type PurgeReport struct {
	Key   string // "<owner>.<what>".
	Label string // Translation key describing the rows.
	Rows  int64
	Files int64
}
