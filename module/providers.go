package module

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
)

type providerDeclaration struct {
	owner         string
	index         int
	provider      foundation.ServiceProvider
	bindings      []string
	dependencies  []string
	integrations  []string
	problem       error
	sensitiveKeys []string
}

// ProviderOf returns the key of the module whose provider binds capability in
// this application, after provider selection (ADR-21 R11.3, ADR-23 R38). It
// answers only after Registry.Providers has run; before that, and for a
// capability no installed module provides, it returns ("", false).
func (r *Registry) ProviderOf(capability string) (owner string, ok bool) {
	s := r.state()
	if s == nil || !s.providersCalled {
		return "", false
	}
	selected, ok := s.selected[capability]
	if !ok || selected.owner == "" {
		return "", false
	}
	return selected.owner, true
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
	declarations := plan.orderedProviders()
	if r.Err() != nil {
		// Invalid manifests, relationships, or order cannot establish a safe
		// configuration order. Ambiguity alone leaves independent providers
		// determinable, so collect their diagnostics before refusing startup.
		if len(s.problems) != 0 || len(plan.issues) == 0 {
			return nil
		}
		unavailable := map[string]bool{}
		for _, issue := range plan.issues {
			if !errs.Is(issue.err, "core.capability.ambiguous") {
				return nil
			}
			unavailable[issue.capability] = true
		}
		declarations = plan.independentProviders(declarations, unavailable)
	}
	writes, err := newConfigWrites(s, cfg)
	if err != nil {
		plan.issues = append(plan.issues, selectionIssue{index: -1, err: bootProblem("core.module.invalid_provider", "configuration snapshot could not be read", err)})
		r.applyProviderPlan(plan)
		return nil
	}
	s.configWrites = writes
	declarations = plan.prepareSensitiveContext(declarations, cfg)
	var result []foundation.ServiceProvider
	previous := selection
	for _, declaration := range declarations {
		if configurer, ok := declaration.provider.(Configurer); ok {
			view := &ownerConfig{Config: cfg, registry: r, plan: plan, provider: declaration, writes: writes}
			if err := configureProvider(configurer, view); err != nil {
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

// configWrites holds ownership for this registry. Boot is serial; finalized
// views reject writes without changing these maps or the published registry.
// Presence snapshots contain paths only, never configuration values.
type configWrites struct {
	roots   map[string]bool
	initial map[string]bool
	claims  map[string]string
}

type ownerConfig struct {
	config.Config
	registry *Registry
	plan     *providerPlan
	provider providerDeclaration
	writes   *configWrites
}

func newConfigWrites(s *registryState, cfg config.Config) (writes *configWrites, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			err = recoveredProviderError(failure, "configuration snapshot panicked")
		}
	}()
	writes = &configWrites{roots: map[string]bool{}, initial: map[string]bool{}, claims: map[string]string{}}
	// Capture logging before the registry adds its exclusions: that internal
	// write must not create an application-owned claim. Other roots available
	// only to Core are captured before their first registered write below.
	roots := map[string]bool{"database": true, "auth": true, "http": true, "logging": true}
	for _, owner := range s.keys {
		roots[owner] = true
	}
	for _, root := range capabilityKeys(roots) {
		writes.capture(cfg, root)
	}
	return writes, nil
}

func (writes *configWrites) capture(cfg config.Config, root string) {
	if writes.roots[root] {
		return
	}
	configPresence(cfg.Get(root), root, 2, writes.initial)
	writes.roots[root] = true
}

func configPresence(value any, path string, depth int, present map[string]bool) {
	if value == nil {
		return
	}
	present[path] = true
	if depth == 0 {
		return
	}
	v := reflect.ValueOf(value)
	if v.Kind() != reflect.Map || v.Type().Key().Kind() != reflect.String {
		return
	}
	for _, key := range v.MapKeys() {
		configPresence(v.MapIndex(key).Interface(), path+"."+strings.ToLower(key.String()), depth-1, present)
	}
}

func (view *ownerConfig) Add(key string, value any) {
	key = strings.ToLower(key)
	if view.registry.frozen.Load() != nil {
		view.registry.reject(view.problem(key, "application", nil).err)
		return
	}
	defer func() {
		if failure := recover(); failure != nil {
			view.reject(key, "application", recoveredProviderError(failure, "configuration write failed"))
		}
	}()
	claim, allowed := view.claim(key)
	if !allowed {
		holder := view.writes.holder(key)
		if holder == "" {
			holder = "application"
		}
		view.reject(key, holder, nil)
		return
	}
	root, _, _ := strings.Cut(key, ".")
	view.writes.capture(view.Config, root)
	if view.writes.initial[claim] {
		view.reject(key, "application", nil)
		return
	}
	if holder := view.writes.holder(key); holder != "" && holder != view.provider.owner {
		view.reject(key, holder, nil)
		return
	}
	// A parent replacement may erase several claims. Report a deterministic
	// owner and leave both the value and every existing claim unchanged.
	for _, existing := range capabilityKeys(view.writes.claims) {
		holder := view.writes.claims[existing]
		if holder != view.provider.owner && strings.HasPrefix(existing, key+".") {
			view.reject(key, holder, nil)
			return
		}
	}
	view.Config.Add(key, value)
	view.writes.claims[claim] = view.provider.owner
}

func (view *ownerConfig) claim(key string) (string, bool) {
	parts := strings.Split(key, ".")
	for _, part := range parts {
		if part == "" {
			return "", false
		}
	}
	owner := view.provider.owner
	if owner == "core" {
		_, installed := view.registry.boot.byKey[parts[0]]
		return parts[0], parts[0] == owner || !installed
	}
	if parts[0] == owner {
		return owner, true
	}
	if len(parts) >= 3 {
		switch {
		case parts[0] == "database" && parts[1] == "connections",
			parts[0] == "auth" && (parts[1] == "guards" || parts[1] == "providers" || parts[1] == "defaults"):
			return strings.Join(parts[:3], "."), true
		case parts[0] == "http" && parts[1] == "clients" && parts[2] == owner:
			return strings.Join(parts[:3], "."), true
		}
	}
	return "", false
}

// The most specific retained claim wins. A later broad Core claim cannot take
// an earlier module-owned child away from its original writer.
func (writes *configWrites) holder(key string) string {
	var path, owner string
	for claim, holder := range writes.claims {
		if len(claim) > len(path) && (key == claim || strings.HasPrefix(key, claim+".")) {
			path, owner = claim, holder
		}
	}
	return owner
}

func (view *ownerConfig) problem(key, owner string, cause error) selectionIssue {
	return capabilityIssue(view.provider.owner, view.provider.index, key,
		errs.New(errs.Invalid, "core.config.foreign_write", "core.config.foreign_write"),
		map[string]string{"module": view.provider.owner, "key": key, "owner": owner}, cause)
}

func (view *ownerConfig) reject(key, owner string, cause error) {
	view.plan.issues = append(view.plan.issues, view.problem(key, owner, cause))
	view.registry.boot.graph = orderedSelectionErrors(view.plan.issues)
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
