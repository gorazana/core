package archtest

import (
	"slices"
	"testing"
)

func TestExtensionBoundaryAllowsApprovedShapes(t *testing.T) {
	a := parseFixture(t, map[string]string{"kernel/extension/point.go": `package extension
type KeyRule uint8
type Options[T any] struct {
	Key func(T) string
	Keys KeyRule
	Validate func(owner string, item T) error
}
type Descriptor struct {
	Name string
	Keys KeyRule
	Key func(item any) string
	Validate func(owner string, item any) error
	Err error
}
type Registrar interface {
	Owner() string
	Contribute(point Descriptor, items []any)
}
type Contribution struct { Owner string; Item any }
type Source interface { Contributions(point string) []Contribution }
type Point[T any] struct { d Descriptor }
func Define[T any](name string, opt Options[T]) *Point[T] { return nil }
func (p *Point[T]) Name() string { return p.d.Name }
func (p *Point[T]) Descriptor() Descriptor { return p.d }
func (p *Point[T]) Add(r Registrar, items ...T) {}
func (p *Point[T]) All(s Source) []T { return nil }
func (p *Point[T]) Get(s Source, key string) (T, bool) { var zero T; return zero, false }
func (p *Point[T]) ByOwner(s Source, owner string) []T { return nil }
`}, true)
	a.checkPorts()
	assertExtensionBoundaryFindings(t, a)
}

func TestExtensionBoundaryRejectsOtherUntypedShapes(t *testing.T) {
	const point = `type Descriptor struct { Key func(any) string }; type Point[T any] struct { d Descriptor }; `
	cases := []struct {
		name        string
		declaration string
		want        string
	}{
		{"extra descriptor field", `type Descriptor struct { Key func(any) string; Extra any }`, "Descriptor"},
		{"extra contribution field", `type Contribution struct { Item any; Extra any }`, "Contribution"},
		{"grouped field", `type Descriptor struct { Key, Extra func(any) string }`, "Descriptor"},
		{"different struct", `type Other struct { Key func(any) string }`, "Other"},
		{"generic descriptor", `type Descriptor[T any] struct { Key func(any) string }`, "Descriptor"},
		{"generic contribution", `type Contribution[T any] struct { Item any }`, "Contribution"},
		{"alias descriptor", `type Descriptor = struct { Key func(any) string }`, "Descriptor"},
		{"key result", `type Descriptor struct { Key func(any) any }`, "Descriptor"},
		{"key extra result", `type Descriptor struct { Key func(any) (string, error) }`, "Descriptor"},
		{"key extra argument", `type Descriptor struct { Key func(string, any) string }`, "Descriptor"},
		{"key variadic", `type Descriptor struct { Key func(...any) string }`, "Descriptor"},
		{"key named function", `type KeyFunc func(any) string; type Descriptor struct { Key KeyFunc }`, "Descriptor"},
		{"key shadowed any", `type any map[string]interface{}; type Descriptor struct { Key func(any) string }`, "Descriptor"},
		{"validate result", `type Descriptor struct { Validate func(string, any) any }`, "Descriptor"},
		{"validate argument order", `type Descriptor struct { Validate func(any, string) error }`, "Descriptor"},
		{"validate owner type", `type Descriptor struct { Validate func(any, any) error }`, "Descriptor"},
		{"validate variadic", `type Descriptor struct { Validate func(string, ...any) error }`, "Descriptor"},
		{"validate shadowed error", `type error interface { Extra(any) }; type Descriptor struct { Validate func(string, any) error }`, "Descriptor"},
		{"item collection", `type Contribution struct { Item []any }`, "Contribution"},
		{"item callback", `type Contribution struct { Item func() any }`, "Contribution"},
		{"item named payload", `type Payload interface{}; type Contribution struct { Item Payload }`, "Contribution"},
		{"different method", point + `func (p *Point[T]) Extra() Descriptor { return p.d }`, "*Point[T].Extra"},
		{"method argument", point + `func (p *Point[T]) Descriptor(v any) Descriptor { return p.d }`, "*Point[T].Descriptor"},
		{"method extra result", point + `func (p *Point[T]) Descriptor() (Descriptor, error) { return p.d, nil }`, "*Point[T].Descriptor"},
		{"method pointer result", point + `func (p *Point[T]) Descriptor() *Descriptor { return &p.d }`, "*Point[T].Descriptor"},
		{"method erased result", point + `func (p *Point[T]) Descriptor() any { return p.d }`, "*Point[T].Descriptor"},
		{"value receiver", point + `func (p Point[T]) Descriptor() Descriptor { return p.d }`, "Point[T].Descriptor"},
		{"different receiver", point + `type Other[T any] struct {}; func (*Other[T]) Descriptor() Descriptor { return Descriptor{} }`, "*Other[T].Descriptor"},
		{"nongeneric receiver", `type Descriptor struct { Key func(any) string }; type Point struct {}; func (*Point) Descriptor() Descriptor { return Descriptor{} }`, "*Point.Descriptor"},
		{"extra receiver parameter", `type Descriptor struct { Key func(any) string }; type Point[T, U any] struct {}; func (*Point[T, U]) Descriptor() Descriptor { return Descriptor{} }`, "*Point[T, U].Descriptor"},
		{"constrained receiver", `type Descriptor struct { Key func(any) string }; type Point[T comparable] struct {}; func (*Point[T]) Descriptor() Descriptor { return Descriptor{} }`, "*Point[T].Descriptor"},
		{"descriptor map representation", `type Descriptor map[string]any; type Point[T any] struct {}; func (*Point[T]) Descriptor() Descriptor { return nil }`, "*Point[T].Descriptor"},
		{"descriptor interface representation", `type Descriptor interface{}; type Point[T any] struct {}; func (*Point[T]) Descriptor() Descriptor { return nil }`, "*Point[T].Descriptor"},
		{"package function", point + `func DescriptorFor() Descriptor { return Descriptor{} }`, "DescriptorFor"},
		{"descriptor parameter", point + `func Read(d Descriptor) {}`, "Read"},
		{"descriptor collection", point + `func Read() []Descriptor { return nil }`, "Read"},
		{"descriptor field", point + `type Value struct { Data Descriptor }`, "Value"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"kernel/extension/point.go": "package extension\n" + tc.declaration}, true)
			a.checkPorts()
			assertExtensionBoundaryFindings(t, a, tc.want)
		})
	}
}

