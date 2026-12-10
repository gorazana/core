package module

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

// CoreVersion is the version of this Core source and its providers/module.json.
const CoreVersion = "0.9.1"

// CheckManifests checks static declarations without reading providers, files or
// configuration. Selection maps capability names to their chosen module keys.
// Nonempty input must include Core's manifest; its version is the authority for
// every module's core range. Independent problems are joined deterministically.
func CheckManifests(manifests []manifest.Manifest, selection map[string]string) error {
	p := planManifests(manifests, capabilitySelection{values: selection})
	bound := p.declaredBindings()
	p.checkRequiredCapabilities(bound)
	p.orderModules()
	return errors.Join(orderedSelectionErrors(p.issues)...)
}

func registryKey(key string) bool {
	return key == "core" || manifest.CheckKey(key) == nil
}

func planManifests(manifests []manifest.Manifest, selection capabilitySelection) *providerPlan {
	s := &registryState{manifests: map[string]manifest.Manifest{}}
	var issues []selectionIssue
	for i, metadata := range manifests {
		if err := manifest.Validate(metadata); err != nil {
			issues = append(issues, selectionIssue{owner: metadata.Key, index: -1,
				err: &manifestError{index: i, err: bootProblem("core.module.invalid_manifest", fmt.Sprintf("manifest[%d] %q is invalid", i, metadata.Key), err)}})
		}
		if !registryKey(metadata.Key) {
			continue
		}
		if _, exists := s.manifests[metadata.Key]; exists {
			issues = append(issues, selectionIssue{owner: metadata.Key, index: -1,
				err: bootProblem("core.module.duplicate", fmt.Sprintf("duplicate module %q", metadata.Key), nil)})
			continue
		}
		s.manifests[metadata.Key] = copyManifest(metadata)
		s.keys = append(s.keys, metadata.Key)
	}
	p := indexCapabilities(s)
	p.issues = issues
	p.checkCoreVersions(len(manifests) != 0)
	p.checkTableOwnership()
	p.chooseCapabilities(selection)
	p.checkVersionsAndConflicts()
	return p
}

func indexCapabilities(s *registryState) *providerPlan {
	p := &providerPlan{
		state: s, provided: map[string]map[string]manifest.APIVersion{},
		required: map[string]map[string]manifest.Requirement{}, known: map[string]bool{},
		candidates: map[string][]capabilityProvider{}, claims: map[string]map[string][]int{},
		selected: map[string]capabilityProvider{},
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
	return p
}

func (p *providerPlan) installed(owner string) bool {
	_, ok := p.state.manifests[owner]
	return ok
}

func (p *providerPlan) declaredBindings() map[string]bool {
	bound := map[string]bool{}
	for capability, candidates := range p.candidates {
		bound[capability] = len(candidates) != 0
	}
	return bound
}

func (p *providerPlan) checkCoreVersions(nonempty bool) {
	core, exists := p.state.manifests["core"]
	var version Version
	valid := false
	if !exists {
		if nonempty {
			p.issues = append(p.issues, selectionIssue{owner: "core", index: -1,
				err: bootProblem("core.module.invalid_core_version", "nonempty manifest input requires Core's manifest", nil)})
		}
	} else {
		var err error
		version, err = ParseVersion(core.Version)
		valid = err == nil
		if err != nil {
			p.issues = append(p.issues, selectionIssue{owner: "core", index: -1,
				err: bootProblem("core.module.invalid_core_version", "Core's manifest version is invalid", err)})
		}
	}
	for _, owner := range capabilityKeys(p.state.manifests) {
		required := p.state.manifests[owner].Core
		constraint, err := ParseRange(required)
		if err != nil {
			p.issues = append(p.issues, selectionIssue{owner: owner, index: -1,
				err: fmt.Errorf("module %q core range: %w", owner, err)})
			continue
		}
		if valid && !constraint.Allows(version) {
			p.issues = append(p.issues, selectionIssue{owner: owner, index: -1,
				err: bootProblem("core.module.incompatible_core", fmt.Sprintf("module %q requires core %q; selected Core manifest is %s", owner, required, core.Version), nil)})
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
		case !p.installed(owner):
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
		// Core's defaults yield to exactly one other provider (ADR-23 R38,
		// amending ADR-21 R11.3); with two or more others core is not named.
		others := make([]capabilityProvider, 0, len(candidates))
		for _, candidate := range candidates {
			if candidate.owner != "core" {
				others = append(others, candidate)
			}
		}
		if len(others) == 1 {
			p.selected[capability] = others[0]
			continue
		}
		owners := make([]string, 0, len(others))
		for _, candidate := range others {
			owners = append(owners, candidate.owner)
		}
		p.issues = append(p.issues, capabilityIssue(owners[0], -1, capability, errs.New(errs.Invalid, "core.capability.ambiguous", "core.capability.ambiguous"),
			map[string]string{"capability": capability, "modules": strings.Join(owners, ","), "config": fmt.Sprintf("%q: %q,", capability, "<module>")}, nil))
	}
}

func (p *providerPlan) checkVersionsAndConflicts() {
	for _, owner := range capabilityKeys(p.state.manifests) {
		for _, capability := range capabilityKeys(p.required[owner]) {
			requirement := p.required[owner][capability]
			constraint, err := ParseRange(requirement.Range)
			if err != nil {
				p.issues = append(p.issues, selectionIssue{owner: owner, index: -1, capability: capability,
					err: fmt.Errorf("module %q capability %q range: %w", owner, capability, err)})
				continue
			}
			if provider, ok := p.selected[capability]; ok && !constraint.AllowsAPI(provider.version) {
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
