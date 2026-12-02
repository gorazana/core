package archtest

import "testing"

const pointDefinitionFixture = `package extension
type Options[T any] struct{}
type Point[T any] struct{}
func Define[T any](name string, opt Options[T]) *Point[T] { return &Point[T]{} }
`

func TestOnlyCanonicalPointDefinitionsExemptMutableVariables(t *testing.T) {
	cases := []struct {
		name, source string
		want         int
	}{
		{"canonical", `import "github.com/gorazana/core/kernel/extension"
var Points = extension.Define[string]("core.points", extension.Options[string]{})`, 0},
		{"renamed import and inferred type", `import ext "github.com/gorazana/core/kernel/extension"
var Points = ext.Define("core.points", ext.Options[string]{})`, 0},
		{"dot import", `import . "github.com/gorazana/core/kernel/extension"
var Points = Define[string]("core.points", Options[string]{})`, 0},
		{"explicit point type without definition", `import ext "github.com/gorazana/core/kernel/extension"
var Points *ext.Point[string]`, 1},
		{"point literal", `import ext "github.com/gorazana/core/kernel/extension"
var Points = &ext.Point[string]{}`, 1},
		{"wrapper call", `import ext "github.com/gorazana/core/kernel/extension"
func makePoint() *ext.Point[string] { return ext.Define("core.points", ext.Options[string]{}) }
var Points = makePoint()`, 1},
		{"stored function", `import ext "github.com/gorazana/core/kernel/extension"
var define = ext.Define[string]
var Points = define("core.points", ext.Options[string]{})`, 1},
		{"former package", `import "github.com/gorazana/core/module/extension"
var Points = extension.Define[string]("core.points", extension.Options[string]{})`, 1},
		{"lookalike package", `import "example.test/other/module/extension"
var Points = extension.Define[string]("core.points", extension.Options[string]{})`, 1},
		{"mixed declaration", `import ext "github.com/gorazana/core/kernel/extension"
var Points, Mutable = ext.Define("core.points", ext.Options[string]{}), 1`, 1},
		{"embed explicit", `import "embed"
var Files embed.FS`, 0},
		{"embed inferred", `import "embed"
var Files = embed.FS{}`, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"kernel/extension/point.go": pointDefinitionFixture,
				"module/extension/point.go": pointDefinitionFixture,
				"kernel/subject/points.go":  "package subject\n" + tc.source,
			}, true)
			a.checkMechanisms()
			got := 0
			for _, finding := range a.findings {
				if finding.Rule == "D-1" && finding.Path == "kernel/subject/points.go" {
					got++
				}
			}
			if got != tc.want {
				t.Fatalf("D-1 findings = %d, want %d: %+v", got, tc.want, a.findings)
			}
		})
	}
}

func TestPointDefinitionExemptionRequiresTypeInformation(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"kernel/extension/point.go": pointDefinitionFixture,
		"kernel/subject/points.go": `package subject
import "github.com/gorazana/core/kernel/extension"
var Points = extension.Define[string]("core.points", extension.Options[string]{})`,
	}, true)
	for _, f := range a.files {
		f.pkg.TypesInfo = nil
	}
	a.checkMechanisms()
	assertRuleFinding(t, a, "D-1", true)
}
