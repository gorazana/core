// data.go: data exchange capabilities owned by Data.
//
// Contract       Binding key          Implemented by      Used by
// DataRegistry   DataRegistryBinding  Data                module providers (register targets and sources)
// ImportTarget   (registry entry)     owning data module  Data (mapping, validation, apply)
// ExportSource   (registry entry)     owning data module  Data (export builder, background exports)
// ExchangeConnector (registry entry)  Data, products      Data (connections: settings, test, runs)
// Import/export values (value)        owning data module  Data
//
// Data hosts the import and export experience (files, mapping, presets,
// review, an explicit apply, background exports); the owning module
// validates and writes its own records and decides what an actor may read.
package contracts

import (
	"context"
	"errors"
)

// DataRegistryBinding resolves the DataRegistry. The data module binds it;
// owning modules register their import targets from a provider Boot.
const DataRegistryBinding = "data.registry"

// ErrDataAccessDenied is returned by a target when the actor lacks the owning
// module's own permission for the operation.
var ErrDataAccessDenied = errors.New("the owning module denied access to these records")

// DataActor is the person on whose behalf a target operates. Implementations
// check their own module permission for UserID with the shared
// PermissionChecker inside the trusted tenant scope carried by ctx.
type DataActor struct {
	UserID uint
}

// ImportField describes one column an import target accepts.
type ImportField struct {
	Key    string
	Labels map[string]string
	// Descriptions explain the expected value by locale.
	Descriptions map[string]string
	Example      string
	Type         string
	Required     bool
	// Identifier marks the column used to match existing records.
	Identifier bool
	MaxLength  int
	// Options lists allowed values, when the set is closed.
	Options []string
}

// ImportSchema is the versioned contract of data a target accepts.
type ImportSchema struct {
	ID      string
	Version int
	Owner   string
	Labels  map[string]string
	Notes   map[string]string
	Fields  []ImportField
	// Abilities lists the owning module's abilities for create and update.
	CreateAbility string
	UpdateAbility string
	MaxRows       int
}

// ImportRow is one parsed row; Line is the 1-based data line in the file.
type ImportRow struct {
	Line   int
	Values map[string]string
}

// Import issue severities.
const (
	ImportError   = "error"
	ImportWarning = "warning"
)

// ImportIssue identifies a row and field. Code is stable for translation.
type ImportIssue struct {
	Line     int
	Field    string
	Severity string
	Code     string
	Message  string
}

// Import row actions.
const (
	ImportCreate = "create"
	ImportUpdate = "update"
	ImportSkip   = "skip"
	ImportReject = "reject"
)

// ImportPlanRow is the intended change for one row.
type ImportPlanRow struct {
	Line    int
	Action  string
	Label   string
	Changes []string
}

// ImportPlan is a dry run. Nothing has been written.
type ImportPlan struct {
	Rows   []ImportPlanRow
	Issues []ImportIssue
}

// Count returns how many rows have the action.
func (p ImportPlan) Count(action string) int {
	n := 0
	for _, row := range p.Rows {
		if row.Action == action {
			n++
		}
	}
	return n
}

// Blocking reports whether any issue is an error.
func (p ImportPlan) Blocking() bool {
	for _, issue := range p.Issues {
		if issue.Severity == ImportError {
			return true
		}
	}
	return false
}

// ImportOptions controls Apply. ValidOnly applies the rows without errors and
// rejects the rest; otherwise any error rejects the whole import.
type ImportOptions struct {
	ValidOnly bool
	// Key is an idempotency key; a target may use it to refuse replays.
	Key string
}

// ImportResult reports what Apply committed.
type ImportResult struct {
	Created  int
	Updated  int
	Skipped  int
	Rejected int
	Plan     ImportPlan
}

// ImportTarget is implemented by the owning module. Apply re-validates and
// writes all accepted rows in one transaction, or nothing.
type ImportTarget interface {
	Schema() ImportSchema
	Plan(ctx context.Context, actor DataActor, rows []ImportRow) (ImportPlan, error)
	Apply(ctx context.Context, actor DataActor, rows []ImportRow, options ImportOptions) (ImportResult, error)
}

// ExportColumn describes one column an export source offers. Default marks
// the columns preselected in the export builder.
type ExportColumn struct {
	Key     string
	Labels  map[string]string
	Type    string
	Default bool
}

// ExportFilter narrows the rows of an export; its options come from
// ExportSource.FilterOptions for the actor.
type ExportFilter struct {
	Key    string
	Labels map[string]string
}

// ExportFilterOption is one value of an export filter.
type ExportFilterOption struct {
	Value  string
	Labels map[string]string
}

