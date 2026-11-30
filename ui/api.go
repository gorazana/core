package ui

import (
	"errors"
	"reflect"
)

type ModuleID string
type ResourceID string
type PageID string
type ModelID string
type PropertyID string
type NodeID string
type ActionID string
type PermissionID string
type PublicPolicyID string
type RouteName string
type VariantID string
type SchemaMajor uint16

const (
	SchemaV1       SchemaMajor = 1
	SchemaV2       SchemaMajor = 2
	CurrentSchema              = SchemaV2
	MaxCorrelation uint64      = 1<<53 - 1
)

var (
	ErrInvalid            = errors.New("ui: invalid contract")
	ErrNotFound           = errors.New("ui: not found")
	ErrUnsupportedVersion = errors.New("ui: unsupported schema version")
	ErrUnrepresentable    = errors.New("ui: schema cannot represent required capabilities")
	ErrStaleResponse      = errors.New("ui: stale response")
)

type Message struct {
	Key string `json:"key"`
}
type TypeRef struct {
	ID      string `json:"id"`
	Version uint16 `json:"version"`
}
type SchemaRef struct {
	ID      string      `json:"id" ui:"minlen=1"`
	Version SchemaMajor `json:"version" ui:"min=1;max=2"`
}
type Binding struct {
	Model    ModelID    `json:"model"`
	Property PropertyID `json:"property"`
}
type Cardinality string

const (
	OneObject   Cardinality = "one"
	ManyObjects Cardinality = "many"
)

type ModelSlot struct {
	Model       ModelID     `json:"model"`
	Slot        string      `json:"slot"`
	Cardinality Cardinality `json:"cardinality"`
}

type ValueKind string

const (
	StringValue    ValueKind = "string"
	BooleanValue   ValueKind = "boolean"
	IntegerValue   ValueKind = "integer"
	DecimalValue   ValueKind = "decimal"
	MoneyValue     ValueKind = "money"
	DateValue      ValueKind = "date"
	DateTimeValue  ValueKind = "datetime"
	ReferenceValue ValueKind = "reference"
	FileValue      ValueKind = "file"
	DocumentValue  ValueKind = "document"
)

type Property struct {
	ID       PropertyID
	Kind     ValueKind
	Many     bool
	Nullable bool
}
type ReadProperty = Property
type InputProperty = Property

// ModelMetadata names explicitly selected DTOs. InputType is the submitted
// input; ValuesType is its safe echoed subset, never automatically the input.
type ModelMetadata struct {
	ID         ModelID
	ReadType   reflect.Type
	InputType  reflect.Type
	ValuesType reflect.Type
	Properties []Property
}
type Model struct{ metadata ModelMetadata }

func DefineReadModel[T any](id ModelID, properties ...ReadProperty) Model {
	return Model{ModelMetadata{ID: id, ReadType: reflect.TypeFor[T](), Properties: append([]Property(nil), properties...)}}
}
func DefineInputModel[I, V any](id ModelID, properties ...InputProperty) Model {
	return Model{ModelMetadata{ID: id, InputType: reflect.TypeFor[I](), ValuesType: reflect.TypeFor[V](), Properties: append([]Property(nil), properties...)}}
}

type PageKind string

const (
	ListKind      PageKind = "list"
	FormKind      PageKind = "form"
	DetailKind    PageKind = "detail"
	SettingsKind  PageKind = "settings"
	DashboardKind PageKind = "dashboard"
	WizardKind    PageKind = "wizard"
	SpecialKind   PageKind = "special"
)

type LayoutKind string

const (
	WorkspaceLayout LayoutKind = "workspace"
	PublicLayout    LayoutKind = "public"
)

