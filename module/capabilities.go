package module

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

type capabilityProvider struct {
	owner   string
	version manifest.APIVersion
}

type providerPlan struct {
	state      *registryState
	provided   map[string]map[string]manifest.APIVersion
	required   map[string]map[string]manifest.Requirement
	known      map[string]bool
	candidates map[string][]capabilityProvider
	claims     map[string]map[string][]int
	selected   map[string]capabilityProvider
	active     []bool
	issues     []selectionIssue
	order      map[string]int
	modules    []Module
}

func (r *Registry) planProviders(selection capabilitySelection) *providerPlan {
	s := r.boot
	p := planManifests(s.input, selection)
	p.state = s
	p.active = make([]bool, len(s.providers))
	for i := range p.active {
		p.active[i] = true
	}
	p.checkClaims()
	p.omitSelectedAway()
	p.checkOwnUse()
	p.omitIntegrations()
	p.checkInternalBindings()
	bound := p.runningBindings()
	p.checkRequiredCapabilities(bound)
	p.orderModules(bound)
	return p
}

func (r *Registry) applyProviderPlan(plan *providerPlan) {
	s := r.boot
	s.selected = plan.selected
	s.active = plan.active
	s.order = plan.order
	s.modules = plan.modules
	s.graph = orderedSelectionErrors(plan.issues)
	for i, err := range s.graph {
		s.graph[i] = r.manifestContext(err)
	}
}

func uniqueCapabilityNames(names []string) []string {
	copy := slices.Clone(names)
	slices.Sort(copy)
	return slices.Compact(copy)
}

func (p *providerPlan) undeclared(provider providerDeclaration, capability, reason string) {
	p.issues = append(p.issues, capabilityIssue(provider.owner, provider.index, capability,
		errs.New(errs.Invalid, "core.capability.undeclared", "core.capability.undeclared"), map[string]string{
			"module": provider.owner, "provider": fmt.Sprintf("%T", provider.provider),
			"capability": capability, "reason": reason,
		}, nil))
}

// Claims are declarations, independent of which provider is selected to run.
func (p *providerPlan) checkClaims() {
	for i, provider := range p.state.providers {
		if provider.problem != nil {
			p.issues = append(p.issues, providerIssue(provider, "Relationship failed", provider.problem))
		}
		for _, capability := range uniqueCapabilityNames(provider.bindings) {
			p.claims[provider.owner][capability] = append(p.claims[provider.owner][capability], i)
			if _, declared := p.provided[provider.owner][capability]; p.known[capability] && !declared {
				p.undeclared(provider, capability, "not_in_provides")
			}
		}
	}
	for _, owner := range capabilityKeys(p.provided) {
		for _, capability := range capabilityKeys(p.provided[owner]) {
			claims := p.claims[owner][capability]
			if len(claims) == 0 {
				p.issues = append(p.issues, capabilityIssue(owner, -1, capability,
					errs.New(errs.Invalid, "core.capability.undeclared", "core.capability.undeclared"), map[string]string{
						"module": owner, "provider": "", "capability": capability, "reason": "not_bound",
					}, nil))
			}
			for _, index := range claims[min(1, len(claims)):] {
				p.undeclared(p.state.providers[index], capability, "bound_twice")
			}
		}
	}
}

func (p *providerPlan) selectedAway(owner, capability string) bool {
	if _, declared := p.provided[owner][capability]; !declared {
		return false
	}
	winner, selected := p.selected[capability]
	return selected && winner.owner != owner
}

