// Package kit is a small contract-only acceptance fixture, not the React kit.
// Production kit packages own their constructors, semantic options and renderers.
package kit

import "github.com/gorazana/core/ui"

type TextOptions struct {
	Purpose string `json:"purpose" ui:"enum=plain|email|recovery_code"`
	Maximum uint32 `json:"maximum" ui:"min=1;max=500"`
}
type SecretOptions struct {
	Purpose string `json:"purpose" ui:"enum=current_password|new_password"`
}
type TextColumnOptions struct {
	Truncate bool `json:"truncate"`
}
type NumberColumnOptions struct {
	MinimumFraction uint8 `json:"minimumFraction" ui:"min=0;max=6"`
}
type SearchOptions struct {
	MinimumLength uint8 `json:"minimumLength" ui:"min=0;max=20"`
}
type StatOptions struct {
	Value ui.Binding `json:"value"`
}
type OpenPageOptions struct {
	PreserveParent bool `json:"preserveParent"`
}
type CommandOptions struct {
	Destructive bool `json:"destructive"`
}

var Text = ui.DefineType(ui.TypeSpec[TextOptions]{Ref: ui.TypeRef{ID: "kit.field.text", Version: 1}, Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.StringValue}})
var Secret = ui.DefineType(ui.TypeSpec[SecretOptions]{Ref: ui.TypeRef{ID: "kit.field.secret", Version: 1}, Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.StringValue}, Secret: true})
var TextColumn = ui.DefineType(ui.TypeSpec[TextColumnOptions]{Ref: ui.TypeRef{ID: "kit.column.text", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.StringValue}})
var NumberColumn = ui.DefineType(ui.TypeSpec[NumberColumnOptions]{Ref: ui.TypeRef{ID: "kit.column.number", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.IntegerValue}})
var Search = ui.DefineType(ui.TypeSpec[SearchOptions]{Ref: ui.TypeRef{ID: "kit.filter.search", Version: 1}, Family: ui.FilterFamily, Accepts: []ui.ValueKind{ui.StringValue}})
var Stat = ui.DefineType(ui.TypeSpec[StatOptions]{Ref: ui.TypeRef{ID: "kit.widget.stat", Version: 1}, Family: ui.WidgetFamily, Cardinality: ui.OneObject,
	Bindings: func(options StatOptions) []ui.BindingUse {
		return []ui.BindingUse{{Binding: options.Value, Accepts: []ui.ValueKind{ui.IntegerValue}}}
	}})
var OpenPage = ui.DefineType(ui.TypeSpec[OpenPageOptions]{Ref: ui.TypeRef{ID: "kit.action.open_page", Version: 1}, Family: ui.ActionFamily})
var Command = ui.DefineType(ui.TypeSpec[CommandOptions]{Ref: ui.TypeRef{ID: "kit.action.command", Version: 1}, Family: ui.ActionFamily})

func Types() []ui.TypeDefinition {
	return []ui.TypeDefinition{Text.Definition(), Secret.Definition(), TextColumn.Definition(), NumberColumn.Definition(), Search.Definition(), Stat.Definition(), OpenPage.Definition(), Command.Definition()}
}
