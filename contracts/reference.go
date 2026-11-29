// reference.go: shared codes and civil calendars, implemented by Reference.
//
// Contract       Binding key             Implemented by  Used by
// ReferenceData      ReferenceDataBinding      Reference  modules storing shared codes
// BusinessCalendars  BusinessCalendarsBinding  Reference  modules calculating civil due dates
// ReferenceListCatalogue ReferenceDataBinding    Reference  optional; settings pickers naming the lists a tenant sees
// BusinessCalendarCatalogue BusinessCalendarsBinding Reference optional; settings pickers naming the tenant's calendars
// BusinessPeriodCatalogue BusinessCalendarsBinding Reference optional; modules choosing existing calendar periods
package contracts

import (
	"context"
	"errors"
	"time"
)

const ReferenceDataBinding = "reference.data"

var (
	ErrReferenceNotFound = errors.New("reference data not found")
	ErrReferenceInvalid  = errors.New("invalid reference input")
)

// ReferenceItem is a copied projection. Civil date bounds are inclusive;
// empty bounds mean unbounded. Consumers persist stable codes, never labels.
type ReferenceItem struct {
	Code, ParentCode     string
	Labels               map[string]string
	Position             int
	ActiveFrom, ActiveTo string
}

// ReferenceData reads platform:<key> or tenant:<key> in the trusted tenant
// context. Items/Valid use the UTC civil date of at, include both date bounds,
// and exclude deprecated codes. Label resolves expired/deprecated codes with
// exact locale, base language, English, then French fallback. Unknown lists or
// labels return ErrReferenceNotFound; Valid returns false for unknown codes.
// Invalid identifiers return ErrReferenceInvalid. Consumers enforce their own
// user-facing permissions and treat this capability as optional.
type ReferenceData interface {
	Items(context.Context, string, time.Time) ([]ReferenceItem, error)
	Label(context.Context, string, string, string) (string, error)
	Valid(context.Context, string, string, time.Time) (bool, error)
}

// ReferenceListInfo names a list for a picker. Key is the reference
// ReferenceData reads ("platform:<key>" or "tenant:<key>"); Labels are its
// names per locale.
type ReferenceListInfo struct {
	Key    string
	Labels map[string]string
}

// ReferenceListCatalogue is optional on the ReferenceDataBinding service
// (consumers type-assert): Lists returns the platform and tenant lists
// visible in the trusted tenant context, platform lists first, each by key.
type ReferenceListCatalogue interface {
	Lists(ctx context.Context) ([]ReferenceListInfo, error)
}

const BusinessCalendarsBinding = "reference.calendars"

// CalendarInfo names a calendar for a picker; ID is what BusinessCalendars
// methods take.
type CalendarInfo struct {
	ID   string
	Name string
}

// BusinessCalendarCatalogue is optional on the BusinessCalendarsBinding
// service (consumers type-assert): Calendars returns the tenant's calendars
// by name. It requires a trusted tenant scope (ErrReferenceInvalid without).
type BusinessCalendarCatalogue interface {
	Calendars(ctx context.Context) ([]CalendarInfo, error)
}

// BusinessPeriodCatalogue is an optional read-only extension on the existing
// BusinessCalendarsBinding implementation. Periods returns a complete, stable
// copy of the configured tenant calendar's periods (open and closed), ordered
// by start date then ID. An empty calendarID selects the configured default;
// unknown explicit IDs or a missing default return ErrReferenceNotFound.
// A trusted tenant scope is mandatory. Consumers must validate saved period
// IDs against these records; no dates or period IDs are inferred.
type BusinessPeriodCatalogue interface {
	Periods(ctx context.Context, calendarID string) ([]BusinessPeriod, error)
}

// BusinessPeriod is a retained reporting period with inclusive civil bounds.
// Open/closed is descriptive and never changes the working-day calculation.
type BusinessPeriod struct {
	ID, Name, StartDate, EndDate, Status string
}

// BusinessCalendars is an optional tenant-scoped capability. Consumers enforce
// their own operation's authorization. Dates are canonical YYYY-MM-DD, years
// 0001..9999, and never instants or local time zones. An empty calendar ID
// selects the configured tenant default; an unknown explicit ID never falls
// back. ForUnit prefers an exact unit assignment and then the default.
//
// Full days have capacity 1 and half days 0.5; the strongest overlapping
// restriction wins. AddWorkingDays accepts signed multiples of 0.5, excludes
// the start, and returns the earliest date reaching the requested capacity.
// Zero returns the validated start. WorkingDaysBetween is signed [start,end);
// it is deliberately not the inverse of AddWorkingDays. Walks are limited to
// 36,600 civil days and honor context cancellation. Annual February 29
// holidays recur only in leap years, from the rule's first date onward.
//
// Missing calendars/defaults/periods return ErrReferenceNotFound. Invalid
// identifiers/dates/ranges/amounts return ErrReferenceInvalid. Concurrent
// revision changes can return a retryable store error; no mixed snapshot is
// returned. No default calendar is seeded and no unit hierarchy is inferred.
type BusinessCalendars interface {
	ForUnit(ctx context.Context, unitID string) (string, error)
	IsWorkingDay(ctx context.Context, calendarID, date string) (bool, error)
	AddWorkingDays(ctx context.Context, calendarID, date string, days float64) (string, error)
	WorkingDaysBetween(ctx context.Context, calendarID, start, end string) (float64, error)
	PeriodAt(ctx context.Context, calendarID, date string) (BusinessPeriod, error)
}
