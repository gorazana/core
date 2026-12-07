package archtest

import "testing"

const systemFixtureImports = "import (\"context\"; \"github.com/gorazana/core/kernel/scope\")\n"

var systemConstructionCases = map[string]string{
	"literal":     "var A = scope.Actor{Kind: scope.System}",
	"with actor":  "func F(ctx context.Context) context.Context { return scope.WithActor(ctx, scope.Actor{Kind: scope.System}) }",
	"assignment":  "func F() scope.ActorKind { k := scope.System; return k }",
	"parenthesed": "func F(a *scope.Actor) { a.Kind = (scope.System) }",
}

var systemComparisonCases = map[string]string{
	"equal":     "func F(a scope.Actor) bool { return a.Kind == scope.System }",
	"not equal": "func F(a scope.Actor) bool { return (scope.System) != a.Kind }",
	"case":      "func F(a scope.Actor) bool { switch a.Kind { case scope.User, scope.System: return true }; return false }",
	"user":      "var A = scope.Actor{Kind: scope.User, ID: 1}",
}

// D-11: only internal/system constructs System in core non-test code
// (ADR-23 R59.10); comparisons and test support pass.
func TestCoreSystemActorRule(t *testing.T) {
	run := func(t *testing.T, path, pkg, body string, want bool) {
		t.Helper()
		files := map[string]string{path: "package " + pkg + "\n" + systemFixtureImports + body + "\nvar _ context.Context\n"}
		a := parseFixture(t, files, true)
		a.checkMechanisms()
		assertRuleFinding(t, a, "D-11", want)
	}
	for name, body := range systemConstructionCases {
		t.Run("constructs/"+name, func(t *testing.T) { run(t, "http/identity.go", "http", body, true) })
		t.Run("internal system/"+name, func(t *testing.T) { run(t, "internal/system/system.go", "system", body, false) })
		t.Run("testing/"+name, func(t *testing.T) { run(t, "testing/fakes/system.go", "fakes", body, false) })
		t.Run("test file/"+name, func(t *testing.T) { run(t, "http/identity_test.go", "http", body, false) })
	}
	for name, body := range systemComparisonCases {
		t.Run("compares/"+name, func(t *testing.T) { run(t, "authz/permissions.go", "authz", body, false) })
	}
}

// P-11: a package constructs System only under testing/ and never calls
// console.Artisan.
func TestPackageSystemActorRule(t *testing.T) {
	run := func(t *testing.T, path, pkg, body string, want bool) {
		t.Helper()
		a := packageRulesFixture(t, map[string]string{path: "package " + pkg + "\n" + systemFixtureImports + body + "\nvar _ context.Context\n"})
		a.checkPackage()
		if got := packageHasRule(a, "P-11"); got != want {
			t.Fatalf("P-11 present=%v, want %v; findings=%+v", got, want, a.findings)
		}
	}
	for name, body := range systemConstructionCases {
		t.Run("constructs/"+name, func(t *testing.T) { run(t, "domain/creator.go", "domain", body, true) })
		t.Run("testing/"+name, func(t *testing.T) { run(t, "testing/browsertest/seed.go", "browsertest", body, false) })
		t.Run("test file/"+name, func(t *testing.T) { run(t, "usecases/creator_test.go", "usecases", body, false) })
	}
	for name, body := range systemComparisonCases {
		t.Run("compares/"+name, func(t *testing.T) { run(t, "database/repositories/tenants.go", "repositories", body, false) })
	}
	artisan := "package console\nimport (core \"github.com/gorazana/core/console\"; \"github.com/gorazana/core/kernel/extension\")\nfunc F(s extension.Source) { _ = core.Artisan(s) }\n"
	a := packageRulesFixture(t, map[string]string{"console/run.go": artisan})
	a.checkPackage()
	if !packageHasRule(a, "P-11") {
		t.Fatalf("console.Artisan call not reported: %+v", a.findings)
	}
	a = packageRulesFixture(t, map[string]string{"console/run_test.go": artisan})
	a.checkPackage()
	if packageHasRule(a, "P-11") {
		t.Fatalf("console.Artisan in a test file reported: %+v", a.findings)
	}
}
