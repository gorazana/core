// Package teachingtest contains in-memory fakes and reusable contract tests
// for each teaching port. Real adapters call the same contract functions after
// arranging the fixture in an isolated organisation store.
//
// Contract  Binding key  Implemented by  Used by
// CurriculumCatalogueContract none         teachingtest    Curriculum adapter tests
// CohortRostersContract       none         teachingtest    Cohorts adapter tests
// MarkSinkContract            none         teachingtest    Assessment adapter tests
// LearnerResultsContract      none         teachingtest    Assessment adapter tests
//
// Dependency rule: standard library, core/blocks/... and core/contracts/<area>
// packages only. No framework, HTTP or data-access imports.
package teachingtest