func TestExtensionBoundaryRequiresCanonicalPackage(t *testing.T) {
	const source = `package extension
type Descriptor struct { Key func(any) string; Validate func(string, any) error }
type Contribution struct { Item any }
type Point[T any] struct { d Descriptor }
func (p *Point[T]) Descriptor() Descriptor { return p.d }
`
	for _, dir := range []string{"kernel/other", "kernel/extension/nested", "contracts/extension"} {
		t.Run(dir, func(t *testing.T) {
			a := parseFixture(t, map[string]string{dir + "/point.go": source}, true)
			a.checkPorts()
			assertExtensionBoundaryFindings(t, a, "Descriptor", "Descriptor", "Contribution", "*Point[T].Descriptor")
		})
	}
}

func TestExtensionBoundaryPreservesDescriptorRecursion(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"kernel/extension/point.go": `package extension
type Descriptor struct { Key func(any) string; Validate func(string, any) error }
type Contribution struct { Item any }
`,
		"contracts/example/port.go": `package example
import (
	"context"
	"github.com/gorazana/core/kernel/extension"
)
type Value struct { Data extension.Descriptor }
type Port interface { Read(context.Context) (extension.Descriptor, error) }
func Read() extension.Descriptor { return extension.Descriptor{} }
func Contributions() []extension.Contribution { return nil }
`,
	}, true)
	a.checkPorts()
	assertExtensionBoundaryFindings(t, a, "Value", "Port", "Read", "Contributions")
}

func assertExtensionBoundaryFindings(t *testing.T, a *audit, want ...string) {
	t.Helper()
	var got []string
	for _, finding := range a.findings {
		if finding.Rule == "C-3" {
			got = append(got, finding.Symbol)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("C-3 declarations = %v; want %v; findings: %+v", got, want, a.findings)
	}
}