// ExportSchema is the versioned contract of data a source offers.
type ExportSchema struct {
	ID      string
	Version int
	Owner   string
	Labels  map[string]string
	Notes   map[string]string
	Columns []ExportColumn
	Filters []ExportFilter
	// Ability is the owning module's read ability. Data checks it for the
	// requester before an export runs and for the downloader at download.
	Ability string
	// MaxRows bounds one export; Data applies its own lower ceiling.
	MaxRows int
}

// ExportQuery asks for one page of rows. Columns are keys of the schema;
// Filters maps filter keys to chosen values. Page starts at 1.
type ExportQuery struct {
	Columns []string
	Filters map[string]string
	Page    int
	PerPage int
}

// ExportRow holds the requested column values the actor may see; a column
// the actor may not see is absent or empty.
type ExportRow map[string]string

// ExportPage is one page of rows and the total the actor may see.
type ExportPage struct {
	Rows  []ExportRow
	Total int
}

// ExportSource is implemented by the owning module. Every call checks the
// owning module's permissions for the actor inside the trusted tenant scope
// carried by ctx and returns only what that actor may see; it returns
// ErrDataAccessDenied when the actor may not read the source at all.
type ExportSource interface {
	Schema() ExportSchema
	FilterOptions(ctx context.Context, actor DataActor, filter string) ([]ExportFilterOption, error)
	Rows(ctx context.Context, actor DataActor, query ExportQuery) (ExportPage, error)
}

// ScopedExportSource optionally narrows the registered export schema to the
// actor's current field and filter permissions. Data rechecks it before a
// queued run executes and before a stored file can be downloaded.
type ScopedExportSource interface {
	SchemaFor(context.Context, DataActor) (ExportSchema, error)
}

// DataRegistry collects import targets and export sources during boot.
type DataRegistry interface {
	RegisterImportTarget(target ImportTarget) error
	ImportTargets() []ImportTarget
	ImportTarget(id string) (ImportTarget, bool)
	RegisterExportSource(source ExportSource) error
	ExportSources() []ExportSource
	ExportSource(id string) (ExportSource, bool)
	RegisterExchangeConnector(connector ExchangeConnector) error
	ExchangeConnectors() []ExchangeConnector
	ExchangeConnector(kind string) (ExchangeConnector, bool)
}

// Exchange setting types rendered by the connection form.
const (
	ExchangeText     = "text"
	ExchangeURL      = "url"
	ExchangeSelect   = "select"
	ExchangeCheckbox = "checkbox"
)

// ExchangeOption is one choice of a select setting.
type ExchangeOption struct {
	Value  string
	Labels map[string]string
}

// ExchangeSetting is one non-secret setting of a connection. Secrets are
// never settings: Data generates, encrypts and shows them once.
type ExchangeSetting struct {
	Key      string
	Labels   map[string]string
	Help     map[string]string
	Type     string
	Options  []ExchangeOption
	Required bool
}

// ExchangeConnection is a configured connection as a connector sees it.
// Secret is the decrypted signing secret, held only for the call.
type ExchangeConnection struct {
	ID       uint
	Kind     string
	Name     string
	Settings map[string]string
	Secret   string
	// RunAs is the person whose authority the connection uses; Data checks
	// that person's permissions again for every run.
	RunAs uint
}

// ExchangeResult is what a test or run reports. Detail is short and never
// carries a secret or a data set.
type ExchangeResult struct {
	OK     bool
	Detail string
}

// ExchangeSettingsError carries field-level problems with settings, keyed by
// setting with a stable code (required, invalid, not_https, ...).
type ExchangeSettingsError struct {
	Fields map[string]string
}

func (e *ExchangeSettingsError) Error() string { return "invalid connection settings" }

// ExchangeConnector is one kind of connection (outgoing webhook, incoming
// webhook, storage exchange, or a product's own). Data stores connections,
// their encrypted secrets and runs, and calls the connector to describe,
// validate and test them inside the tenant scope of ctx.
type ExchangeConnector interface {
	Kind() string
	Labels() map[string]string
	// Settings describes the form; options may depend on the actor.
	Settings(ctx context.Context, actor DataActor) []ExchangeSetting
	// Secret reports whether connections of this kind have a signing secret.
	Secret() bool
	// Validate returns cleaned settings or an *ExchangeSettingsError.
	Validate(ctx context.Context, actor DataActor, settings map[string]string) (map[string]string, error)
	Test(ctx context.Context, connection ExchangeConnection) (ExchangeResult, error)
}
