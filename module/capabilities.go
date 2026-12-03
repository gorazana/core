package module

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

type capabilityProvider struct {
	owner   string
	version manifest.APIVersion
}

func (r *Registry) resolveCapabilities(selection map[string]string) {
	s := r.boot
	s.graph = nil
	providers := map[string][]capabilityProvider{}
	keys := s.keys
	for _, key := range keys {
		for _, provided := range s.manifests[key].Provides {
			providers[provided.Capability] = append(providers[provided.Capability], capabilityProvider{owner: key, version: provided.Version})
		}
	}
	capabilities := make([]string, 0, len(providers))
	for capability := range providers {
		capabilities = append(capabilities, capability)
	}
	sort.Strings(capabilities)
	selected := map[string]capabilityProvider{}
	s.selected = selected
	for _, capability := range capabilities {
		candidates := providers[capability]
		if owner := selection[capability]; owner != "" {
			found := false
			for _, candidate := range candidates {
				if candidate.owner == owner {
					selected[capability], found = candidate, true
					break
				}
			}
			if !found {
				s.graph = append(s.graph, bootProblem("core.module.invalid_selection", fmt.Sprintf("capability %q is not provided by selected module %q", capability, owner), nil))
			}
			continue
		}
		if len(candidates) == 1 {
			selected[capability] = candidates[0]
			continue
		}
		owners := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			owners = append(owners, candidate.owner)
		}
		s.graph = append(s.graph, bootProblem("core.module.ambiguous_capability", fmt.Sprintf("capability %q is provided by %s", capability, strings.Join(owners, ", ")), nil))
	}
	configured := make([]string, 0, len(selection))
	for capability := range selection {
		configured = append(configured, capability)
	}
	sort.Strings(configured)
	for _, capability := range configured {
		if len(providers[capability]) == 0 || selection[capability] == "" {
			s.graph = append(s.graph, bootProblem("core.module.invalid_selection", fmt.Sprintf("capability %q selects unavailable module %q", capability, selection[capability]), nil))
		}
	}
	dependencies := map[string][]string{}
	for _, key := range keys {
		metadata := s.manifests[key]
		for _, requirement := range metadata.Requires {
			provider, ok := selected[requirement.Capability]
			if !ok {
				if len(providers[requirement.Capability]) == 0 && !requirement.Optional {
					s.graph = append(s.graph, bootProblem("core.module.missing_capability", fmt.Sprintf("module %q requires capability %q", key, requirement.Capability), nil))
				}
				continue
			}
			if !apiVersionInRange(provider.version, requirement.Range) {
				s.graph = append(s.graph, bootProblem("core.module.incompatible_capability", fmt.Sprintf("module %q requires %q in %q; %s provides %d.%d", key, requirement.Capability, requirement.Range, provider.owner, provider.version.Major, provider.version.Minor), nil))
			}
			if provider.owner != key && !slices.Contains(dependencies[key], provider.owner) {
				dependencies[key] = append(dependencies[key], provider.owner)
			}
		}
		for _, conflict := range metadata.Conflicts {
			if provider, ok := selected[conflict.Capability]; ok {
				s.graph = append(s.graph, bootProblem("core.module.capability_conflict", fmt.Sprintf("module %q conflicts with %q provided by %s", key, conflict.Capability, provider.owner), nil))
			}
		}
	}
	s.order = map[string]int{"core": 0}
	s.modules = nil
	if core, ok := s.byKey["core"]; ok {
		s.modules = append(s.modules, core)
	}
	pending := make([]string, 0, len(keys))
	for _, key := range keys {
		if key != "core" {
			pending = append(pending, key)
		}
	}
	for len(pending) != 0 {
		progress := false
		for i := 0; i < len(pending); {
			key := pending[i]
			ready := true
			for _, dependency := range dependencies[key] {
				if _, seen := s.order[dependency]; !seen {
					ready = false
					break
				}
			}
			if !ready {
				i++
				continue
			}
			s.order[key] = len(s.order)
			s.modules = append(s.modules, s.byKey[key])
			pending = append(pending[:i], pending[i+1:]...)
			progress = true
		}
		if !progress {
			s.graph = append(s.graph, bootProblem("core.module.dependency_cycle", "capability dependency cycle among "+strings.Join(pending, ", "), nil))
			for _, key := range pending {
				s.order[key] = len(s.order)
				s.modules = append(s.modules, s.byKey[key])
			}
			break
		}
	}
	r.validateProviderDeclarations()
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
