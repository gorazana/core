// participants.go: ports implemented by Participants.
//
// Contract      Binding key          Implemented by  Used by
// Participants  ParticipantsBinding  Participants    Fees (segment for schedules), Reports, other modules
//
// Read only: admission goes through the pipelines conversion
// target "participants.admit", not through this port.
package services

import (
	"context"
	"time"
)

const ParticipantsBinding = "participants.records"

// Participant statuses.
const (
	ParticipantActive    = "active"
	ParticipantWithdrawn = "withdrawn"
	ParticipantCompleted = "completed"
)

// ParticipantFact is what another module may read about a participant: no
// names (read them from Directory by PersonID).
type ParticipantFact struct {
	PersonID string
	Number   string
	Status   string
	// Level is a code from participants.levels (education: year group).
	Level string
	// Segment is the code fees schedules are keyed on; Participants derives
	// it (the education profile uses the level).
	Segment string
	// GroupID is the Directory team of the participant's group (a class).
	GroupID string
	SiteID  string
	// Programme is the code of the level's programme (participants
	// programmes list); empty when the organisation has a single, implicit
	// programme. A level belongs to exactly one programme.
	Programme string
	// Stage is the level's neutral stage, a whole number (the year of
	// study), so levels of different programmes compare; 0 when unset.
	Stage int
	// StartOn and EndOn are civil dates; a zero EndOn is open-ended. EndOn
	// is the last day served (inclusive): the participant is still active
	// on EndOn and no longer on the day after. Reads are as of the asked
	// date: within the spell a participant who has since left reads as
	// active with a zero EndOn; asked on a later day, the fact carries the
	// final status and EndOn.
	StartOn time.Time
	EndOn   time.Time
}

// ParticipantFilter narrows Active; empty fields match everything.
type ParticipantFilter struct {
	Segment string
	Level   string
	GroupID string
	SiteID  string
	// Programme matches the level's programme code; Stage (when above 0)
	// the level's stage.
	Programme string
	Stage     int
}

// Participants reads participant records in the tenant scope of ctx.
// Callers authorize their own operation (a charge run).
type Participants interface {
	// Participant is the person's record as on asOf.
	Participant(ctx context.Context, personID string, asOf time.Time) (ParticipantFact, bool, error)
	// Active lists the participants active on asOf that match the filter,
	// ordered by number.
	Active(ctx context.Context, filter ParticipantFilter, asOf time.Time) ([]ParticipantFact, error)
}

// ParticipantGroupFact is registration metadata, independent of the roster.
type ParticipantGroupFact struct {
	TeamID string
	Level  string
	SiteID string
	Status string
}

// ParticipantGroupCatalogue is an optional capability on ParticipantsBinding.
// Group reads a registration at a civil date in the organisation of ctx.
// An empty registered group is found with status active; an absent or
// unregistered group is not found. Callers authorize their own operation.
type ParticipantGroupCatalogue interface {
	Group(ctx context.Context, teamID string, asOf time.Time) (ParticipantGroupFact, bool, error)
}