type Page struct {
	ID        PageID        `json:"id"`
	Resource  ResourceID    `json:"resource"`
	Kind      PageKind      `json:"kind"`
	RecordKey *Binding      `json:"recordKey,omitempty"`
	Title     Message       `json:"title"`
	Layout    LayoutKind    `json:"layout"`
	List      *ListPage     `json:"list,omitempty"`
	Form      *FormPage     `json:"form,omitempty"`
	Detail    *DetailPage   `json:"detail,omitempty"`
	Settings  *SettingsPage `json:"settings,omitempty"`
	Dashboard *Dashboard    `json:"dashboard,omitempty"`
	Wizard    *Wizard       `json:"wizard,omitempty"`
	Special   *SpecialPage  `json:"special,omitempty"`
}
type PageSpec struct {
	Page
	Route    RouteName
	Policy   Policy
	Variants []VariantSpec
}
type VariantSpec struct {
	ID     VariantID
	Page   Page
	Policy Policy
}
type PageDeclaration struct {
	spec     PageSpec
	slots    []ModelSlot
	dataType reflect.Type
}

func DefinePage[D any](spec PageSpec, slots ...ModelSlot) PageDeclaration {
	return PageDeclaration{spec: spec, slots: append([]ModelSlot(nil), slots...), dataType: reflect.TypeFor[D]()}
}

type PageSchema struct {
	Ref          SchemaRef   `json:"ref"`
	KitContract  string      `json:"kitContract"`
	Dependencies []TypeRef   `json:"dependencies"`
	ModelSlots   []ModelSlot `json:"modelSlots"`
	Page         Page        `json:"page"`
}
type ListPage struct {
	Rows         ModelID     `json:"rows"`
	Query        ModelID     `json:"query,omitempty"`
	Columns      []Column    `json:"columns"`
	Filters      []Filter    `json:"filters"`
	Search       *Binding    `json:"search,omitempty"`
	Paging       PagingMode  `json:"paging"`
	PageSize     uint32      `json:"pageSize"`
	DefaultSort  []Sort      `json:"defaultSort"`
	ColumnPicker bool        `json:"columnPicker"`
	SavedViews   bool        `json:"savedViews"`
	Empty        EmptyState  `json:"empty"`
	Accessories  []Accessory `json:"accessories,omitempty"`
}
type PagingMode string

const (
	PageNumberPaging PagingMode = "page_number"
	CursorPaging     PagingMode = "cursor"
)

type SortDirection string

const (
	Ascending  SortDirection = "asc"
	Descending SortDirection = "desc"
)

type Sort struct {
	Column    NodeID        `json:"column"`
	Direction SortDirection `json:"direction"`
}
type EmptyState struct {
	Title       Message `json:"title"`
	Description Message `json:"description"`
}
type AccessoryRegion string

const (
	SummaryRegion    AccessoryRegion = "summary"
	AfterTableRegion AccessoryRegion = "after_table"
)

type Accessory struct {
	Region  AccessoryRegion `json:"region"`
	Widgets []Widget        `json:"widgets,omitempty"`
	Section *Section        `json:"section,omitempty"`
}
type FormMode string

const (
	CreateForm  FormMode = "create"
	EditForm    FormMode = "edit"
	CommandForm FormMode = "command"
)

type FormPage struct {
	Mode         FormMode `json:"mode"`
	Input        ModelID  `json:"input"`
	Content      Content  `json:"content"`
	GuardUnsaved bool     `json:"guardUnsaved"`
}
type DetailPage struct {
	Record  ModelID       `json:"record"`
	Content Content       `json:"content"`
	Related []RelatedList `json:"related"`
}
type RelatedList struct {
	ID       NodeID     `json:"id"`
	Resource ResourceID `json:"resource"`
	Page     PageID     `json:"page"`
	Label    Message    `json:"label"`
}
type SettingsPage struct {
	Input  ModelID         `json:"input"`
	Groups []SettingsGroup `json:"groups"`
}
type SettingsGroup struct {
	ID      NodeID  `json:"id"`
	Label   Message `json:"label"`
	Content Content `json:"content"`
}
type Dashboard struct {
	Widgets []Widget `json:"widgets"`
}
type Wizard struct {
	Input ModelID      `json:"input"`
	Steps []WizardStep `json:"steps"`
}
type WizardStep struct {
	ID      NodeID  `json:"id"`
	Title   Message `json:"title"`
	Content Content `json:"content"`
	Review  bool    `json:"review"`
}
type Content struct {
	Sections []Section `json:"sections,omitempty"`
	Tabs     []Tab     `json:"tabs,omitempty"`
}
type Tab struct {
	ID       NodeID    `json:"id"`
	Label    Message   `json:"label"`
	Sections []Section `json:"sections"`
}
type Section struct {
	ID      NodeID   `json:"id"`
	Title   Message  `json:"title"`
	Fields  []Field  `json:"fields"`
	Widgets []Widget `json:"widgets"`
}

