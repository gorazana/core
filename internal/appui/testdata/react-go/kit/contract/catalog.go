package contract

import (
	"fmt"

	"github.com/gorazana/core/ui"
)

const KitID = "gorazana.react"
const BuildID = "0.2.0"

func ref(id string) ui.TypeRef { return ui.TypeRef{ID: "react." + id, Version: 1} }

type TextColumnOptions struct {
	Truncate bool `json:"truncate"`
}
type NumberColumnOptions struct {
	FractionDigits uint8 `json:"fractionDigits" ui:"max=6"`
}
type StatusChoice struct {
	Value string     `json:"value" ui:"minlen=1;maxlen=128"`
	Label ui.Message `json:"label"`
	Tone  string     `json:"tone" ui:"enum=neutral|primary|success|warning|danger|info"`
}
type StatusColumnOptions struct {
	Statuses []StatusChoice `json:"statuses" ui:"minlen=1;maxlen=256"`
}
type DateColumnOptions struct {
	Kind string `json:"kind" ui:"enum=date|datetime"`
}
type BooleanColumnOptions struct {
	TrueLabel  ui.Message `json:"trueLabel"`
	FalseLabel ui.Message `json:"falseLabel"`
}
type MoneyColumnOptions struct {
	FractionDigits uint8 `json:"fractionDigits" ui:"max=6"`
}
type TextFilterOptions struct {
	Maximum uint32 `json:"maximum" ui:"min=1;max=1000"`
}
type ChoiceFilterOptions struct {
	Choices []Choice `json:"choices" ui:"minlen=1;maxlen=256"`
}
type DateFilterOptions struct {
	Kind string `json:"kind" ui:"enum=date|datetime-local"`
}
type BooleanFilterOptions struct {
	TrueLabel  ui.Message `json:"trueLabel"`
	FalseLabel ui.Message `json:"falseLabel"`
}
type StatOptions struct {
	Value   ui.Binding `json:"value"`
	Caption ui.Message `json:"caption"`
	Tone    string     `json:"tone" ui:"enum=neutral|primary|success|warning|danger|info"`
}
type ChartOptions struct {
	Label     ui.Binding `json:"label"`
	Value     ui.Binding `json:"value"`
	Kind      string     `json:"kind" ui:"enum=bar|line"`
	MaxPoints uint16     `json:"maxPoints" ui:"min=1;max=100"`
}
type ListWidgetOptions struct {
	Title       ui.Binding  `json:"title"`
	Description *ui.Binding `json:"description,omitempty"`
	MaxRows     uint16      `json:"maxRows" ui:"min=1;max=100"`
}
type TimelineOptions struct {
	Title       ui.Binding  `json:"title"`
	Description *ui.Binding `json:"description,omitempty"`
	OccurredAt  ui.Binding  `json:"occurredAt"`
}
type StatusOptions struct {
	Value    ui.Binding     `json:"value"`
	Statuses []StatusChoice `json:"statuses" ui:"minlen=1;maxlen=256"`
}
type CommandOptions struct {
	Destructive  bool       `json:"destructive"`
	Confirmation ui.Message `json:"confirmation"`
	Intent       string     `json:"intent" ui:"enum=neutral|primary|success|warning|danger|info"`
}
type OpenPageOptions struct {
	PreserveParent bool `json:"preserveParent"`
}
type ExportOptions struct {
	Format string `json:"format" ui:"enum=csv|xlsx|pdf"`
}
type SetupOptions struct {
	EmptyOnly bool `json:"emptyOnly"`
}
type WorkspaceOptions struct {
	Title ui.Binding `json:"title"`
	Items ui.Binding `json:"items"`
	Mode  string     `json:"mode" ui:"enum=design|preview"`
}
type WorkspaceItem struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Status      string `json:"status"`
}
type WorkspaceData struct {
	Title string          `json:"title"`
	Items []WorkspaceItem `json:"items"`
}

