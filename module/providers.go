package module

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
)

type providerDeclaration struct {
	owner        string
	index        int
	bindings     []string
	dependencies []string
}

func (r *Registry) recordProviderDeclarations(owner string, providers []foundation.ServiceProvider) {
	for index, provider := range providers {
		if nilValue(provider) {
			continue
		}
		related, ok := provider.(foundation.ServiceProviderWithRelations)
		if !ok {
			continue
		}
		relation, err := providerRelationship(related)
		if err != nil {
			r.boot.problems = append(r.boot.problems, bootProblem("core.module.invalid_provider", fmt.Sprintf("module %q provider[%d] relationship failed", owner, index), err))
			continue
		}
		r.boot.providers = append(r.boot.providers, providerDeclaration{
			owner: owner, index: index,
			bindings: slices.Clone(relation.Bindings), dependencies: slices.Clone(relation.Dependencies),
		})
	}
}

func providerRelationship(provider foundation.ServiceProviderWithRelations) (relation binding.Relationship, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("provider relationship panicked")
		}
	}()
	return provider.Relationship(), nil
}

func (r *Registry) validateProviderDeclarations() {
	s := r.boot
	claims := map[string][]providerDeclaration{}
	for _, provider := range s.providers {
		for _, key := range provider.bindings {
			claims[key] = append(claims[key], provider)
		}
	}
	capabilities := map[string]bool{}
	for _, owner := range s.keys {
		for _, provided := range s.manifests[owner].Provides {
			capabilities[provided.Capability] = true
			declared := false
			for _, claim := range claims[provided.Capability] {
				declared = declared || claim.owner == owner
			}
			if !declared {
				s.graph = append(s.graph, bootProblem("core.module.undeclared_binding", fmt.Sprintf("module %q provides capability %q without a provider relationship", owner, provided.Capability), nil))
			}
		}
	}
	available := map[string]bool{}
	if !nilValue(s.app) {
		var err error
		available, err = applicationBindings(s.app)
		if err != nil {
			s.graph = append(s.graph, bootProblem("core.modules.unavailable", "application bindings cannot be inspected", err))
		}
	}
	keys := make([]string, 0, len(claims))
	for key := range claims {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		var selected []providerDeclaration
		for _, claim := range claims[key] {
			if capabilities[key] {
				if provider, ok := s.selected[key]; !ok || provider.owner != claim.owner {
					continue
				}
			}
			selected = append(selected, claim)
		}
		if len(selected) > 1 {
			s.graph = append(s.graph, bootProblem("core.module.duplicate_binding", fmt.Sprintf("binding %q is claimed by %s provider[%d] and %s provider[%d]", key, selected[0].owner, selected[0].index, selected[1].owner, selected[1].index), nil))
		}
		if len(selected) != 0 {
			available[key] = true
		}
	}
	// Framework bindings are read from this application, never from a fixed
	// base list. Before Bind they are deliberately not guessed.
	if nilValue(s.app) {
		return
	}
	for _, provider := range s.providers {
		for _, dependency := range provider.dependencies {
			if !available[dependency] {
				s.graph = append(s.graph, bootProblem("core.module.missing_binding", fmt.Sprintf("module %q provider[%d] requires missing binding %q", provider.owner, provider.index, dependency), nil))
			}
		}
	}
}

func applicationBindings(app foundation.Application) (bindings map[string]bool, err error) {
	bindings = map[string]bool{}
	if nilValue(app) {
		return bindings, unavailable()
	}
	defer func() {
		if recover() != nil {
			err = errors.New("application bindings unavailable")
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
	s := r.boot
	needed := len(s.selected) != 0
	for _, provider := range s.providers {
		needed = needed || len(provider.dependencies) != 0
	}
	if !needed {
		return
	}
	actual, err := applicationBindings(s.app)
	if err != nil {
		s.problems = append(s.problems, bootProblem("core.modules.unavailable", "cannot verify registered capability bindings", err))
		return
	}
	keys := make([]string, 0, len(s.selected))
	for key := range s.selected {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if !actual[key] {
			s.problems = append(s.problems, bootProblem("core.module.unregistered_binding", fmt.Sprintf("module %q did not register capability %q", s.selected[key].owner, key), nil))
		}
	}
	for _, provider := range s.providers {
		for _, dependency := range provider.dependencies {
			if !actual[dependency] {
				s.problems = append(s.problems, bootProblem("core.module.unregistered_binding", fmt.Sprintf("module %q provider[%d] requires unregistered binding %q", provider.owner, provider.index, dependency), nil))
			}
		}
	}
}
