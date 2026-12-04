package archtest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMigrationEarlierCohortEvidenceCoversLaterAPIBreak(t *testing.T) {
	a, policy := migrationPolicyFixture(t)
	// The earlier PR prepares the exact rule and Breaking line, but leaves the
	// published declaration in place until this PR performs the cutover.
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n")
	base := policyReviewCommit(t, a.root, "prepare unreleased migration evidence")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Replacement() {}\n")
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	assertNoSurfaceFindings(t, a)
}

func TestMigrationCohortOnlyDeclarationsNeedNoUpgradeRule(t *testing.T) {
	for _, tc := range []struct{ name, added, changed string }{
		{"function", "func Cohort(string) {}", "func Cohort(int) {}"},
		{"removed function", "func Cohort(string) {}", ""},
		{"type and field", "type Cohort struct { Value string }", "type Cohort struct { Value int }"},
		{"new field on published type", "type Published struct { Value string; New string }", "type Published struct { Value string; New int }"},
		{"new method on published type", "type Published struct { Value string }; func(Published) New(string) {}", "type Published struct { Value string }; func(Published) New(int) {}"},
		{"generic method", "type Cohort[T any] struct{}; func(*Cohort[T]) Read(string) {}", "type Cohort[T any] struct{}; func(*Cohort[T]) Read(int) {}"},
		{"multiple generic parameters", "type Cohort[T, U any] struct{}; func(*Cohort[T, U]) Read(string) {}", "type Cohort[T, U any] struct{}; func(*Cohort[T, U]) Read(int) {}"},
		{"new interface", "type Cohort interface { Read() }", "type Cohort interface { Read(); Write() }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, policy := migrationPolicyFixture(t)
			a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\ntype Published struct { Value string }\n")
			// Publish an older shape containing Published but no cohort declaration.
			published := policyReviewCommit(t, a.root, "published declarations")
			gitFixture(t, a.root, "tag", "v0.6.4", published)
			a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n"+tc.added+"\n")
			base := policyReviewCommit(t, a.root, "introduce cohort declaration")
			t.Setenv("GORAZANA_ARCHTEST_BASE", base)
			a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n"+tc.changed+"\n")
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := os.Remove(filepath.Join(a.root, policy["upgrade_rules"].(string))); err != nil {
				t.Fatal(err)
			}
			assertNoSurfaceFindings(t, a)
		})
	}
}

func TestMigrationPublishedDeclarationsStillNeedUpgradeRules(t *testing.T) {
	for _, tc := range []struct{ name, published, changed string }{
		{"function", "func Published(string) {}", "func Published(int) {}"},
		{"field", "type Published struct { Value string }", "type Published struct { Value int }"},
		{"interface growth", "type Published interface { Read() }", "type Published interface { Read(); Write() }"},
		{"private interface growth", "type Published interface { Read() }", "type Published interface { Read(); write() }"},
		{"promoted method", "type Inner struct{}; func(Inner) Read(string) {}; type Published struct { Inner }", "type Inner struct{}; func(Inner) Read(int) {}; type Published struct { Inner }"},
		{"reachable private field", "type record struct { Value string }; func Published() record { return record{} }", "type record struct { Value int }; func Published() record { return record{} }"},
		{"generic method", "type Published[T any] struct{}; func(*Published[T]) Read(string) {}", "type Published[T any] struct{}; func(*Published[T]) Read(int) {}"},
		{"field order", "type Published struct { First string; Second int }", "type Published struct { Second int; First string }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, policy := migrationPolicyFixture(t)
			a = policyReviewReplace(t, a, a.modulePath, "package core\n"+tc.published+"\n")
			base := policyReviewCommit(t, a.root, "published declaration")
			gitFixture(t, a.root, "tag", "v0.6.4", base)
			t.Setenv("GORAZANA_ARCHTEST_BASE", base)
			a = policyReviewReplace(t, a, a.modulePath, "package core\n"+tc.changed+"\n")
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-2")
		})
	}
}

func TestMigrationUpgradeRecordRejectsTagOnAncestor(t *testing.T) {
	a, _ := migrationPolicyFixture(t)
	policyReviewCommit(t, a.root, "tagged release")
	gitFixture(t, a.root, "tag", "v0.7.0")
	policyReviewWrite(t, a.root, "README.md", "Later commit\n")
	policyReviewCommit(t, a.root, "commit after published release")
	if a.hasUpgradeRecord(surfacePolicy{Release: "v0.7.0", UpgradeRules: "internal/upgradepkg/rules/v0.7.0.json"}, "Kept: removed") {
		t.Fatal("a published release supplied new migration evidence")
	}
}

func TestMigrationMissingBreakingLineInLaterCohortPRFails(t *testing.T) {
	a, _ := migrationPolicyFixture(t)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n")
	policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n")
	base := policyReviewCommit(t, a.root, "prepare rule without Breaking line")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Replacement() {}\n")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-2")
}

func TestMigrationChangeDetectionKeepsPullRequestBase(t *testing.T) {
	a, _ := migrationPolicyFixture(t)
	// Kept existed in the release. Even a change restoring that released shape
	// remains a detected PR-base incompatibility; only evidence freshness moves.
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 2\n")
	base := policyReviewCommit(t, a.root, "earlier unreleased constant change")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-2")
}

func TestMigrationActualCandidateTagSuppliesFreshEvidence(t *testing.T) {
	for _, annotated := range []bool{false, true} {
		name := "lightweight"
		if annotated {
			name = "annotated"
		}
		t.Run(name, func(t *testing.T) {
			a, _ := migrationPolicyFixture(t)
			policyReviewCommit(t, a.root, "candidate breaking release")
			if annotated {
				gitFixture(t, a.root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "tag", "-a", "v0.7.0", "-m", "Candidate release")
			} else {
				gitFixture(t, a.root, "tag", "v0.7.0")
			}
			t.Setenv("GITHUB_REF", "refs/tags/v0.7.0")
			assertNoSurfaceFindings(t, a)
		})
	}
}

func TestMigrationCandidateTagOnAncestorRejectsFreshEvidence(t *testing.T) {
	a, _ := migrationPolicyFixture(t)
	policyReviewCommit(t, a.root, "candidate breaking release")
	gitFixture(t, a.root, "tag", "v0.7.0")
	policyReviewWrite(t, a.root, "README.md", "Later commit\n")
	policyReviewCommit(t, a.root, "commit after published release")
	t.Setenv("GITHUB_REF", "refs/tags/v0.7.0")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-2")
}
