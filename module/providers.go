package module

import (
	"errors"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
)

type providerDeclaration struct {
	owner        string
	index        int
	provider     foundation.ServiceProvider
	bindings     []string
	dependencies []string
	problem      error
}

// Providers selects whole providers and optional integrations, then configures
// only those that will run. Configuration is read once per registry. Problems
// are collected by Err and Finalize; no providers are returned on failure.
// Repeated calls return a fresh slice containing the first result's instances.
func (r *Registry) Providers(cfg config.Config) []foundation.ServiceProvider {
	s := r.state()
	if s == nil {
		return nil
	}
	if s.providersCalled {
		return slices.Clone(s.providerResult)
	}
	if r.frozen.Load() != nil {
		r.reject(bootProblem("core.module.finalized", "cannot select providers after finalization", nil))
		return nil
	}
	s.providersCalled = true
	selection := readCapabilitySelection(cfg)
	r.readProviderRelationships()
	plan := r.planProviders(selection)
	r.applyProviderPlan(plan)
	if r.Err() != nil {
		return nil
	}
	var result []foundation.ServiceProvider
	previous := selection
	for _, declaration := range plan.orderedProviders() {
		if configurer, ok := declaration.provider.(Configurer); ok {
			if err := configureProvider(configurer, cfg); err != nil {
				plan.issues = append(plan.issues, providerIssue(declaration, "Configure failed", err))
			}
			after := readCapabilitySelection(cfg)
			for _, capability := range changedSelections(previous, after) {
				plan.issues = append(plan.issues, capabilityIssue(declaration.owner, declaration.index, capability,
					errs.New(errs.Invalid, "core.capability.selection", "core.capability.selection"), map[string]string{
						"module": declaration.owner, "capability": capability, "reason": "changed_by_configurer",
					}, after.cause))
			}
			previous = after
		}
		result = append(result, declaration.provider)
	}
	r.applyProviderPlan(plan)
	if r.Err() != nil {
		return nil
	}
	s.providerResult = result
	return slices.Clone(result)
}

func (r *Registry) recordProviderDeclarations(owner string, providers []foundation.ServiceProvider) {
	for index, provider := range providers {
		r.boot.providers = append(r.boot.providers, providerDeclaration{owner: owner, index: index, provider: provider})
	}
}

func (r *Registry) readProviderRelationships() {
	for i := range r.boot.providers {
		declaration := &r.boot.providers[i]
		if nilValue(declaration.provider) {
			declaration.problem = errors.New("provider is nil")
			continue
		}
		if related, ok := declaration.provider.(foundation.ServiceProviderWithRelations); ok {
			relation, err := providerRelationship(related)
			declaration.problem = err
			declaration.bindings = slices.Clone(relation.Bindings)
			declaration.dependencies = slices.Clone(relation.Dependencies)
		}
	}
}

func recoveredProviderError(value any, detail string) error {
	if err, ok := value.(error); ok {
		return err
	}
	return errors.New(detail)
}

func providerRelationship(provider foundation.ServiceProviderWithRelations) (relation binding.Relationship, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "provider relationship panicked")
		}
	}()
	return provider.Relationship(), nil
}

func providerIntegrations(provider Integration) (capabilities []string, err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "provider integration declaration panicked")
		}
	}()
	return slices.Clone(provider.Integrates()), nil
}

func configureProvider(provider Configurer, cfg config.Config) (err error) {
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "provider configuration panicked")
		}
	}()
	return provider.Configure(cfg)
}

func applicationBindings(app foundation.Application) (bindings map[string]bool, err error) {
	bindings = map[string]bool{}
	if nilValue(app) {
		return bindings, unavailable()
	}
	defer func() {
		if value := recover(); value != nil {
			err = recoveredProviderError(value, "application bindings unavailable")
		}
	}()
	for _, key := range app.Bindings() {
		if key, ok := key.(string); ok {
			bindings[key] = true
		}
	}
	return bindings, nil
}

func (r *Registry) validateRegisteredBindings() {
	// Framework providers register after selection. Check their actual binding
	// presence only at Finalize, without resolving any factory or service.
	s := r.boot
	if !s.providersCalled {
		required := len(s.providers) != 0
		for _, metadata := range s.manifests {
			required = required || len(metadata.Provides) != 0
		}
		if required {
			s.problems = append(s.problems, bootProblem("core.module.invalid_provider", "provider selection must run before finalization", nil))
			return
		}
	}
	if s.providersCalled && len(s.providerResult) == 0 && r.Err() != nil {
		return // Selection failed; no module provider was allowed to register.
	}
	needed := map[string]string{}
	for i, provider := range s.providers {
		if !s.active[i] {
			continue
		}
		for _, key := range provider.bindings {
			if selected, ok := s.selected[key]; ok && selected.owner == provider.owner {
				needed[key] = fmt.Sprintf("module %q did not register capability %q", provider.owner, key)
			}
		}
		for _, key := range provider.dependencies {
			if _, exists := needed[key]; !exists {
				needed[key] = fmt.Sprintf("module %q provider[%d] requires unregistered binding %q", provider.owner, provider.index, key)
			}
		}
	}
	if len(needed) == 0 {
		return
	}
	actual, err := applicationBindings(s.app)
	if err != nil {
		s.problems = append(s.problems, bootProblem("core.modules.unavailable", "cannot verify registered capability bindings", err))
		return
	}
	for _, key := range capabilityKeys(needed) {
		if !actual[key] {
			s.problems = append(s.problems, bootProblem("core.module.unregistered_binding", needed[key], nil))
		}
	}
}

type capabilitySelection struct {
	values  map[string]string
	invalid map[string]bool
	badType bool
	cause   error
}

func readCapabilitySelection(cfg config.Config) (selection capabilitySelection) {
	selection.values = map[string]string{}
	selection.invalid = map[string]bool{}
	if nilValue(cfg) {
		selection.badType = true
		return selection
	}
	defer func() {
		if value := recover(); value != nil {
			selection.badType = true
			selection.cause = recoveredProviderError(value, "capability configuration could not be read")
		}
	}()
	switch values := cfg.Get("core.capabilities", map[string]any{}).(type) {
	case map[string]string:
		for capability, owner := range values {
			selection.values[capability] = owner
		}
	case map[string]any:
		for capability, value := range values {
			if owner, ok := value.(string); ok {
				selection.values[capability] = owner
			} else {
				selection.invalid[capability] = true
			}
		}
	default:
		selection.badType = true
	}
	return selection
}

func changedSelections(before, after capabilitySelection) []string {
	if before.badType != after.badType || after.cause != nil {
		return []string{""}
	}
	keys := map[string]bool{}
	for key := range before.values {
		keys[key] = true
	}
	for key := range after.values {
		keys[key] = true
	}
	for key := range before.invalid {
		keys[key] = true
	}
	for key := range after.invalid {
		keys[key] = true
	}
	var changed []string
	for _, key := range capabilityKeys(keys) {
		old, oldOK := before.values[key]
		current, currentOK := after.values[key]
		if old != current || oldOK != currentOK || before.invalid[key] != after.invalid[key] {
			changed = append(changed, key)
		}
	}
	return changed
}
