package teachingtest

import (
	"context"
	"reflect"
	"sort"
	"testing"

	"github.com/gorazana/core/contracts/teaching"
)

// Curriculum is an in-memory implementation with immutable input records.
type Curriculum struct {
	courses map[string]teaching.CourseFact
	mapping []teaching.LevelCourseFact
}

var _ teaching.CurriculumCatalogue = (*Curriculum)(nil)

func NewCurriculum(courses []teaching.CourseFact, mapping []teaching.LevelCourseFact) *Curriculum {
	f := &Curriculum{courses: make(map[string]teaching.CourseFact), mapping: append([]teaching.LevelCourseFact(nil), mapping...)}
	for _, course := range courses {
		f.courses[course.ID] = course
	}
	return f
}

func (f *Curriculum) Course(_ context.Context, id string) (teaching.CourseFact, bool, error) {
	c, found := f.courses[id]
	return c, found, nil
}

func (f *Curriculum) Courses(_ context.Context, filter teaching.CourseFilter) ([]teaching.CourseFact, error) {
	var out []teaching.CourseFact
	assigned := map[string]bool{}
	if filter.LevelCode != "" {
		for _, entry := range f.mapping {
			if entry.LevelCode == filter.LevelCode && (filter.VersionID == "" || entry.Course.VersionID == filter.VersionID) {
				assigned[entry.Course.ID] = true
			}
		}
	}
	for _, course := range f.courses {
		if filter.VersionID != "" && course.VersionID != filter.VersionID ||
			filter.AreaCode != "" && course.AreaCode != filter.AreaCode ||
			filter.LevelCode != "" && !assigned[course.ID] {
			continue
		}
		out = append(out, course)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (f *Curriculum) LevelCourses(_ context.Context, levelCode, versionID string) ([]teaching.LevelCourseFact, error) {
	var out []teaching.LevelCourseFact
	for _, entry := range f.mapping {
		if entry.LevelCode == levelCode && entry.Course.VersionID == versionID {
			out = append(out, entry)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Course.ID < out[j].Course.ID })
	return out, nil
}

// CurriculumFixture is the two-course, one-level published fixture used by
// the shared contract. An adapter test inserts these records in its store.
type CurriculumFixture struct {
	Course    teaching.CourseFact
	Alternate teaching.CourseFact
	Mapping   teaching.LevelCourseFact
}

func SeedCurriculum() CurriculumFixture {
	a := teaching.CourseFact{ID: "course-a", VersionID: "version-a", PeriodCode: "period-a", Code: "ALG", Title: "Algebra", AreaCode: "sciences"}
	b := teaching.CourseFact{ID: "course-b", VersionID: "version-a", PeriodCode: "period-a", Code: "ART", Title: "Art", AreaCode: "arts"}
	return CurriculumFixture{Course: a, Alternate: b, Mapping: teaching.LevelCourseFact{
		Course: a, LevelCode: "level-a", Kind: teaching.LevelCourseCore,
		Coefficient: "4", Credits: "6.5", WeeklyHours: "3",
	}}
}

func CurriculumCatalogueContract(t *testing.T, ctx context.Context, port teaching.CurriculumCatalogue, fixture CurriculumFixture) {
	t.Helper()
	got, ok, err := port.Course(ctx, fixture.Course.ID)
	if err != nil || !ok || !reflect.DeepEqual(got, fixture.Course) {
		t.Fatalf("Course: got %+v, found %v, error %v", got, ok, err)
	}
	if _, found, err := port.Course(ctx, "missing-course"); err != nil || found {
		t.Fatalf("unknown course: found %v error %v", found, err)
	}
	level, err := port.LevelCourses(ctx, fixture.Mapping.LevelCode, fixture.Course.VersionID)
	if err != nil || len(level) != 1 || !reflect.DeepEqual(level[0], fixture.Mapping) {
		t.Fatalf("LevelCourses: %+v error %v", level, err)
	}
	if other, err := port.LevelCourses(ctx, fixture.Mapping.LevelCode, "other-version"); err != nil || len(other) != 0 {
		t.Fatalf("wrong version must be empty: %+v %v", other, err)
	}
	byLevel, err := port.Courses(ctx, teaching.CourseFilter{VersionID: fixture.Course.VersionID, LevelCode: fixture.Mapping.LevelCode})
	if err != nil || len(byLevel) != 1 || !reflect.DeepEqual(byLevel[0], fixture.Course) {
		t.Fatalf("Courses by level: %+v %v", byLevel, err)
	}
	byArea, err := port.Courses(ctx, teaching.CourseFilter{VersionID: fixture.Course.VersionID, AreaCode: fixture.Alternate.AreaCode})
	if err != nil || len(byArea) != 1 || !reflect.DeepEqual(byArea[0], fixture.Alternate) {
		t.Fatalf("Courses by area: %+v %v", byArea, err)
	}
}
