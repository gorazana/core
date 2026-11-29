// cohorts.go: ports implemented by Cohorts.
//
// Contract       Binding key           Implemented by  Used by
// CohortRosters  CohortRostersBinding  Cohorts        Assessment, Achievements
package teaching

import (
	"context"
	"time"
)

const CohortRostersBinding = "cohorts.roster"

// CohortFact identifies one group receiving a course in a Reference period.
// Names and personal information are resolved from their owners at the edge.
type CohortFact struct {
	ID            string
	CourseID      string
	LevelCode     string
	VersionID     string
	PeriodCode    string
	KindCode      string
	SiteID        string
	SourceGroupID string
	Capacity      int
}

// FacilitatorFact is a dated assignment to deliver a cohort's course.
// Role is a neutral code (lead, co, assistant, tutor), not an access grant.
type FacilitatorFact struct {
	PersonID string
	Role     string
}

// CohortRosters reads dated membership and assignment facts. The requested
// asOf date is interpreted as an organisation-local civil date by the
// adapter; both the start and end dates of an assignment are inclusive.
// An unknown cohort returns found=false. Other lookups return empty lists.
type CohortRosters interface {
	Cohort(ctx context.Context, cohortID string) (CohortFact, bool, error)
	// Members returns active person IDs ordered by person ID; people whose
	// membership ended before asOf are never included.
	Members(ctx context.Context, cohortID string, asOf time.Time) ([]string, error)
	// Facilitators returns assignments ordered by person ID, excluding
	// every assignment ended before asOf.
	Facilitators(ctx context.Context, cohortID string, asOf time.Time) ([]FacilitatorFact, error)
	CohortsOf(ctx context.Context, personID string, asOf time.Time) ([]CohortFact, error)
	ByCourseLevel(ctx context.Context, courseID, levelCode, periodCode string) ([]CohortFact, error)
	TaughtBy(ctx context.Context, personID string, asOf time.Time) ([]string, error)
}
