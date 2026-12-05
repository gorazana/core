package archtest

import "testing"

func TestSettingsBoundaryAllowsApprovedPayloads(t *testing.T) {
	for _, payload := range []string{"any", "interface{}"} {
		t.Run(payload, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"contracts/settings/value.go": `package settings
type Definition struct { Default any; Validate func(value ` + payload + `) error }
type Value struct { JSON []byte; Level string; Secret bool }
func (v Value) Decode(into ` + payload + `) error { return nil }
func Length(min, max int) func(value ` + payload + `) error { return nil }
`}, true)
			a.checkPorts()
			assertExtensionBoundaryFindings(t, a)
		})
	}
}

func TestSettingsBoundaryRejectsOtherUntypedShapes(t *testing.T) {
	cases := []struct {
		name, declaration, symbol string
	}{
		{"extra field", `type Definition struct { Validate func(any) error; Extra any }`, "Definition"},
		{"grouped field", `type Definition struct { Validate, Extra func(any) error }`, "Definition"},
		{"other field", `type Definition struct { Check func(any) error }`, "Definition"},
		{"other struct", `type Other struct { Validate func(any) error }`, "Other"},
		{"generic definition", `type Definition[T any] struct { Validate func(any) error }`, "Definition"},
		{"alias definition", `type Definition = struct { Validate func(any) error }`, "Definition"},
		{"named callback", `type Validator func(any) error; type Definition struct { Validate Validator }`, "Definition"},
		{"validate variadic", `type Definition struct { Validate func(...any) error }`, "Definition"},
		{"validate extra argument", `type Definition struct { Validate func(string, any) error }`, "Definition"},
		{"validate collection", `type Definition struct { Validate func([]any) error }`, "Definition"},
		{"validate no result", `type Definition struct { Validate func(any) }`, "Definition"},
		{"validate extra result", `type Definition struct { Validate func(any) (bool, error) }`, "Definition"},
		{"validate erased result", `type Definition struct { Validate func(any) any }`, "Definition"},
		{"validate named error", `type Failure interface{ Error() string }; type Definition struct { Validate func(any) Failure }`, "Definition"},
		{"validate shadowed any", `type any map[string]interface{}; type Definition struct { Validate func(any) error }`, "Definition"},
		{"validate shadowed error", `type error interface{ Extra(any) }; type Definition struct { Validate func(any) error }`, "Definition"},
		{"pointer receiver", `type Value struct{}; func (*Value) Decode(any) error { return nil }`, "*Value.Decode"},
		{"other receiver", `type Other struct{}; func (Other) Decode(any) error { return nil }`, "Other.Decode"},
		{"generic receiver", `type Value[T any] struct{}; func (Value[T]) Decode(any) error { return nil }`, "Value[T].Decode"},
		{"nonstruct receiver", `type Value string; func (Value) Decode(any) error { return nil }`, "Value.Decode"},
		{"other method", `type Value struct{}; func (Value) Read(any) error { return nil }`, "Value.Read"},
		{"free function", `func Decode(any) error { return nil }`, "Decode"},
		{"decode variadic", `type Value struct{}; func (Value) Decode(...any) error { return nil }`, "Value.Decode"},
		{"decode extra argument", `type Value struct{}; func (Value) Decode(string, any) error { return nil }`, "Value.Decode"},
		{"decode collection", `type Value struct{}; func (Value) Decode([]any) error { return nil }`, "Value.Decode"},
		{"decode no result", `type Value struct{}; func (Value) Decode(any) {}`, "Value.Decode"},
		{"decode extra result", `type Value struct{}; func (Value) Decode(any) (bool, error) { return false, nil }`, "Value.Decode"},
		{"decode erased result", `type Value struct{}; func (Value) Decode(any) any { return nil }`, "Value.Decode"},
		{"decode named error", `type Failure interface{ Error() string }; type Value struct{}; func (Value) Decode(any) Failure { return nil }`, "Value.Decode"},
		{"decode shadowed any", `type any map[string]interface{}; type Value struct{}; func (Value) Decode(any) error { return nil }`, "Value.Decode"},
		{"decode shadowed error", `type error interface{ Extra(any) }; type Value struct{}; func (Value) Decode(any) error { return nil }`, "Value.Decode"},
		{"length method", `type Bounds struct{}; func (Bounds) Length(int, int) func(any) error { return nil }`, "Bounds.Length"},
		{"length generic", `func Length[T any](int, int) func(any) error { return nil }`, "Length"},
		{"length missing argument", `func Length(int) func(any) error { return nil }`, "Length"},
		{"length extra argument", `func Length(int, int, int) func(any) error { return nil }`, "Length"},
		{"length wrong argument", `func Length(int64, int) func(any) error { return nil }`, "Length"},
		{"length named argument", `type Bound int; func Length(Bound, Bound) func(any) error { return nil }`, "Length"},
		{"length variadic", `func Length(...int) func(any) error { return nil }`, "Length"},
		{"length named callback", `type Validator func(any) error; func Length(int, int) Validator { return nil }`, "Length"},
		{"length variadic callback", `func Length(int, int) func(...any) error { return nil }`, "Length"},
		{"length callback collection", `func Length(int, int) func([]any) error { return nil }`, "Length"},
		{"length extra result", `func Length(int, int) (func(any) error, error) { return nil, nil }`, "Length"},
		{"length named error", `type Failure interface { Error() string }; func Length(int, int) func(any) Failure { return nil }`, "Length"},
		{"length shadowed any", `type any map[string]interface{}; func Length(int, int) func(any) error { return nil }`, "Length"},
		{"length shadowed error", `type error interface { Extra(any) }; func Length(int, int) func(any) error { return nil }`, "Length"},
		{"length wrong name", `func Bounds(int, int) func(any) error { return nil }`, "Bounds"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"contracts/settings/value.go": "package settings\n" + tc.declaration}, true)
			a.checkPorts()
			assertExtensionBoundaryFindings(t, a, tc.symbol)
		})
	}
}

func TestSettingsBoundaryRequiresCanonicalPackage(t *testing.T) {
	const declarations = `package settings
type Definition struct { Validate func(any) error }
type Value struct{}
func (Value) Decode(any) error { return nil }
func Length(int, int) func(any) error { return nil }
`
	for _, dir := range []string{"contracts/other", "contracts/settings/nested", "kernel/settings"} {
		t.Run(dir, func(t *testing.T) {
			a := parseFixture(t, map[string]string{dir + "/value.go": declarations}, true)
			a.checkPorts()
			assertExtensionBoundaryFindings(t, a, "Definition", "Value.Decode", "Length")
		})
	}
}

func TestSettingsBoundaryPreservesPayloadRecursion(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"contracts/settings/value.go": `package settings
type Definition struct { Validate func(any) error }
type Value struct { Extra any }
func (Value) Decode(any) error { return nil }
`,
		"contracts/other/value.go": `package other
import "github.com/gorazana/core/contracts/settings"
type Wrapper struct { Definition settings.Definition }
func Read() settings.Definition { return settings.Definition{} }
type Port interface { Read() settings.Definition }
`,
	}, true)
	a.checkPorts()
	assertExtensionBoundaryFindings(t, a, "Wrapper", "Read", "Port", "Value")
}