func (p *providerPlan) omitSelectedAway() {
	for i, provider := range p.state.providers {
		var lost, kept []string
		for _, capability := range uniqueCapabilityNames(provider.bindings) {
			if p.selectedAway(provider.owner, capability) {
				lost = append(lost, capability)
			} else {
				kept = append(kept, capability)
			}
		}
		if len(lost) == 0 {
			continue
		}
		p.active[i] = false
		if len(kept) == 0 {
			continue
		}
		for _, capability := range lost {
			p.issues = append(p.issues, capabilityIssue(provider.owner, provider.index, capability, errs.New(errs.Invalid, "core.capability.inseparable", "core.capability.inseparable"),
				map[string]string{"module": provider.owner, "provider": fmt.Sprintf("%T", provider.provider), "capability": capability, "bindings": strings.Join(kept, ",")}, nil))
		}
	}
}

func (p *providerPlan) checkOwnUse() {
	for i, provider := range p.state.providers {
		if !p.active[i] {
			continue
		}
		for _, capability := range uniqueCapabilityNames(provider.dependencies) {
			if !p.known[capability] || slices.Contains(provider.bindings, capability) {
				continue
			}
			if _, required := p.required[provider.owner][capability]; !required {
				p.undeclared(provider, capability, "not_in_requires")
			}
		}
	}
}

func (p *providerPlan) omitIntegrations() {
	// Declarations must agree with manifests even for a selected-away provider.
	// Availability omission below applies only to providers still active.
	for i, provider := range p.state.providers {
		integration, ok := provider.provider.(Integration)
		if !ok {
			continue
		}
		capabilities, err := providerIntegrations(integration)
		if err != nil {
			p.issues = append(p.issues, providerIssue(provider, "Integrates failed", err))
			continue
		}
		p.state.providers[i].integrations = uniqueCapabilityNames(capabilities)
		for _, capability := range p.state.providers[i].integrations {
			if requirement, declared := p.required[provider.owner][capability]; !declared || !requirement.Optional {
				p.undeclared(provider, capability, "integration_not_optional")
			}
		}
	}
	for {
		bound := p.runningBindings()
		changed := false
		for i := range p.state.providers {
			if !p.active[i] {
				continue
			}
			for _, capability := range p.state.providers[i].integrations {
				if !bound[capability] {
					p.active[i], changed = false, true
					break
				}
			}
		}
		if !changed {
			return
		}
	}
}

func (p *providerPlan) runningBindings() map[string]bool {
	bound := map[string]bool{}
	for i, provider := range p.state.providers {
		if p.active[i] {
			for _, key := range provider.bindings {
				bound[key] = true
			}
		}
	}
	return bound
}

func (p *providerPlan) checkRequiredCapabilities(bound map[string]bool) {
	for _, owner := range capabilityKeys(p.required) {
		for _, capability := range capabilityKeys(p.required[owner]) {
			if requirement := p.required[owner][capability]; !requirement.Optional && !bound[capability] {
				p.issues = append(p.issues, capabilityIssue(owner, -1, capability, errs.New(errs.Invalid, "core.capability.missing", "core.capability.missing"),
					map[string]string{"module": owner, "capability": capability}, nil))
			}
		}
	}
}

func (p *providerPlan) checkInternalBindings() {
	claims := map[string]providerDeclaration{}
	for i, provider := range p.state.providers {
		if !p.active[i] {
			continue
		}
		for _, key := range uniqueCapabilityNames(provider.bindings) {
			if p.known[key] {
				continue
			}
			if first, exists := claims[key]; exists {
				p.issues = append(p.issues, selectionIssue{owner: provider.owner, index: provider.index, capability: key,
					err: bootProblem("core.module.duplicate_binding", fmt.Sprintf("binding %q is claimed by %s provider[%d] and %s provider[%d]", key, first.owner, first.index, provider.owner, provider.index), nil)})
			} else {
				claims[key] = provider
			}
		}
	}
}