type FieldSpec struct {
	ID       NodeID
	Label    Message
	Value    *Binding
	Input    *Binding
	Required bool
}
type Field struct {
	ID       NodeID   `json:"id"`
	Type     TypeRef  `json:"type"`
	Label    Message  `json:"label"`
	Value    *Binding `json:"value,omitempty"`
	Input    *Binding `json:"input,omitempty"`
	Required bool     `json:"required"`
	Options  Options  `json:"options"`
}
type ColumnSpec struct {
	ID       NodeID
	Label    Message
	Value    Binding
	Sortable bool
}
type Column struct {
	ID       NodeID  `json:"id"`
	Type     TypeRef `json:"type"`
	Label    Message `json:"label"`
	Value    Binding `json:"value"`
	Sortable bool    `json:"sortable"`
	Options  Options `json:"options"`
}
type Operator string

const (
	Equal    Operator = "eq"
	Contains Operator = "contains"
	Before   Operator = "before"
	After    Operator = "after"
)

type FilterSpec struct {
	ID        NodeID
	Label     Message
	Parameter Binding
	Operators []Operator
}
type Filter struct {
	ID        NodeID     `json:"id"`
	Type      TypeRef    `json:"type"`
	Label     Message    `json:"label"`
	Parameter Binding    `json:"parameter"`
	Operators []Operator `json:"operators"`
	Options   Options    `json:"options"`
}
type WidgetSpec struct {
	ID    NodeID
	Label Message
	Data  ModelID
}
type Widget struct {
	ID      NodeID  `json:"id"`
	Type    TypeRef `json:"type"`
	Label   Message `json:"label"`
	Data    ModelID `json:"data"`
	Options Options `json:"options"`
}
type SpecialPageSpec struct{ Data ModelID }
type SpecialPage struct {
	Type    TypeRef `json:"type"`
	Data    ModelID `json:"data"`
	Options Options `json:"options"`
}

type Policy struct {
	Permission   PermissionID
	PublicPolicy PublicPolicyID
}
type ActionScope string

const (
	PageScope   ActionScope = "page"
	RecordScope ActionScope = "record"
	BulkScope   ActionScope = "bulk"
)

type Placement string

const (
	PagePrimary Placement = "page_primary"
	PageMenu    Placement = "page_menu"
	RowMenu     Placement = "row_menu"
	BulkMenu    Placement = "bulk_menu"
)

type Surface string

const (
	PageSurface   Surface = "page"
	DrawerSurface Surface = "drawer"
)

type PageTarget struct {
	Page    PageID  `json:"page"`
	Surface Surface `json:"surface"`
}
type ParameterSource struct {
	Name    string
	Binding Binding
}
type ActionSpec struct {
	ID          ActionID
	Page        PageID
	Label       Message
	Scope       ActionScope
	Policy      Policy
	Route       RouteName
	Parameters  []ParameterSource
	Input       ModelID
	MaxIDs      uint32
	Placement   Placement
	Destination *PageTarget
	Slot        string
}
type Action struct {
	spec    ActionSpec
	ref     TypeRef
	options Options
}

