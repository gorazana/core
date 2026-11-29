package teachingtest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/gorazana/core/contracts/teaching"
)

func TestCurriculumFakePassesContract(t *testing.T) {
	fx := SeedCurriculum()
	fake := NewCurriculum([]teaching.CourseFact{fx.Course, fx.Alternate}, []teaching.LevelCourseFact{fx.Mapping})
	CurriculumCatalogueContract(t, context.Background(), fake, fx)
}

func TestCohortsFakePassesContract(t *testing.T) {
	fx := SeedCohorts()
	fake := NewCohorts(
		[]teaching.CohortFact{fx.Cohort, fx.Other},
		[]Membership{{CohortID: fx.Cohort.ID, PersonID: fx.MemberID, FromOn: fx.FirstDay, ToOn: fx.LastDay}},
		[]Facilitation{{CohortID: fx.Cohort.ID, PersonID: fx.Facilitator.PersonID, Role: fx.Facilitator.Role, FromOn: fx.FirstDay, ToOn: fx.LastDay}},
	)
	CohortRostersContract(t, context.Background(), fake, fx)
}

func sourceMark() teaching.MarkInput {
	return teaching.MarkInput{
		Source: "coursework", SourceRef: "submission-a:attempt-1",
		AssessmentID: "assessment-a", PersonID: "person-a",
		Score: "17.25", State: teaching.MarkStateMarked,
		Comment: "sample", MarkedBy: "person-b",
	}
}

func TestMarkSinkFakePassesContract(t *testing.T) {
	fake := NewMarks()
	mark := sourceMark()
	MarkSinkContract(t, context.Background(), fake, mark)
	if input, found, withdrawn := fake.Snapshot(mark.Source, mark.SourceRef); !found || !withdrawn || input != mark {
		t.Fatalf("withdrawn replay must keep its original entry: %+v %v %v", input, found, withdrawn)
	}
	if fake.Count() != 1 {
		t.Fatalf("replays inserted %d source records, want one", fake.Count())
	}
}

func TestMarksConcurrentSameSource(t *testing.T) {
	fake := NewMarks()
	mark := sourceMark()
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- fake.Submit(context.Background(), mark)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent exact replay: %v", err)
		}
	}
	if fake.Count() != 1 {
		t.Fatalf("concurrent inserts: %d, want one", fake.Count())
	}
}

func TestMarkInputValidate(t *testing.T) {
	base := sourceMark()
	for _, s := range []string{"0", "100", "8.75", ".5", "1."} {
		m := base
		m.Score = s
		if err := m.Validate(); err != nil {
			t.Errorf("decimal %q unexpectedly rejected: %v", s, err)
		}
	}
	for _, s := range []string{"-1", "+1", "NaN", "1e3", "2/3", "12,5", "."} {
		m := base
		m.Score = s
		if err := m.Validate(); !errors.Is(err, teaching.ErrInvalidMark) {
			t.Errorf("decimal %q unexpectedly accepted: %v", s, err)
		}
	}
	for _, state := range []string{teaching.MarkStateAbsent, teaching.MarkStateExempt} {
		m := base
		m.State, m.Score, m.Band = state, "", ""
		if err := m.Validate(); err != nil {
			t.Errorf("state %s rejected: %v", state, err)
		}
	}
	m := base
	m.Score, m.Band = "", "secure"
	if err := m.Validate(); err != nil {
		t.Fatalf("coded result rejected: %v", err)
	}
	m.Score, m.State = "19", teaching.MarkStateAbsent
	if err := m.Validate(); !errors.Is(err, teaching.ErrInvalidMark) {
		t.Fatalf("absent result with score accepted: %v", err)
	}
}

func TestResultsFakePassesContract(t *testing.T) {
	r := SeedResults()
	fake := NewResults(r)
	LearnerResultsContract(t, context.Background(), fake, r, "private-course")
}

func TestResultsFakeReturnsDefensiveCopies(t *testing.T) {
	r := SeedResults()
	r.Overall.CompetencyCounts = map[string]int{"secure": 2}
	fake := NewResults(r)
	first, err := fake.Published(context.Background(), r.PersonID, r.PeriodCode)
	if err != nil {
		t.Fatal(err)
	}
	first.Courses[0].AverageBasis = "0"
	first.Overall.CompetencyCounts["secure"] = 100
	second, _ := fake.Published(context.Background(), r.PersonID, r.PeriodCode)
	if second.Courses[0].AverageBasis != "82.5" || second.Overall.CompetencyCounts["secure"] != 2 {
		t.Fatalf("mutation escaped the result boundary: %+v", second)
	}
}