func (p *providerPlan) orderModules(bound map[string]bool) {
	dependencies := map[string][]string{}
	for _, owner := range p.state.keys {
		for _, capability := range capabilityKeys(p.required[owner]) {
			provider, selected := p.selected[capability]
			if selected && bound[capability] && provider.owner != owner && !slices.Contains(dependencies[owner], provider.owner) {
				dependencies[owner] = append(dependencies[owner], provider.owner)
			}
		}
	}
	p.checkDependencyCycles(dependencies)
	p.order = map[string]int{"core": 0}
	if core, ok := p.state.byKey["core"]; ok {
		p.modules = append(p.modules, core)
	}
	var pending []string
	for _, owner := range p.state.keys {
		if owner != "core" {
			pending = append(pending, owner)
		}
	}
	for len(pending) != 0 {
		progress := false
		for i := 0; i < len(pending); {
			owner := pending[i]
			ready := true
			for _, dependency := range dependencies[owner] {
				if _, ordered := p.order[dependency]; !ordered {
					ready = false
					break
				}
			}
			if !ready {
				i++
				continue
			}
			p.order[owner] = len(p.order)
			if m := p.state.byKey[owner]; m != nil {
				p.modules = append(p.modules, m)
			}
			pending = append(pending[:i], pending[i+1:]...)
			progress = true
		}
		if !progress {
			for _, owner := range pending {
				p.order[owner] = len(p.order)
				if m := p.state.byKey[owner]; m != nil {
					p.modules = append(p.modules, m)
				}
			}
			break
		}
	}
}

// Cycle detection includes Core's edges independently of Core-first ordering.
func (p *providerPlan) checkDependencyCycles(dependencies map[string][]string) {
	remaining := map[string]int{}
	dependents := map[string][]string{}
	var ready []string
	for _, owner := range p.state.keys {
		remaining[owner] = len(dependencies[owner])
		if remaining[owner] == 0 {
			ready = append(ready, owner)
		}
		for _, dependency := range dependencies[owner] {
			dependents[dependency] = append(dependents[dependency], owner)
		}
	}
	for i := 0; i < len(ready); i++ {
		for _, owner := range dependents[ready[i]] {
			remaining[owner]--
			if remaining[owner] == 0 {
				ready = append(ready, owner)
			}
		}
	}
	if len(ready) == len(p.state.keys) {
		return
	}
	var pending []string
	for _, owner := range p.state.keys {
		if remaining[owner] != 0 {
			pending = append(pending, owner)
		}
	}
	p.issues = append(p.issues, selectionIssue{owner: slices.Min(pending), index: -1,
		err: bootProblem("core.module.dependency_cycle", "capability dependency cycle among "+strings.Join(pending, ", "), nil)})
}

func (p *providerPlan) orderedProviders() []providerDeclaration {
	var declarations []providerDeclaration
	for i, provider := range p.state.providers {
		if p.active[i] {
			declarations = append(declarations, provider)
		}
	}
	slices.SortStableFunc(declarations, func(a, b providerDeclaration) int {
		if order := cmp.Compare(p.order[a.owner], p.order[b.owner]); order != 0 {
			return order
		}
		return cmp.Compare(a.index, b.index)
	})
	return declarations
}

// independentProviders preserves the plan order while removing providers that
// claim or depend on unavailable bindings. A whole provider is omitted, so its
// other bindings can make additional providers unavailable on the next pass.
func (p *providerPlan) independentProviders(declarations []providerDeclaration, unavailable map[string]bool) []providerDeclaration {
	if len(unavailable) == 0 {
		return declarations
	}
	for {
		before := len(declarations)
		declarations = slices.DeleteFunc(declarations, func(d providerDeclaration) bool {
			affected := func(key string) bool { return unavailable[key] }
			dependent := slices.ContainsFunc(d.bindings, affected) || slices.ContainsFunc(d.dependencies, affected) || slices.ContainsFunc(d.integrations, affected)
			for capability, requirement := range p.required[d.owner] {
				dependent = dependent || (!requirement.Optional && unavailable[capability])
			}
			if dependent {
				for _, binding := range d.bindings {
					unavailable[binding] = true
				}
			}
			return dependent
		})
		if before == len(declarations) {
			return declarations
		}
	}
}