func (a Action) Spec() ActionSpec           { return cloneActionSpec(a.spec) }
func (a Action) Type() TypeRef              { return a.ref }
func (a Action) OptionsJSON() []byte        { return a.options.Bytes() }
func (Action) MarshalJSON() ([]byte, error) { return nil, errors.New("ui: Action is server-only") }

type Resource struct {
	ID      ResourceID
	Owner   ModuleID
	Key     *Binding
	Models  []Model
	Pages   []PageDeclaration
	Actions []Action
}

func (Resource) MarshalJSON() ([]byte, error) { return nil, errors.New("ui: Resource is server-only") }

type Module struct {
	ID        ModuleID
	Version   string
	Resources []Resource
}
type RouteDefinition struct {
	Name       RouteName
	Owner      ModuleID
	Method     string
	Parameters []string
	Exposed    bool
}
type PublicPolicyDefinition struct {
	ID     PublicPolicyID
	Pages  []PageID
	Routes []RouteName
}
type Application struct {
	KitID          string
	BuildID        string
	Modules        []Module
	Types          []TypeDefinition
	ClientManifest Manifest
	Routes         []RouteDefinition
	Permissions    []PermissionID
	PublicPolicies []PublicPolicyDefinition
}

// ResponseContext is correlation metadata, not client-provided authority.
// Scope must be issued by the server's current identity/tenant/session context.
// Generation and Request are positive JavaScript-safe integers.
type ResponseContext struct {
	Scope      string `json:"scope" ui:"minlen=1;maxlen=256"`
	Instance   string `json:"instance" ui:"pattern=^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$"`
	Generation uint64 `json:"generation" ui:"min=1;max=9007199254740991"`
	Request    uint64 `json:"request" ui:"min=1;max=9007199254740991"`
}
type RouteParameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
type ResolvedRoute struct {
	Name       RouteName        `json:"name"`
	Parameters []RouteParameter `json:"parameters"`
}
type ActionControl struct {
	ID          ActionID       `json:"id"`
	Type        TypeRef        `json:"type"`
	Label       Message        `json:"label"`
	Placement   Placement      `json:"placement"`
	Enabled     bool           `json:"enabled"`
	MaxIDs      uint32         `json:"maxIds,omitempty" ui:"min=0;max=1000"`
	Reason      *Message       `json:"reason,omitempty"`
	Target      *ResolvedRoute `json:"target,omitempty"`
	Destination *PageTarget    `json:"destination,omitempty"`
	Options     Options        `json:"options"`
}
type RecordControls struct {
	Key     string          `json:"key"`
	Actions []ActionControl `json:"actions"`
}
type FieldAccess struct {
	Field    NodeID `json:"field"`
	Visible  bool   `json:"visible"`
	Writable bool   `json:"writable"`
	Required bool   `json:"required"`
}
type NamedActionControl struct {
	Slot   string        `json:"slot"`
	Key    string        `json:"key,omitempty"`
	Action ActionControl `json:"action"`
}
type Controls struct {
	Context  ResponseContext      `json:"context"`
	Revision string               `json:"revision"`
	Page     []ActionControl      `json:"page"`
	Records  []RecordControls     `json:"records"`
	Bulk     []ActionControl      `json:"bulk"`
	Fields   []FieldAccess        `json:"fields"`
	Named    []NamedActionControl `json:"named"`
}
type FieldError struct {
	Input   Binding `json:"input"`
	Code    string  `json:"code"`
	Message string  `json:"message"`
}
type Response[D any] struct {
	SchemaRef   SchemaRef    `json:"schemaRef"`
	Data        D            `json:"data"`
	Controls    Controls     `json:"controls"`
	FieldErrors []FieldError `json:"fieldErrors"`
}
type Pagination struct {
	Mode       PagingMode `json:"mode"`
	Limit      uint32     `json:"limit"`
	Page       *uint32    `json:"page,omitempty"`
	NextCursor *string    `json:"nextCursor,omitempty"`
	Total      *uint64    `json:"total,omitempty"`
}
type Money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}
