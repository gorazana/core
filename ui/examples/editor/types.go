// Package editor is a contract fixture for a kit-owned special workspace.
// It contributes named action slots; it contains no module JSX or styles.
package editor

import "github.com/gorazana/core/ui"

type EditorOptions struct {
	Mode string `json:"mode" ui:"enum=article|template"`
}

var Page = ui.DefineType(ui.TypeSpec[EditorOptions]{
	Ref: ui.TypeRef{ID: "example.editor.workspace", Version: 1}, Family: ui.PageFamily,
	// Deliberately omit MinimumSchema: named slots still require V2 even
	// when the plugin's declared minimum defaults to V1.
	Cardinality: ui.OneObject,
	ActionSlots: []ui.ActionSlot{
		{Name: "document.save", Scope: ui.PageScope, Accepts: []ui.TypeRef{{ID: "kit.action.command", Version: 1}}},
		{Name: "document.publish", Scope: ui.PageScope, Accepts: []ui.TypeRef{{ID: "kit.action.command", Version: 1}}},
	},
})
