// Package uidraft is an isolated phase 0 contract sketch for owner review.
// It is not gorazana/core/ui and must not be imported by production code.
package uidraft

import "errors"

type SchemaVersion uint16

const DraftVersion SchemaVersion = 1

type ResourceID string
type PageID string
type ModelID string
type PropertyID string
type NodeID string
type ActionID string
type PermissionID string
type PublicPolicyID string
type RouteName string
type MessageKey string

// Message is a translation key, not HTML. Interpolated data travels separately.
type Message struct {
	Key MessageKey `json:"key"`
}

type PageKind string

const (
	ListKind      PageKind = "list"
	FormKind      PageKind = "form"
	DetailKind    PageKind = "detail"
	SettingsKind  PageKind = "settings"
	DashboardKind PageKind = "dashboard"
	WizardKind    PageKind = "wizard"
	SpecialKind   PageKind = "special" // approved kit plugin; still described by the module
)

// TypeRef identifies a kit-owned renderer and its option contract, not an
// arbitrary module component. Version is the option-contract major version.
type TypeRef struct {
	ID      string `json:"id"`
	Version uint16 `json:"version"`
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

// Models describe explicit public DTO projections. Properties are logical
// names: they are neither database columns nor executable reflection paths.
type Model struct {
	ID         ModelID
	Properties []Property
}

type Property struct {
	ID       PropertyID
	Kind     ValueKind
	Many     bool
	Nullable bool
	Readable bool
	Writable bool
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

// ModelSlot maps a logical DTO model to exactly one literal top-level property
// of DataResponse.Data. Slot is not a path, expression, URL, or lookup function.
// one means an object; many means an array of objects. Missing values clear.
type ModelSlot struct {
	Model       ModelID     `json:"model"`
	Slot        string      `json:"slot"`
	Cardinality Cardinality `json:"cardinality"`
}

// PageModelSlots is startup-only input to schema compilation. Phase 1 must
// generate/check these names and cardinalities against the concrete data DTO.
type PageModelSlots struct {
	Page  PageID
	Slots []ModelSlot
}

// Resource is a server-side module declaration. It is deliberately not a wire
// type. Key identifies an opaque record key within the server-resolved scope.
type Resource struct {
	ID       ResourceID
	Owner    string
	Key      *Binding // nil for non-record resources such as login or dashboard
	Models   []Model
	Pages    []Page
	Bindings []PageModelSlots
	Policies []PagePolicy
	Actions  []Action
	Bulk     []BulkAction
}

func (Resource) MarshalJSON() ([]byte, error) {
	return nil, errors.New("uidraft: Resource is server-only; project a PageSchema")
}

// Page contains exactly one body matching Kind. No action definitions, user
// permissions, values, routes, CSS, classes, sizes, or token values occur here.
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

type LayoutKind string

const (
	WorkspaceLayout LayoutKind = "workspace"
	PublicLayout    LayoutKind = "public"
)

// SchemaRef identifies an immutable startup-compiled schema (or a bounded,
// explicitly declared variant). No per-principal schema generation is implied.
// An ETag for module version alone is insufficient; see DESIGN.md.
type SchemaRef struct {
	ID      string        `json:"id"`
	Version SchemaVersion `json:"version"`
}

type PageSchema struct {
	Ref          SchemaRef   `json:"ref"`
	KitContract  string      `json:"kitContract"`
	Dependencies []TypeRef   `json:"dependencies"`
	ModelSlots   []ModelSlot `json:"modelSlots"`
	Page         Page        `json:"page"`
}

type ListPage struct {
	Rows         ModelID    `json:"rows"`
	Query        ModelID    `json:"query,omitempty"`
	Columns      []Column   `json:"columns"`
	Filters      []Filter   `json:"filters"`
	Search       *Binding   `json:"search,omitempty"`
	Paging       PagingMode `json:"paging"`
	PageSize     uint32     `json:"pageSize"`
	DefaultSort  []Sort     `json:"defaultSort"`
	ColumnPicker bool       `json:"columnPicker"`
	SavedViews   bool       `json:"savedViews"`
	Empty        EmptyState `json:"empty"`
}

type PagingMode string

const (
	PageNumberPaging PagingMode = "page_number"
	CursorPaging     PagingMode = "cursor"
)

type Sort struct {
	Column    NodeID        `json:"column"`
	Direction SortDirection `json:"direction"`
}

type SortDirection string

const (
	Ascending  SortDirection = "asc"
	Descending SortDirection = "desc"
)

type EmptyState struct {
	Title       Message `json:"title"`
	Description Message `json:"description"`
}

type FormPage struct {
	Mode         FormMode `json:"mode"`
	Input        ModelID  `json:"input"`
	Content      Content  `json:"content"`
	GuardUnsaved bool     `json:"guardUnsaved"`
}

type FormMode string

const (
	CreateForm  FormMode = "create"
	EditForm    FormMode = "edit"
	CommandForm FormMode = "command" // login, password reset, MFA challenge, etc.
)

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

// Settings history, details timelines and comments are kit-owned widgets.
type SettingsPage struct {
	Input   ModelID         `json:"input"`
	Groups  []SettingsGroup `json:"groups"`
	History *Widget         `json:"history,omitempty"`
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

// Exactly one of Sections or Tabs is populated. Layout comes from the kit.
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
	ID          NodeID   `json:"id"`
	Title       Message  `json:"title"`
	Description *Message `json:"description,omitempty"`
	Fields      []Field  `json:"fields"`
	Widgets     []Widget `json:"widgets"`
}

type Field struct {
	ID       NodeID       `json:"id"`
	Type     TypeRef      `json:"type"`
	Label    Message      `json:"label"`
	Value    *Binding     `json:"value,omitempty"`
	Input    *Binding     `json:"input,omitempty"`
	Required bool         `json:"required"`
	Options  FieldOptions `json:"options"`
}

// This closed sum is an illustrative generated aggregate. A kit plugin adds a
// concrete typed arm through build-time generation, never map[string]any.
// The phone arm demonstrates the extension shape without adding a dependency.
type FieldOptions struct {
	Text     *TextOptions     `json:"text,omitempty"`
	Secret   *SecretOptions   `json:"secret,omitempty"`
	OTP      *OTPOptions      `json:"otp,omitempty"`
	Number   *NumberOptions   `json:"number,omitempty"`
	Money    *MoneyOptions    `json:"money,omitempty"`
	Date     *DateOptions     `json:"date,omitempty"`
	Choice   *ChoiceOptions   `json:"choice,omitempty"`
	File     *FileOptions     `json:"file,omitempty"`
	Document *DocumentOptions `json:"document,omitempty"`
	Boolean  *BooleanOptions  `json:"boolean,omitempty"`
	Phone    *PhoneOptions    `json:"phone,omitempty"`
}

type TextOptions struct {
	Purpose   TextPurpose `json:"purpose"`
	MaxLength *uint32     `json:"maxLength,omitempty"`
}

type TextPurpose string

const (
	PlainText        TextPurpose = "plain"
	EmailText        TextPurpose = "email"
	RecoveryCodeText TextPurpose = "recovery_code"
)

type SecretOptions struct {
	Purpose SecretPurpose `json:"purpose"`
}

type SecretPurpose string

const (
	CurrentPassword SecretPurpose = "current_password"
	NewPassword     SecretPurpose = "new_password"
)

type OTPOptions struct {
	Digits uint8 `json:"digits"`
}

// Decimals are decimal strings; binary floats do not define money semantics.
type NumberOptions struct {
	Scale   uint8   `json:"scale"`
	Minimum *string `json:"minimum,omitempty"`
	Maximum *string `json:"maximum,omitempty"`
}

type MoneyOptions struct {
	Currency string `json:"currency"` // business currency code, not a display style
}

type DateOptions struct {
	IncludeTime bool `json:"includeTime"`
}

type ChoiceOptions struct {
	Choices    []Choice `json:"choices,omitempty"`
	DataSource string   `json:"dataSource,omitempty"` // named authorized data slot
	Multiple   bool     `json:"multiple"`
}

type Choice struct {
	Value string  `json:"value"`
	Label Message `json:"label"`
}

type FileOptions struct {
	Accept   []string `json:"accept"`
	MaxBytes int64    `json:"maxBytes"`
	Multiple bool     `json:"multiple"`
}

type DocumentOptions struct {
	Profile string `json:"profile"` // registry-owned structured-document profile
}

type BooleanOptions struct{}

type PhoneOptions struct {
	DefaultRegion string `json:"defaultRegion"`
}

type Column struct {
	ID       NodeID        `json:"id"`
	Type     TypeRef       `json:"type"`
	Label    Message       `json:"label"`
	Value    Binding       `json:"value"`
	Sortable bool          `json:"sortable"`
	Options  ColumnOptions `json:"options"`
}

type ColumnOptions struct {
	Text   *ColumnTextOptions   `json:"text,omitempty"`
	Number *NumberOptions       `json:"number,omitempty"`
	Money  *MoneyOptions        `json:"money,omitempty"`
	Date   *DateOptions         `json:"date,omitempty"`
	Status *ColumnStatusOptions `json:"status,omitempty"`
}

type ColumnTextOptions struct{}

type ColumnStatusOptions struct {
	States []StatusMeaning `json:"states"`
}

type StatusMeaning struct {
	Value   string          `json:"value"`
	Label   Message         `json:"label"`
	Meaning SemanticMeaning `json:"meaning"`
}

type SemanticMeaning string

const (
	NeutralMeaning SemanticMeaning = "neutral"
	SuccessMeaning SemanticMeaning = "success"
	WarningMeaning SemanticMeaning = "warning"
	FailureMeaning SemanticMeaning = "failure"
)

type Filter struct {
	ID        NodeID        `json:"id"`
	Type      TypeRef       `json:"type"`
	Label     Message       `json:"label"`
	Parameter Binding       `json:"parameter"`
	Operators []Operator    `json:"operators"`
	Options   FilterOptions `json:"options"`
}

type Operator string

const (
	Equal    Operator = "eq"
	Contains Operator = "contains"
	Before   Operator = "before"
	After    Operator = "after"
)

type FilterOptions struct {
	Text    *TextOptions    `json:"text,omitempty"`
	Choice  *ChoiceOptions  `json:"choice,omitempty"`
	Date    *DateOptions    `json:"date,omitempty"`
	Boolean *BooleanOptions `json:"boolean,omitempty"`
}

type Widget struct {
	ID      NodeID        `json:"id"`
	Type    TypeRef       `json:"type"`
	Label   Message       `json:"label"`
	Data    ModelID       `json:"data"`
	Options WidgetOptions `json:"options"`
}

type WidgetOptions struct {
	Stat     *StatOptions       `json:"stat,omitempty"`
	Chart    *ChartOptions      `json:"chart,omitempty"`
	List     *WidgetListOptions `json:"list,omitempty"`
	Timeline *TimelineOptions   `json:"timeline,omitempty"`
	Comments *CommentsOptions   `json:"comments,omitempty"`
}

type StatOptions struct {
	Value Binding `json:"value"`
}
type ChartOptions struct {
	Category Binding   `json:"category"`
	Series   []Binding `json:"series"`
}
type WidgetListOptions struct {
	Columns []Column `json:"columns"`
}
type TimelineOptions struct {
	Time  Binding `json:"time"`
	Title Binding `json:"title"`
}
type CommentsOptions struct {
	Thread Binding `json:"thread"`
}

// Permission and PublicPolicy are mutually exclusive. PublicPolicy is an
// explicit registered endpoint policy (login/reset/etc.), never a blank bypass.
type Policy struct {
	Permission   PermissionID
	PublicPolicy PublicPolicyID
}

type PagePolicy struct {
	Page   PageID
	Policy Policy
}

type ActionScope string

const (
	PageScope   ActionScope = "page"
	RecordScope ActionScope = "record"
	BulkScope   ActionScope = "bulk"
)

// Action is a server declaration. A projection produces only authorized
// ActionControls. Handler authorization remains mandatory on every execution.
type Action struct {
	ID      ActionID
	Page    PageID
	Type    TypeRef
	Label   Message
	Scope   ActionScope
	Policy  Policy
	Route   RouteName
	Options ActionOptions
}

func (Action) MarshalJSON() ([]byte, error) {
	return nil, errors.New("uidraft: Action is server-only; project an ActionControl")
}

type BulkAction struct {
	Action Action
	MaxIDs uint32 // selected IDs only in this draft; select-all requires a separate token design
}

type ActionOptions struct {
	Navigate *NavigateOptions `json:"navigate,omitempty"`
	Submit   *SubmitOptions   `json:"submit,omitempty"`
	Command  *CommandOptions  `json:"command,omitempty"`
	Export   *ExportOptions   `json:"export,omitempty"`
}

type NavigateOptions struct {
	Destination PageID `json:"destination"`
}
type SubmitOptions struct {
	Input ModelID `json:"input"`
}
type CommandOptions struct {
	Confirmation Message `json:"confirmation"`
	Destructive  bool    `json:"destructive"` // business effect; kit chooses appearance
}
type ExportOptions struct {
	Format ExportFormat `json:"format"`
}
type ExportFormat string

const CSVExport ExportFormat = "csv"

type Placement string

const (
	PagePrimary Placement = "page_primary"
	PageMenu    Placement = "page_menu"
	RowMenu     Placement = "row_menu"
	BulkMenu    Placement = "bulk_menu"
)

type RouteParameter struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type ResolvedRoute struct {
	Name       RouteName        `json:"name"`
	Parameters []RouteParameter `json:"parameters"`
}

type ActionControl struct {
	ID        ActionID       `json:"id"`
	Type      TypeRef        `json:"type"`
	Label     Message        `json:"label"`
	Placement Placement      `json:"placement"`
	Enabled   bool           `json:"enabled"`
	Reason    *Message       `json:"reason,omitempty"`
	Target    *ResolvedRoute `json:"target,omitempty"`
	Options   ActionOptions  `json:"options"`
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

// Controls is always a complete replacement. Missing action = denied.
// Null and empty action arrays both mean no actions, never "retain old".
type Controls struct {
	Revision string           `json:"revision"`
	Page     []ActionControl  `json:"page"`
	Records  []RecordControls `json:"records"`
	Bulk     []ActionControl  `json:"bulk"`
	Fields   []FieldAccess    `json:"fields"`
}

type FieldError struct {
	Input   Binding `json:"input"`
	Code    string  `json:"code"`
	Message string  `json:"message"` // translated plain text; never HTML
}

// DataResponse is a data-only partial Inertia payload. D is a module-defined
// concrete DTO, not any/map at the wire boundary. Schema never appears here.
// Replace Data, Controls and FieldErrors atomically; omitted record properties
// clear. fieldErrors avoids overriding Inertia's existing top-level errors bag.
type DataResponse[D any] struct {
	SchemaRef   SchemaRef    `json:"schemaRef"`
	Data        D            `json:"data"`
	Controls    Controls     `json:"controls"`
	FieldErrors []FieldError `json:"fieldErrors"`
}

type Money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

type Pagination struct {
	Mode       PagingMode `json:"mode"`
	Limit      uint32     `json:"limit"`
	Page       *uint32    `json:"page,omitempty"`
	NextCursor *string    `json:"nextCursor,omitempty"`
	Total      *uint64    `json:"total,omitempty"` // optional; do not count a huge list unnecessarily
}

type ListData[R any] struct {
	Rows       []R        `json:"rows"`
	Pagination Pagination `json:"pagination"`
}

// SpecialPage is the body of a declarative plugin page. Type must be a
// registered kit-owned page plugin; a module supplies no JSX entry or styles.
// These two option arms only illustrate generated kit extension types.
type SpecialPage struct {
	Type    TypeRef            `json:"type"`
	Data    ModelID            `json:"data"`
	Options SpecialPageOptions `json:"options"`
}

type SpecialPageOptions struct {
	Calendar *CalendarPageOptions `json:"calendar,omitempty"`
	Designer *DesignerPageOptions `json:"designer,omitempty"`
}

type CalendarPageOptions struct {
	Title Binding  `json:"title"`
	Start Binding  `json:"start"`
	End   *Binding `json:"end,omitempty"`
}

type DesignerPageOptions struct {
	Document Binding         `json:"document"`
	Purpose  DesignerPurpose `json:"purpose"`
}

type DesignerPurpose string

const (
	DocumentDesigner  DesignerPurpose = "document"
	TimetableDesigner DesignerPurpose = "timetable"
	ReportDesigner    DesignerPurpose = "report"
)
