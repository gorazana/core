// calendar.go: read-only overlays on the calendar, implemented by Calendar.
//
// Contract          Binding key               Implemented by  Used by
// CalendarOverlays  CalendarOverlaysBinding   Calendar        modules that show their dates (due dates, leave…) on calendars
// CalendarAgendaSources CalendarAgendaSourcesBinding Calendar modules with read-only, untimed personal work
//
// An overlay source returns only what the viewer may see; Calendar checks
// the source's Ability before asking and never lets people edit overlay
// entries. Sources register from their provider's Boot and degrade
// gracefully when Calendar is not installed.
package contracts

import (
	"context"
	"time"
)

const CalendarOverlaysBinding = "calendar.overlays"

// CalendarOverlayEvent is one read-only entry. All-day entries use the civil
// dates StartDate and EndDate (exclusive, "2006-01-02"); timed entries use
// the StartAt and EndAt instants. Link is a same-origin path.
type CalendarOverlayEvent struct {
	ID        string
	Title     string
	AllDay    bool
	StartDate string
	EndDate   string
	StartAt   time.Time
	EndAt     time.Time
	Link      string
}

// CalendarOverlay is a source of read-only entries for a window.
type CalendarOverlay struct {
	Key     string // "<module>.<name>"
	Label   string // catalogue key or text
	Ability string // required of the viewer
	Events  func(ctx context.Context, viewer uint, from, to time.Time) ([]CalendarOverlayEvent, error)
}

// CalendarOverlays registers overlay sources.
type CalendarOverlays interface {
	Register(overlay CalendarOverlay) error
	Overlays() []CalendarOverlay
}

// CalendarAgendaSourcesBinding is an optional Calendar-owned registry for
// actionable work shown separately from timed events. It never owns mutations.
const CalendarAgendaSourcesBinding = "calendar.agenda_sources"

// CalendarAgendaQuery selects one civil-date bucket. Sources must bind opaque
// cursors to tenant, viewer, source, bucket and date, and honor ctx cancellation.
// Date is YYYY-MM-DD; Bucket is overdue, today or undated; Limit is 1..50.
type CalendarAgendaQuery struct {
	Date, Zone, Bucket, Cursor string
	Limit                      int
}

type CalendarAgendaItem struct {
	ID, Title, Href, DueDate, Kind string
}
type CalendarAgendaPage struct {
	Items      []CalendarAgendaItem
	NextCursor string
}

// CalendarAgendaSource is a viewer-filtered, read-only task projection. The
// source reauthorizes every call. HrefPrefix and ListHref are owner routes,
// e.g. /tasks; no absolute/protocol-relative/escaped paths are accepted.
// Items is trusted in-process code and MUST honor its bounded context; Calendar
// does not abandon a goroutine that could outlive the tenant operation lock.
type CalendarAgendaSource struct {
	Key, Label, Ability, HrefPrefix, ListHref string
	Items                                     func(context.Context, uint, CalendarAgendaQuery) (CalendarAgendaPage, error)
}
type CalendarAgendaSources interface {
	Register(CalendarAgendaSource) error
	Sources() []CalendarAgendaSource
}
