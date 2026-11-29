package teachingtest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/gorazana/core/contracts/teaching"
)

type resultKey struct{ personID, periodCode string }

// Results is an in-memory port containing published result projections only.
// Staged work is deliberately never exposed to a consumer.
type Results struct {
	byPeriod map[resultKey]teaching.PublishedResults
}

var _ teaching.LearnerResults = (*Results)(nil)

func NewResults(published ...teaching.PublishedResults) *Results {
	f := &Results{byPeriod: make(map[resultKey]teaching.PublishedResults)}
	for _, p := range published {
		f.byPeriod[resultKey{p.PersonID, p.PeriodCode}] = copyResults(p)
	}
	return f
}

func copyResults(r teaching.PublishedResults) teaching.PublishedResults {
	r.Courses = append([]teaching.CourseResultFact(nil), r.Courses...)
	if r.Overall.CompetencyCounts != nil {
		copied := make(map[string]int, len(r.Overall.CompetencyCounts))
		for k, v := range r.Overall.CompetencyCounts {
			copied[k] = v
		}
		r.Overall.CompetencyCounts = copied
	}
	return r
}

func (f *Results) Published(_ context.Context, personID, periodCode string) (teaching.PublishedResults, error) {
	if r, ok := f.byPeriod[resultKey{personID, periodCode}]; ok {
		return copyResults(r), nil
	}
	return teaching.PublishedResults{PersonID: personID, PeriodCode: periodCode}, nil
}

// PublishedMany preserves the caller's order and refuses an oversized
// batch without returning any partial results.
func (f *Results) PublishedMany(ctx context.Context, personIDs []string, periodCode string) ([]teaching.PublishedResults, error) {
	if len(personIDs) > teaching.MaxPublishedBatch {
		return nil, teaching.ErrPublishedBatchLimit
	}
	out := make([]teaching.PublishedResults, 0, len(personIDs))
	for _, id := range personIDs {
		result, err := f.Published(ctx, id, periodCode)
		if err != nil {
			return nil, err
		}
		out = append(out, result)
	}
	return out, nil
}

func SeedResults() teaching.PublishedResults {
	return teaching.PublishedResults{
		PersonID: "person-a", PeriodCode: "period-a",
		Courses: []teaching.CourseResultFact{{
			CourseID: "course-a", CohortID: "cohort-a", PeriodCode: "period-a",
			ScaleCode: "percent", AverageBasis: "82.5", Grade: "82.5",
			Coefficient: "4", Credits: "6.5", Passed: true,
		}},
		Overall: teaching.OverallResultFact{
			Method: teaching.OverallCoefficientAverage, AverageBasis: "82.5",
		},
	}
}

// LearnerResultsContract checks the published-only result projection.
// An adapter fixture should also create an unpublished assessment result
// with hiddenCourseID; it must never appear in Final.
func LearnerResultsContract(t *testing.T, ctx context.Context, port teaching.LearnerResults, expected teaching.PublishedResults, hiddenCourseID string) {
	t.Helper()
	got, err := port.Published(ctx, expected.PersonID, expected.PeriodCode)
	if err != nil || !reflect.DeepEqual(got, expected) {
		t.Fatalf("Final = %+v, error %v, want %+v", got, err, expected)
	}
	for _, c := range got.Courses {
		if c.CourseID == hiddenCourseID {
			t.Fatalf("unpublished course %s leaked into Final", hiddenCourseID)
		}
	}
	none, err := port.Published(ctx, "unknown-person", expected.PeriodCode)
	if err != nil || len(none.Courses) != 0 {
		t.Fatalf("unknown person has released results: %+v %v", none, err)
	}
	other, err := port.Published(ctx, expected.PersonID, "other-period")
	if err != nil || len(other.Courses) != 0 {
		t.Fatalf("results leaked between periods: %+v %v", other, err)
	}
	ids := []string{"unknown-person", expected.PersonID, expected.PersonID}
	many, err := port.PublishedMany(ctx, ids, expected.PeriodCode)
	if err != nil || len(many) != len(ids) {
		t.Fatalf("batch result length: %+v error %v", many, err)
	}
	for i, id := range ids {
		if many[i].PersonID != id || many[i].PeriodCode != expected.PeriodCode {
			t.Fatalf("batch order mismatch at %d: %+v", i, many[i])
		}
	}
	if len(many[0].Courses) != 0 || !reflect.DeepEqual(many[1], expected) || !reflect.DeepEqual(many[2], expected) {
		t.Fatalf("batch results mismatch: %+v", many)
	}
	maximum := make([]string, teaching.MaxPublishedBatch)
	for i := range maximum {
		maximum[i] = expected.PersonID
	}
	atLimit, err := port.PublishedMany(ctx, maximum, expected.PeriodCode)
	if err != nil || len(atLimit) != len(maximum) {
		t.Fatalf("at 500 IDs got %d results and error %v", len(atLimit), err)
	}
	excess, err := port.PublishedMany(ctx, append(maximum, expected.PersonID), expected.PeriodCode)
	if !errors.Is(err, teaching.ErrPublishedBatchLimit) || len(excess) != 0 {
		t.Fatalf("501 IDs must error with no data, got %d results, error %v", len(excess), err)
	}
}
