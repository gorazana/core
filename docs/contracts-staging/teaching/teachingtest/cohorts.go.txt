package teachingtest

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/gorazana/core/contracts/teaching"
)

// Membership and Facilitation model the inclusive civil-date intervals read
// by the roster; they are fixture-only, not storage records.
type Membership struct {
	CohortID string
	PersonID string
	FromOn   time.Time
	ToOn     time.Time
}

type Facilitation struct {
	CohortID string
	PersonID string
	Role     string
	FromOn   time.Time
	ToOn     time.Time
}

// Cohorts is an in-memory dated roster. Its records never contain names.
type Cohorts struct {
	records     map[string]teaching.CohortFact
	members     []Membership
	assignments []Facilitation
}

var _ teaching.CohortRosters = (*Cohorts)(nil)

func NewCohorts(records []teaching.CohortFact, members []Membership, assignments []Facilitation) *Cohorts {
	f := &Cohorts{
		records:     make(map[string]teaching.CohortFact),
		members:     append([]Membership(nil), members...),
		assignments: append([]Facilitation(nil), assignments...),
	}
	for _, record := range records {
		f.records[record.ID] = record
	}
	return f
}

func (f *Cohorts) Cohort(_ context.Context, id string) (teaching.CohortFact, bool, error) {
	c, found := f.records[id]
	return c, found, nil
}

func active(at, from, to time.Time) bool {
	if at.IsZero() {
		return false
	}
	day := at.Format("2006-01-02")
	return (from.IsZero() || day >= from.Format("2006-01-02")) && (to.IsZero() || day <= to.Format("2006-01-02"))
}

func (f *Cohorts) Members(_ context.Context, cohortID string, at time.Time) ([]string, error) {
	var out []string
	for _, m := range f.members {
		if m.CohortID == cohortID && active(at, m.FromOn, m.ToOn) {
			out = append(out, m.PersonID)
		}
	}
	sort.Strings(out)
	return out, nil
}

func (f *Cohorts) Facilitators(_ context.Context, cohortID string, at time.Time) ([]teaching.FacilitatorFact, error) {
	var out []teaching.FacilitatorFact
	for _, a := range f.assignments {
		if a.CohortID == cohortID && active(at, a.FromOn, a.ToOn) {
			out = append(out, teaching.FacilitatorFact{PersonID: a.PersonID, Role: a.Role})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PersonID < out[j].PersonID })
	return out, nil
}

func (f *Cohorts) CohortsOf(_ context.Context, personID string, at time.Time) ([]teaching.CohortFact, error) {
	var out []teaching.CohortFact
	seen := map[string]bool{}
	for _, m := range f.members {
		if m.PersonID == personID && active(at, m.FromOn, m.ToOn) && !seen[m.CohortID] {
			if cohort, ok := f.records[m.CohortID]; ok {
				out = append(out, cohort)
				seen[m.CohortID] = true
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *Cohorts) ByCourseLevel(_ context.Context, courseID, levelCode, periodCode string) ([]teaching.CohortFact, error) {
	var out []teaching.CohortFact
	for _, record := range f.records {
		if record.CourseID == courseID && record.LevelCode == levelCode && record.PeriodCode == periodCode {
			out = append(out, record)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *Cohorts) TaughtBy(_ context.Context, personID string, at time.Time) ([]string, error) {
	seen := map[string]bool{}
	for _, a := range f.assignments {
		if a.PersonID == personID && active(at, a.FromOn, a.ToOn) {
			seen[a.CohortID] = true
		}
	}
	var out []string
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}

type CohortFixture struct {
	Cohort      teaching.CohortFact
	Other       teaching.CohortFact
	MemberID    string
	Facilitator teaching.FacilitatorFact
	FirstDay    time.Time
	LastDay     time.Time
}

func SeedCohorts() CohortFixture {
	return CohortFixture{
		Cohort:   teaching.CohortFact{ID: "cohort-a", CourseID: "course-a", LevelCode: "level-a", PeriodCode: "period-a", VersionID: "version-a", KindCode: "batch", Capacity: 20},
		Other:    teaching.CohortFact{ID: "cohort-b", CourseID: "course-b", LevelCode: "level-b", PeriodCode: "period-a", VersionID: "version-a"},
		MemberID: "person-a", Facilitator: teaching.FacilitatorFact{PersonID: "person-b", Role: "lead"},
		FirstDay: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		LastDay:  time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC),
	}
}

func CohortRostersContract(t *testing.T, ctx context.Context, port teaching.CohortRosters, fixture CohortFixture) {
	t.Helper()
	got, found, err := port.Cohort(ctx, fixture.Cohort.ID)
	if err != nil || !found || !reflect.DeepEqual(got, fixture.Cohort) {
		t.Fatalf("Cohort = %+v found %v error %v", got, found, err)
	}
	if _, found, err := port.Cohort(ctx, "unknown"); err != nil || found {
		t.Fatalf("unknown cohort: found %v error %v", found, err)
	}
	for _, day := range []time.Time{fixture.FirstDay, fixture.LastDay} {
		members, err := port.Members(ctx, fixture.Cohort.ID, day)
		if err != nil || len(members) != 1 || members[0] != fixture.MemberID {
			t.Fatalf("Members on %s = %v %v", day, members, err)
		}
		assigned, err := port.Facilitators(ctx, fixture.Cohort.ID, day)
		if err != nil || len(assigned) != 1 || assigned[0] != fixture.Facilitator {
			t.Fatalf("Facilitators on %s = %+v %v", day, assigned, err)
		}
	}
	before := fixture.FirstDay.AddDate(0, 0, -1)
	after := fixture.LastDay.AddDate(0, 0, 1)
	for _, day := range []time.Time{before, after} {
		if members, err := port.Members(ctx, fixture.Cohort.ID, day); err != nil || len(members) != 0 {
			t.Fatalf("inactive members on %s: %v %v", day, members, err)
		}
		if assigned, err := port.Facilitators(ctx, fixture.Cohort.ID, day); err != nil || len(assigned) != 0 {
			t.Fatalf("inactive assignments on %s: %+v %v", day, assigned, err)
		}
	}
	held, err := port.CohortsOf(ctx, fixture.MemberID, fixture.FirstDay)
	if err != nil || len(held) != 1 || !reflect.DeepEqual(held[0], fixture.Cohort) {
		t.Fatalf("CohortsOf = %+v %v", held, err)
	}
	byCourse, err := port.ByCourseLevel(ctx, fixture.Cohort.CourseID, fixture.Cohort.LevelCode, fixture.Cohort.PeriodCode)
	if err != nil || len(byCourse) != 1 || !reflect.DeepEqual(byCourse[0], fixture.Cohort) {
		t.Fatalf("ByCourseLevel = %+v %v", byCourse, err)
	}
	taught, err := port.TaughtBy(ctx, fixture.Facilitator.PersonID, fixture.FirstDay)
	if err != nil || len(taught) != 1 || taught[0] != fixture.Cohort.ID {
		t.Fatalf("TaughtBy = %+v %v", taught, err)
	}
}
