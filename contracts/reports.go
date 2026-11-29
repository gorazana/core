// reports.go: report sources, implemented by Reports.
//
// Contract        Binding key             Implemented by   Used by
// ReportRegistry  ReportRegistryBinding   Reports          module providers (register their sources)
// ReportSource    (registry entry)        owning module    Reports (runs, previews, delivery)
//
// Reports never reads another module's tables: an owning module offers its
// data as a source and answers through its own use cases and permissions.
package contracts

import (
	"context"
	"errors"
	"time"
)

// ReportRegistryBinding resolves the ReportRegistry. Reports binds it; owning
// modules register their sources from a provider Boot.
const ReportRegistryBinding = "reports.registry"

// ErrReportAccessDenied is returned by a source when the viewer lacks the
// owning module's permission.
var ErrReportAccessDenied = errors.New("the owning module denied access to this report source")

// Report field types. Values are strings: numbers in Go's decimal form, dates
// as YYYY-MM-DD.
const (
	ReportText   = "text"
	ReportNumber = "number"
	ReportDate   = "date"
)

// ReportField describes one typed column of a source.
type ReportField struct {
	Key    string
	Type   string
	Labels map[string]string // by locale; "en" is required
}

// ReportSourceInfo describes a source.
type ReportSourceInfo struct {
	Key    string // "<module>.<name>"
	Module string
	Labels map[string]string
	// Descriptions explain the source by locale.
	Descriptions map[string]string
	Fields       []ReportField
	// Abilities are the owning module's permissions a viewer needs; Reports
	// checks them at run time and for every recipient at delivery.
	Abilities []string
	// Freshness is how old the data may be; zero means live.
	Freshness time.Duration
	// MinGroupSize withholds aggregates of smaller groups (0: none).
	MinGroupSize int
	// MaxRows bounds one query.
	MaxRows int
}

// Report filter operators.
const (
	ReportEquals   = "eq"
	ReportContains = "contains"
	ReportAtLeast  = "gte"
	ReportAtMost   = "lte"
)

// ReportFilter restricts rows on one field.
type ReportFilter struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// ReportQuery asks a source for rows on behalf of Viewer, inside the trusted
// tenant scope carried by ctx. Sources may use Filters to narrow their own
// reads; Reports applies them again to the returned rows.
type ReportQuery struct {
	Viewer  uint
	Filters []ReportFilter
	Limit   int
}

// ReportRow maps field keys to values.
type ReportRow map[string]string

// ReportSource is implemented by the owning module. Rows checks the module's
// own permission for the viewer (ErrReportAccessDenied) and returns only
// what that viewer may see. A source returns the same rows for every viewer
// that holds its Abilities, so a delivered output never shows a recipient
// more than they could run themselves.
type ReportSource interface {
	Info() ReportSourceInfo
	Rows(ctx context.Context, query ReportQuery) ([]ReportRow, error)
}

// ReportRegistry collects sources during boot.
type ReportRegistry interface {
	RegisterReportSource(source ReportSource) error
	ReportSources() []ReportSource
	ReportSource(key string) (ReportSource, bool)
}
