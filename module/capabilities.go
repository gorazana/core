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

func (r *Registry) planProviders(selection capabilitySelection, integrations bool) *providerPlan {
	s := r.boot
	p := &providerPlan{
		state: s, provided: map[string]map[string]manifest.APIVersion{},
		required: map[string]map[string]manifest.Requirement{}, known: map[string]bool{},
		candidates: map[string][]capabilityProvider{}, claims: map[string]map[string][]int{},
		selected: map[string]capabilityProvider{}, active: make([]bool, len(s.providers)),
	}
	for _, owner := range capabilityKeys(s.manifests) {
		metadata := s.manifests[owner]
		p.provided[owner] = map[string]manifest.APIVersion{}
		p.required[owner] = map[string]manifest.Requirement{}
		p.claims[owner] = map[string][]int{}
		for _, capability := range metadata.Provides {
			p.known[capability.Capability] = true
			p.provided[owner][capability.Capability] = capability.Version
			p.candidates[capability.Capability] = append(p.candidates[capability.Capability], capabilityProvider{owner: owner, version: capability.Version})
		}
		for _, requirement := range metadata.Requires {
			p.known[requirement.Capability] = true
			p.required[owner][requirement.Capability] = requirement
		}
	}
	for i := range p.active {
		p.active[i] = true
	}
	p.checkClaims()
	p.chooseCapabilities(selection)
	p.omitSelectedAway()
	p.checkOwnUse()
	p.checkVersionsAndConflicts()
	if integrations {
		p.omitIntegrations()
	}
	p.checkRequiredCapabilities()
	p.checkInternalBindings()
	p.orderModules()
	return p
}

