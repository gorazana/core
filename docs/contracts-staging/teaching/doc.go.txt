// Package teaching defines the framework-free ports offered by teaching modules.
//
// Contract  Binding key  Implemented by  Used by
// CurriculumCatalogue  curriculum.catalogue        Curriculum     Cohorts, Assessment, Achievements
// CohortRosters        cohorts.roster              Cohorts        Assessment, Achievements
// MarkSink             assessment.marks            Assessment     Coursework and other mark sources (later)
// LearnerResults       assessment.results          Assessment     Achievements
//
// Every port is tenant-scoped through context.Context. The offering catalogue
// module may not be installed; consumers must handle a missing binding.
// No port carries a person's name or contact details. Identifiers refer to
// Directory people and Reference periods, not copied records.
//
// Shared in-memory fakes and adapter contract tests are in teachingtest.
//
// Dependency rule: only the Go standard library, core/blocks/... and other
// core/contracts/<area> packages may be imported. Never import Goravel,
// Gin, GORM, database/sql, net/http, the flat core/contracts package,
// runtime core or any module. Architecture tests enforce this transitively.
package teaching
