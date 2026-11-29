// results.go: ports implemented by Assessment.
//
// Contract        Binding key            Implemented by  Used by
// LearnerResults  LearnerResultsBinding  Assessment     Achievements
package teaching

import (
	"context"
	"errors"
)

const LearnerResultsBinding = "assessment.results"

// MaxPublishedBatch is the maximum number of requested IDs in one read.
const MaxPublishedBatch = 500

// ErrPublishedBatchLimit indicates a batch larger than MaxPublishedBatch.
// Callers must split their work; adapters never silently truncate requests.
var ErrPublishedBatchLimit = errors.New("teaching: published results batch exceeds 500 people")

// CourseResultFact is one published course result for one Reference period.
// AverageBasis is an exact decimal string on the common 0-100 basis; Grade
// is its label on the course's configured scale, including descriptive
// results. Coefficient, Credits and GradePoints are decimal strings (empty
// where the chosen method does not use them). No unpublished mark is exposed.
type CourseResultFact struct {
	CourseID     string
	CohortID     string
	PeriodCode   string
	ScaleCode    string
	AverageBasis string
	Grade        string
	Coefficient  string
	Credits      string
	GradePoints  string
	Passed       bool
}

// OverallResultFact holds the configured level method's result.
// AverageBasis is populated for coefficient_average or simple_average;
// GPA and credit totals for credit_gpa; CompetencyCounts for a competency
// summary. The none method has no aggregate value. Zero ranks mean hidden.
type OverallResultFact struct {
	Method           string
	AverageBasis     string
	GPA              string
	CreditsAttempted string
	CreditsEarned    string
	CompetencyCounts map[string]int
	LevelRank        int
	GroupRank        int
}

const (
	OverallCoefficientAverage = "coefficient_average"
	OverallCreditGPA          = "credit_gpa"
	OverallSimpleAverage      = "simple_average"
	OverallCompetencySummary  = "competency_summary"
	OverallNone               = "none"
)

// PublishedResults contains only released results for this person and
// Reference period. The owning module excludes all draft/unpublished work,
// regardless of whether the caller could see a markbook.
type PublishedResults struct {
	PersonID   string
	PeriodCode string
	Courses    []CourseResultFact
	Overall    OverallResultFact
}

// LearnerResults reads published period results in ctx's organisation scope.
// A period with no released results returns an empty Courses list, not
// unreleased marks. The caller must authorize its own viewer.
type LearnerResults interface {
	// Published returns released results only for the requested person and
	// Reference period, or a result with no Courses when none are released.
	Published(ctx context.Context, personID, periodCode string) (PublishedResults, error)
	// PublishedMany returns one result for each input ID, in exactly the
	// order requested, including duplicates. Each result carries that
	// person's ID and the requested period; unpublished marks never leak.
	// Calls with more than 500 IDs return ErrPublishedBatchLimit and no
	// partial results. Empty input yields an empty result set.
	PublishedMany(ctx context.Context, personIDs []string, periodCode string) ([]PublishedResults, error)
}