func checkStatuses(statuses []StatusChoice) error {
	seen := map[string]bool{}
	for _, s := range statuses {
		if seen[s.Value] || s.Label.Key == "" {
			return fmt.Errorf("status %q requires a unique value and a label", s.Value)
		}
		seen[s.Value] = true
	}
	return nil
}
func column[O any](id string, kinds ...ui.ValueKind) ui.TypeSpec[O] {
	return ui.TypeSpec[O]{Ref: ref("column." + id), Family: ui.ColumnFamily, Accepts: kinds}
}
func filter[O any](id string, kinds ...ui.ValueKind) ui.TypeSpec[O] {
	return ui.TypeSpec[O]{Ref: ref("filter." + id), Family: ui.FilterFamily, Accepts: kinds}
}
func read(b ui.Binding, kinds ...ui.ValueKind) ui.BindingUse {
	return ui.BindingUse{Binding: b, Accepts: kinds}
}
func titleDescription(title ui.Binding, description *ui.Binding) []ui.BindingUse {
	uses := []ui.BindingUse{read(title, ui.StringValue)}
	if description != nil {
		uses = append(uses, read(*description, ui.StringValue))
	}
	return uses
}
func workspace(name string) ui.Type[WorkspaceOptions] {
	slots := []ui.ActionSlot{}
	for _, slot := range []string{"workspace.refresh", "workspace.primary"} {
		slots = append(slots, ui.ActionSlot{Name: slot, Scope: ui.PageScope, Accepts: []ui.TypeRef{ref("action.command"), ref("action.open_page")}})
	}
	return ui.DefineType(ui.TypeSpec[WorkspaceOptions]{
		Ref:           ref("workspace." + name),
		Family:        ui.PageFamily,
		Cardinality:   ui.OneObject,
		MinimumSchema: ui.SchemaV2,
		ActionSlots:   slots,
		Bindings: func(o WorkspaceOptions) []ui.BindingUse {
			return []ui.BindingUse{read(o.Title, ui.StringValue), read(o.Items, ui.DocumentValue)}
		},
	})
}