func (r *Registry) applyProviderPlan(plan *providerPlan) {
	s := r.boot
	s.selected = plan.selected
	s.active = plan.active
	s.order = plan.order
	s.modules = plan.modules
	s.graph = orderedSelectionErrors(plan.issues)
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

func (p *providerPlan) chooseCapabilities(selection capabilitySelection) {
	if selection.badType {
		p.issues = append(p.issues, capabilityIssue("", -1, "", errs.New(errs.Invalid, "core.capability.selection", "core.capability.selection"),
			map[string]string{"module": "", "capability": "", "reason": "bad_type"}, selection.cause))
	}
	for _, capability := range capabilityKeys(selection.invalid) {
		p.issues = append(p.issues, capabilityIssue("", -1, capability, errs.New(errs.Invalid, "core.capability.selection", "core.capability.selection"),
			map[string]string{"module": "", "capability": capability, "reason": "bad_type"}, nil))
	}
	valid := map[string]bool{}
	for _, capability := range capabilityKeys(selection.values) {
		owner := selection.values[capability]
		reason := ""
		switch {
		case !p.known[capability]:
			reason = "unknown_capability"
		case p.state.byKey[owner] == nil:
			reason = "not_installed"
		default:
			if _, ok := p.provided[owner][capability]; !ok {
				reason = "not_a_provider"
			}
		}
		if reason != "" {
			p.issues = append(p.issues, capabilityIssue(owner, -1, capability, errs.New(errs.Invalid, "core.capability.selection", "core.capability.selection"),
				map[string]string{"module": owner, "capability": capability, "reason": reason}, nil))
		} else {
			valid[capability] = true
		}
	}
	for _, capability := range capabilityKeys(p.candidates) {
		candidates := p.candidates[capability]
		owner, configured := selection.values[capability]
		if configured || selection.invalid[capability] {
			if valid[capability] {
				p.selected[capability] = capabilityProvider{owner: owner, version: p.provided[owner][capability]}
			}
			continue
		}
		if len(candidates) == 1 {
			p.selected[capability] = candidates[0]
			continue
		}
		owners := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			owners = append(owners, candidate.owner)
		}
		p.issues = append(p.issues, capabilityIssue(owners[0], -1, capability, errs.New(errs.Invalid, "core.capability.ambiguous", "core.capability.ambiguous"),
			map[string]string{"capability": capability, "modules": strings.Join(owners, ","), "config": fmt.Sprintf("%q: %q,", capability, "<module>")}, nil))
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

func (p *providerPlan) checkVersionsAndConflicts() {
	for _, owner := range capabilityKeys(p.state.manifests) {
		for _, capability := range capabilityKeys(p.required[owner]) {
			requirement := p.required[owner][capability]
			if provider, ok := p.selected[capability]; ok && !apiVersionInRange(provider.version, requirement.Range) {
				p.issues = append(p.issues, capabilityIssue(owner, -1, capability, errs.New(errs.Invalid, "core.capability.version", "core.capability.version"), map[string]string{
					"module": owner, "capability": capability, "range": requirement.Range,
					"provider_module": provider.owner, "version": fmt.Sprintf("%d.%d", provider.version.Major, provider.version.Minor),
				}, nil))
			}
		}
		for _, conflict := range p.state.manifests[owner].Conflicts {
			if provider, ok := p.selected[conflict.Capability]; ok {
				p.issues = append(p.issues, selectionIssue{owner: owner, index: -1, capability: conflict.Capability,
					err: bootProblem("core.module.capability_conflict", fmt.Sprintf("module %q conflicts with %q provided by %s", owner, conflict.Capability, provider.owner), nil)})
			}
		}
	}
}

func (p *providerPlan) omitIntegrations() {
	needs := map[int][]string{}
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
		needs[i] = uniqueCapabilityNames(capabilities)
		for _, capability := range needs[i] {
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
			for _, capability := range needs[i] {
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

func (p *providerPlan) checkRequiredCapabilities() {
	bound := p.runningBindings()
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

func (p *providerPlan) orderModules() {
	dependencies := map[string][]string{}
	bound := p.runningBindings()
	for _, owner := range p.state.keys {
		for _, capability := range capabilityKeys(p.required[owner]) {
			provider, selected := p.selected[capability]
			if selected && bound[capability] && provider.owner != owner && !slices.Contains(dependencies[owner], provider.owner) {
				dependencies[owner] = append(dependencies[owner], provider.owner)
			}
		}
	}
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
			p.modules = append(p.modules, p.state.byKey[owner])
			pending = append(pending[:i], pending[i+1:]...)
			progress = true
		}
		if !progress {
			p.issues = append(p.issues, selectionIssue{owner: slices.Min(pending), index: -1,
				err: bootProblem("core.module.dependency_cycle", "capability dependency cycle among "+strings.Join(pending, ", "), nil)})
			for _, owner := range pending {
				p.order[owner] = len(p.order)
				p.modules = append(p.modules, p.state.byKey[owner])
			}
			break
		}
	}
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

func apiVersionInRange(version manifest.APIVersion, constraint string) bool {
	if version.Major < 0 || version.Minor < 0 {
		return false
	}
	value := Version{Major: version.Major, Minor: version.Minor}
	return versionInRange(value, constraint, true)
}

func versionInRange(value Version, constraint string, capability bool) bool {
	for _, alternative := range strings.Split(constraint, "||") {
		terms := strings.Fields(alternative)
		matches := len(terms) != 0
		for _, term := range terms {
			if !versionMatchesTerm(value, term, capability) {
				matches = false
				break
			}
		}
		if matches {
			return true
		}
	}
	return false
}

func versionMatchesTerm(value Version, term string, capability bool) bool {
	op := ""
	for _, prefix := range []string{">=", "<=", ">", "<", "^", "~", "="} {
		if strings.HasPrefix(term, prefix) {
			op, term = prefix, strings.TrimPrefix(term, prefix)
			break
		}
	}
	term = strings.TrimPrefix(term, "v")
	term, _, _ = strings.Cut(term, "+")
	core, pre, hasPre := strings.Cut(term, "-")
	parts := strings.Split(core, ".")
	precision := len(parts)
	if precision < 1 || precision > 3 {
		return false
	}
	for len(parts) < 3 {
		parts = append(parts, "0")
	}
	canonical := strings.Join(parts, ".")
	if hasPre {
		canonical += "-" + pre
	}
	want, err := ParseVersion(canonical)
	if err != nil {
		return false
	}
	comparison := value.Compare(want)
	switch op {
	case ">=":
		return comparison >= 0
	case "<=":
		return comparison <= 0
	case ">":
		return comparison > 0
	case "<":
		return comparison < 0
	case "^":
		// Capability compatibility is its major; minor is a minimum (ADR-20).
		if comparison < 0 || value.Major != want.Major {
			return false
		}
		if capability || want.Major != 0 || precision == 1 {
			return true
		}
		if value.Minor != want.Minor {
			return false
		}
		return want.Minor != 0 || precision == 2 || value.Patch == want.Patch
	case "~":
		return comparison >= 0 && value.Major == want.Major && (precision == 1 || value.Minor == want.Minor)
	default:
		return comparison == 0
	}
}
