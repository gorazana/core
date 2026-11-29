package workspace

import "github.com/gorazana/core/contracts"

// PlaceholderAbility gates every reserved workspace. It is the general
// workspace-access permission declared by the Access module's catalogue.
const PlaceholderAbility = "access.dashboard.view"

// Sidebar sections used by WorkspaceApp.Section.
const SectionPrimary = "primary"

// Navigation groups (UX-W1-04) are declared by core, in display order;
// modules choose one in WorkspaceApp.Group. Labels are the catalogue keys
// "core.group_<key>", which products may reword.
const (
	GroupWork         = "work"
	GroupContent      = "content"
	GroupData         = "data"
	GroupOrganisation = "organisation"
	GroupOversight    = "oversight"
	GroupPlatform     = "platform"
)

// Groups lists the declared groups in sidebar order (platform first: it is
// the platform realm's own work).
var Groups = []string{GroupPlatform, GroupWork, GroupContent, GroupData, GroupOrganisation, GroupOversight}

// IsGroup reports whether key is a declared group.
func IsGroup(key string) bool {
	for _, group := range Groups {
		if group == key {
			return true
		}
	}
	return false
}

// GroupOf is the app's group, "work" when it names none (placeholders may
// carry free text, which also falls back to "work").
func GroupOf(app contracts.WorkspaceApp) string {
	if IsGroup(app.Group) {
		return app.Group
	}
	return GroupWork
}

// GroupLabel is the catalogue key naming a declared group, or the text itself.
func GroupLabel(group string) string {
	if IsGroup(group) {
		return "core.group_" + group
	}
	return group
}

// Reserve registers workspaces a product plans to build. Each opens an honest
// placeholder page describing its planned scope; a module later replaces the
// entry by registering an app with the same key. The starter reserves none.
func (r *Registry) Reserve(apps ...contracts.WorkspaceApp) error {
	reserved := make([]contracts.WorkspaceApp, len(apps))
	for i, app := range apps {
		if app.Ability == "" {
			app.Ability = PlaceholderAbility
		}
		app.Placeholder = true
		reserved[i] = app
	}
	return r.Register(reserved...)
}