var (
	TextColumn   = ui.DefineType(column[TextColumnOptions]("text", ui.StringValue, ui.ReferenceValue))
	NumberColumn = ui.DefineType(column[NumberColumnOptions]("number", ui.IntegerValue, ui.DecimalValue))
	StatusColumn = ui.DefineType(ui.TypeSpec[StatusColumnOptions]{
		Ref:      ref("column.status"),
		Family:   ui.ColumnFamily,
		Accepts:  []ui.ValueKind{ui.StringValue},
		Validate: func(o StatusColumnOptions) error { return checkStatuses(o.Statuses) },
	})
	DateColumn    = ui.DefineType(column[DateColumnOptions]("date", ui.DateValue, ui.DateTimeValue))
	BooleanColumn = ui.DefineType(column[BooleanColumnOptions]("boolean", ui.BooleanValue))
	MoneyColumn   = ui.DefineType(column[MoneyColumnOptions]("money", ui.MoneyValue))
	TextFilter    = ui.DefineType(filter[TextFilterOptions]("text", ui.StringValue))
	ChoiceFilter  = ui.DefineType(ui.TypeSpec[ChoiceFilterOptions]{
		Ref:      ref("filter.choice"),
		Family:   ui.FilterFamily,
		Accepts:  []ui.ValueKind{ui.StringValue},
		Validate: func(o ChoiceFilterOptions) error { return checkChoices(o.Choices) },
	})
	DateFilter    = ui.DefineType(filter[DateFilterOptions]("date", ui.DateValue, ui.DateTimeValue))
	BooleanFilter = ui.DefineType(filter[BooleanFilterOptions]("boolean", ui.BooleanValue))
	Stat          = ui.DefineType(ui.TypeSpec[StatOptions]{Ref: ref("widget.stat"), Family: ui.WidgetFamily, Cardinality: ui.OneObject, Bindings: func(o StatOptions) []ui.BindingUse {
		return []ui.BindingUse{read(o.Value, ui.IntegerValue, ui.DecimalValue, ui.StringValue)}
	}})
	Chart = ui.DefineType(ui.TypeSpec[ChartOptions]{
		Ref:         ref("widget.chart"),
		Family:      ui.WidgetFamily,
		Cardinality: ui.ManyObjects,
		Bindings: func(o ChartOptions) []ui.BindingUse {
			return []ui.BindingUse{read(o.Label, ui.StringValue), read(o.Value, ui.IntegerValue)}
		},
	})
	ListWidget = ui.DefineType(ui.TypeSpec[ListWidgetOptions]{
		Ref:         ref("widget.list"),
		Family:      ui.WidgetFamily,
		Cardinality: ui.ManyObjects,
		Bindings:    func(o ListWidgetOptions) []ui.BindingUse { return titleDescription(o.Title, o.Description) },
	})
	Timeline = ui.DefineType(ui.TypeSpec[TimelineOptions]{
		Ref:         ref("widget.timeline"),
		Family:      ui.WidgetFamily,
		Cardinality: ui.ManyObjects,
		Bindings: func(o TimelineOptions) []ui.BindingUse {
			return append(titleDescription(o.Title, o.Description), read(o.OccurredAt, ui.DateTimeValue, ui.DateValue))
		},
	})
	Status = ui.DefineType(ui.TypeSpec[StatusOptions]{
		Ref:         ref("widget.status"),
		Family:      ui.WidgetFamily,
		Cardinality: ui.OneObject,
		Bindings:    func(o StatusOptions) []ui.BindingUse { return []ui.BindingUse{read(o.Value, ui.StringValue)} },
		Validate:    func(o StatusOptions) error { return checkStatuses(o.Statuses) },
	})
	Command = ui.DefineType(ui.TypeSpec[CommandOptions]{Ref: ref("action.command"), Family: ui.ActionFamily, Validate: func(o CommandOptions) error {
		if o.Destructive && o.Confirmation.Key == "" {
			return fmt.Errorf("destructive command requires a confirmation message")
		}
		return nil
	}})
	OpenPage          = ui.DefineType(ui.TypeSpec[OpenPageOptions]{Ref: ref("action.open_page"), Family: ui.ActionFamily})
	Export            = ui.DefineType(ui.TypeSpec[ExportOptions]{Ref: ref("action.export"), Family: ui.ActionFamily})
	Setup             = ui.DefineType(ui.TypeSpec[SetupOptions]{Ref: ref("action.setup"), Family: ui.ActionFamily})
	Scheduling        = workspace("scheduling")
	Timetable         = workspace("timetable")
	TaskBoard         = workspace("task_board")
	CMS               = workspace("cms")
	DocumentWorkspace = workspace("document")
	Report            = workspace("report")
	Branding          = workspace("branding")
)

// Types returns the complete version-one kit catalogue for ui.BuildManifest.
func Types() []ui.TypeDefinition {
	return []ui.TypeDefinition{
		Text.Definition(),
		Secret.Definition(),
		Number.Definition(),
		Boolean.Definition(),
		ChoiceField.Definition(),
		MultiChoice.Definition(),
		Date.Definition(),
		Reference.Definition(),
		File.Definition(),
		MultiFile.Definition(),
		Money.Definition(),
		Document.Definition(),
		Regional.Definition(),
		Custom.Definition(),
		TextColumn.Definition(),
		NumberColumn.Definition(),
		StatusColumn.Definition(),
		DateColumn.Definition(),
		BooleanColumn.Definition(),
		MoneyColumn.Definition(),
		TextFilter.Definition(),
		ChoiceFilter.Definition(),
		DateFilter.Definition(),
		BooleanFilter.Definition(),
		Stat.Definition(),
		Chart.Definition(),
		ListWidget.Definition(),
		Timeline.Definition(),
		Status.Definition(),
		Command.Definition(),
		OpenPage.Definition(),
		Export.Definition(),
		Setup.Definition(),
		Scheduling.Definition(),
		Timetable.Definition(),
		TaskBoard.Definition(),
		CMS.Definition(),
		DocumentWorkspace.Definition(),
		Report.Definition(),
		Branding.Definition(),
	}
}
