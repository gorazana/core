package module

import (
	"fmt"
	"sort"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/ui"
)

// UIDescriptionProvider is optional. Modules describe pages using kit types;
// the application's outer UI adapter selects the kit and its client manifest.
type UIDescriptionProvider interface {
	UIDescriptions() ui.Module
}

// UIDescriptions registers the owner's one description set before routing.
// Declarations are startup inputs, not a mutable runtime registry. The UI
// compiler copies and validates them before any document is published.
func (r *Registry) UIDescriptions(owner string, description ui.Module) {
	if !r.owner(owner) {
		return
	}
	if string(description.ID) != owner {
		r.errors = append(r.errors, fmt.Errorf("UI descriptions: %s cannot describe %s", owner, description.ID))
		return
	}
	for _, existing := range r.uiDescriptions {
		if existing.owner == owner {
			r.errors = append(r.errors, fmt.Errorf("duplicate UI descriptions for %s", owner))
			return
		}
	}
	r.uiDescriptions = append(r.uiDescriptions, entry[ui.Module]{owner: owner, value: description})
}

func UIDescriptions(owner string, description ui.Module) {
	Current().UIDescriptions(owner, description)
}

// CollectUIDescriptions reads explicit module contributions. Legacy module
// descriptors need not implement UIDescriptionProvider.
func (r *Registry) CollectUIDescriptions(modules []Module) error {
	for _, item := range modules {
		if provider, ok := item.(UIDescriptionProvider); ok {
			r.UIDescriptions(item.Name(), provider.UIDescriptions())
		}
	}
	return r.Validate()
}

// UIInputs is the authoritative, finalized application input to the neutral
// UI compiler. Routes and permissions cannot be invented by a UI module.
type UIInputs struct {
	Modules     []ui.Module
	Routes      []ui.RouteDefinition
	Permissions []ui.PermissionID
}

func (r *Registry) UIInputs() (UIInputs, error) {
	if !r.runtimeDone || !r.finalized {
		return UIInputs{}, fmt.Errorf("UI compilation requires finalized module routes and permissions")
	}
	if err := r.Validate(); err != nil {
		return UIInputs{}, err
	}
	inputs := UIInputs{Modules: ordered(r, r.uiDescriptions)}
	exposed := make(map[string]bool, len(r.clientRoutes))
	for _, named := range r.ClientRoutes() {
		exposed[named.Name] = true
	}
	for _, named := range r.NamedRoutes() {
		inputs.Routes = append(inputs.Routes, ui.RouteDefinition{
			Name: ui.RouteName(named.Name), Owner: ui.ModuleID(named.Owner),
			Method: named.Method, Parameters: append([]string(nil), named.Params...),
			Exposed: exposed[named.Name],
		})
	}
	seen := map[string]bool{}
	for _, definitions := range [][]entry[corecontracts.PermissionDefinition]{r.permissions, r.tenantPermissions} {
		for _, definition := range definitions {
			if !seen[definition.value.Name] {
				seen[definition.value.Name] = true
				inputs.Permissions = append(inputs.Permissions, ui.PermissionID(definition.value.Name))
			}
		}
	}
	sort.Slice(inputs.Permissions, func(i, j int) bool { return inputs.Permissions[i] < inputs.Permissions[j] })
	return inputs, nil
}
