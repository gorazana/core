// curriculum.go: ports implemented by Curriculum.
//
// Contract             Binding key                 Implemented by  Used by
// CurriculumCatalogue  CurriculumCatalogueBinding  Curriculum     Cohorts, Assessment, Achievements
package teaching

import "context"

const CurriculumCatalogueBinding = "curriculum.catalogue"

// CourseFact is an immutable course version as seen by a trusted consumer.
// VersionID identifies the curriculum version; PeriodCode is its Reference
// year period. Course IDs identify an individual version, not a mutable title.
type CourseFact struct {
	ID          string
	VersionID   string
	PeriodCode  string
	Code        string
	Title       string
	AreaCode    string
	OwnerUnitID string
}

// CourseFilter narrows Courses. Empty values mean no restriction.
// LevelCode selects courses assigned to the level within VersionID.
type CourseFilter struct {
	VersionID string
	LevelCode string
	AreaCode  string
}

// LevelCourseFact connects a course to a Reference level for one version.
// Coefficient is a positive decimal string, default "1"; Credits and
// WeeklyHours are optional nonnegative decimal strings. No float is used.
type LevelCourseFact struct {
	Course      CourseFact
	LevelCode   string
	Kind        string
	Coefficient string
	Credits     string
	WeeklyHours string
}

const (
	LevelCourseCore   = "core"
	LevelCourseOption = "option"
)

// CurriculumCatalogue reads courses and a version's published level map.
// Every method uses the organisation scope in ctx; consumers authorise reads.
// An unknown course returns found=false; empty lists are non-nil errors only
// when an actual store or access error occurs.
type CurriculumCatalogue interface {
	Course(ctx context.Context, courseID string) (CourseFact, bool, error)
	Courses(ctx context.Context, filter CourseFilter) ([]CourseFact, error)
	LevelCourses(ctx context.Context, levelCode, versionID string) ([]LevelCourseFact, error)
}

// CourseUnitCatalogue is optional at CurriculumCatalogueBinding. It returns
// only units of the exact published course version, ordered by position.
type CourseUnitFact struct {
	ID, CourseID, Title string
	Position            int
}

type CourseUnitCatalogue interface {
	Units(ctx context.Context, courseID string) ([]CourseUnitFact, error)
}
