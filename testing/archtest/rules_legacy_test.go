package archtest

import "testing"

func TestNoLegacyRuleIsRegistered(t *testing.T) {
	if !validRule("D-9") {
		t.Fatal("D-9 must participate in baseline and exception validation")
	}
}

func TestNoLegacyRejectsDeprecationMarkers(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"line comment", "// Deprecated: use the final name.\nfunc Old() {}", true},
		{"block comment", "/* Deprecated: use the final name. */\nfunc Old() {}", true},
		{"ordinary documentation", "// Documents the Deprecated: annotation in input data.\nfunc Describe() {}", false},
		{"literal input data", "const Example = `// Deprecated: input fixture`", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"module/value.go": "package module\n" + tc.body}, true)
			a.checkMechanisms()
			assertRuleFinding(t, a, "D-9", tc.want)
		})
	}
}

func TestNoLegacyDeprecationBaselineCannotCoverAnotherDeclaration(t *testing.T) {
	before := parseFixture(t, map[string]string{"module/value.go": "package module\n// Deprecated: use the final name.\nfunc Old() {}"}, true)
	after := parseFixture(t, map[string]string{"module/value.go": "package module\n// Deprecated: use the final name.\nfunc NewlyAdded() {}"}, true)
	before.checkMechanisms()
	after.checkMechanisms()
	got := unbaselined(after.activeFindings(), before.activeFindings())
	if len(got) != 1 || got[0].Symbol != "NewlyAdded" {
		t.Fatalf("an accepted deprecation must not cover another declaration: %+v", got)
	}
}

func TestNoLegacyGroupedDeprecationCoversEveryDeclaration(t *testing.T) {
	a := parseFixture(t, map[string]string{"module/value.go": "package module\n// Deprecated: use the final names.\ntype ( First struct{}; Second struct{} )"}, true)
	a.checkMechanisms()
	got := a.activeFindings()
	if len(got) != 2 || got[0].Symbol != "First" || got[1].Symbol != "Second" {
		t.Fatalf("each deprecated declaration must have its own baseline identity: %+v", got)
	}
}

func TestNoLegacyRejectsAliasesToOtherCorePackages(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"import alias", "import v \"github.com/gorazana/core/kernel/value\"; type Old = v.Value", true},
		{"private alias", "import v \"github.com/gorazana/core/kernel/value\"; type old = v.Value", true},
		{"generic alias", "import v \"github.com/gorazana/core/kernel/value\"; type Old[T any] = v.Box[T]", true},
		{"dot import", "import . \"github.com/gorazana/core/kernel/value\"; type Old = Value", true},
		{"pointer alias", "import v \"github.com/gorazana/core/kernel/value\"; type Old = *v.Value", true},
		{"new named type", "import v \"github.com/gorazana/core/kernel/value\"; type Fresh v.Value", false},
		{"same-package alias", "type Fresh struct{}; type Alias = Fresh", false},
		{"external alias", "import \"time\"; type Deadline = time.Time", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := legacyRulesFixture(t, tc.body)
			a.checkMechanisms()
			assertRuleFinding(t, a, "D-9", tc.want)
		})
	}
}

func TestNoLegacyRejectsUnchangedExportedFunctionDelegation(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       bool
	}{
		{"return", "func Old(n int) int { return v.Apply(n) }", true},
		{"void", "func Old(n int) { v.Record(n) }", true},
		{"variadic", "func Old(ns ...int) int { return v.Many(ns...) }", true},
		{"generic", "func Old[T any](n T) T { return v.Echo[T](n) }", true},
		{"callee method", "func Old(n int) int { return v.Current().Apply(n) }", true},
		{"same package", "func Old(n int) int { return Final(n) }; func Final(n int) int { return n + 1 }", true},
		{"zero arguments", "func Old() v.Registry { return v.Current() }", true},
		{"changed argument", "func Apply(n int) int { return v.Apply(n + 1) }", false},
		{"extra argument", "func Apply(n int) int { return v.Pair(n, 0) }", false},
		{"dropped argument", "func Apply(n, ignored int) int { return v.Apply(n) }", false},
		{"reordered arguments", "func Apply(a, b int) int { return v.Pair(b, a) }", false},
		{"additional behavior", "func Apply(n int) int { n++; return v.Apply(n) }", false},
		{"private caller", "func apply(n int) int { return v.Apply(n) }", false},
		{"private callee", "func Apply(n int) int { return apply(n) }; func apply(n int) int { return n + 1 }", false},
		{"recursive call", "func Again(n int) int { return Again(n) }", false},
		{"function parameter", "func Apply(call func(int) int, n int) int { return call(n) }", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := legacyRulesFixture(t, "import v \"github.com/gorazana/core/kernel/value\"; "+tc.body)
			a.checkMechanisms()
			assertRuleFinding(t, a, "D-9", tc.want)
		})
	}
}

func TestNoLegacyDoesNotFlagCallsToOtherModules(t *testing.T) {
	a := parseFixture(t, map[string]string{"module/value.go": "package module\nimport \"math\"\nfunc Magnitude(value float64) float64 { return math.Abs(value) }"}, true)
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-9", false)
}

func TestNoLegacyAllowsMethodCallers(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"value_receiver", "type Provider struct{}; func (Provider) Apply(n int) int { return v.Apply(n) }"},
		{"pointer_receiver", "type Provider struct{}; func (*Provider) Apply(n int) int { return v.Apply(n) }"},
		{"provider_boot", "type Provider struct{}; func (*Provider) Boot(n int) { v.Record(n) }"},
		{"lifecycle_hook", "type Hook struct{}; func (Hook) Install(n int) { v.Record(n) }"},
		{"method_callee", "type Provider struct{}; func (Provider) Apply(n int) int { return v.Current().Apply(n) }"},
		{"generic_receiver", "type Provider[T any] struct{}; func (Provider[T]) Apply(n T) T { return v.Echo[T](n) }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := legacyRulesFixture(t, "import v \"github.com/gorazana/core/kernel/value\"; "+tc.body)
			a.checkMechanisms()
			assertRuleFinding(t, a, "D-9", false)
		})
	}
}

func legacyRulesFixture(t *testing.T, body string) *audit {
	t.Helper()
	return parseFixture(t, map[string]string{
		"module/value.go": "package module\n" + body,
		"kernel/value/value.go": `package value
type Value struct{}
type Box[T any] struct{ Item T }
func Apply(n int) int { return n + 1 }
func Record(n int) {}
func Many(ns ...int) int { return len(ns) }
func Pair(a, b int) int { return a + b }
func Echo[T any](n T) T { return n }
type Registry struct{}
func Current() Registry { return Registry{} }
func (Registry) Apply(n int) int { return n + 1 }
`,
	}, true)
}
