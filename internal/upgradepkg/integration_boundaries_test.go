package upgradepkg

import (
	"reflect"
	"strings"
	"testing"
)

func TestIntegrationRenameBuildVariantsStayManual(t *testing.T) {
	sources := []Source{
		{"p.go", []byte(`package p
import f "github.com/goravel/framework/contracts/foundation"
type P struct{}
func (*P) Register(f.Application) {}
func (*P) Boot(f.Application) {}
`)},
		{"p_linux.go", []byte("//go:build linux\n\npackage p\nfunc (*P) EnabledWithBindings() []string { return nil }\n")},
		{"p_windows.go", []byte("//go:build windows\n\npackage p\nfunc (*P) EnabledWithBindings() []string { return nil }\n")},
	}
	after, reports := integrationTestPlan(t, sources)
	if !reflect.DeepEqual(after, sources) || len(reports) < 1 || reports[0].Advisory {
		t.Fatalf("competing build variants were guessed: %#v %#v", after, reports)
	}
}

func TestIntegrationRenameTargetCollisionsStayManual(t *testing.T) {
	for name, raw := range map[string]string{
		"dot local type": `package p
import . "github.com/gorazana/core/module"
type Integration int
var old OptionalProvider
`,
		"dot local variable": `package p
import . "github.com/gorazana/core/module"
func f() { Integration := 1; var old OptionalProvider; _, _ = Integration, old }
`,
		"embedded interface": `package p
import m "github.com/gorazana/core/module"
type Contract interface { m.OptionalProvider; Integrates() int }
func f(p Contract) { _ = p.EnabledWithBindings() }
`,
		"anonymous embedded interface": `package p
import m "github.com/gorazana/core/module"
func f(p interface { m.OptionalProvider; Integrates() int }) { _ = p.EnabledWithBindings() }
`,
		"embedded field conflict": `package p
import m "github.com/gorazana/core/module"
type P struct { m.OptionalProvider; Integrates string }
`,
	} {
		t.Run(name, func(t *testing.T) { assertIntegrationBlocked(t, raw) })
	}
}

func TestIntegrationRenameQualifiedTypeIgnoresLexicalTarget(t *testing.T) {
	sources := []Source{{"p.go", []byte(`package p
import m "github.com/gorazana/core/module"
type Integration int
func f(p m.OptionalProvider) []string { return p.EnabledWithBindings() }
`)}}
	after, reports := integrationTestPlan(t, sources)
	if !strings.Contains(string(after[0].Data), "p m.Integration") || !strings.Contains(string(after[0].Data), "type Integration int") {
		t.Fatalf("qualified target was confused with a lexical declaration:\n%s", after[0].Data)
	}
	assertIntegrationAdvisories(t, after, reports, 1)
}

func TestIntegrationRenamePackageAndShadowIdentity(t *testing.T) {
	sources := []Source{
		{"one/p.go", []byte(`package p
import f "github.com/goravel/framework/contracts/foundation"
type P struct{}
func (*P) Register(f.Application) {}
func (*P) Boot(f.Application) {}
func (*P) EnabledWithBindings() []string { return nil }
func use(p *P) { _ = p.EnabledWithBindings(); { p := struct{EnabledWithBindings func() []string}{}; _ = p.EnabledWithBindings } }
`)},
		{"two/p.go", []byte(`package p
type P struct{}
func (*P) EnabledWithBindings() []string { return nil }
func use(p *P) { _ = p.EnabledWithBindings() }
`)},
	}
	after, reports := integrationTestPlan(t, sources)
	if !strings.Contains(string(after[0].Data), "p.Integrates()") || !strings.Contains(string(after[0].Data), "_ = p.EnabledWithBindings") || !reflect.DeepEqual(after[1], sources[1]) {
		t.Fatalf("receiver identity or a local shadow was lost: %#v", after)
	}
	assertIntegrationAdvisories(t, after, reports, 1)
}

func TestIntegrationRenameProvenPromotedOwner(t *testing.T) {
	sources := []Source{{"p.go", []byte(`package p
import f "github.com/goravel/framework/contracts/foundation"
type Base struct{}
func (*Base) Register(f.Application) {}
func (*Base) Boot(f.Application) {}
func (*Base) EnabledWithBindings() []string { return nil }
type P struct {*Base}
func use(p P) { _ = p.EnabledWithBindings() }
`)}}
	after, reports := integrationTestPlan(t, sources)
	if strings.Contains(string(after[0].Data), "EnabledWithBindings") {
		t.Fatalf("proved owner or its promoted call was not renamed:\n%s", after[0].Data)
	}
	assertIntegrationAdvisories(t, after, reports, 1)
}

func TestIntegrationRenameIsAtomicAndDeterministic(t *testing.T) {
	sources := []Source{
		{"type.go", []byte("package p\nimport m \"github.com/gorazana/core/module\"\nvar contract m.OptionalProvider\n")},
		{"provider.go", []byte(`package p
import other "example.com/provider"
type P struct {other.Base}
func (*P) EnabledWithBindings() []string { return nil }
`)},
	}
	after, reports := integrationTestPlan(t, sources)
	if !reflect.DeepEqual(after, sources) || len(reports) == 0 || reports[0].Advisory {
		t.Fatalf("partial rename consumed its own evidence: %#v %#v", after, reports)
	}
	for i := 0; i < 10; i++ {
		next, nextReports := integrationTestPlan(t, sources)
		if !reflect.DeepEqual(next, after) || !reflect.DeepEqual(nextReports, reports) {
			t.Fatal("source map traversal changed edits or diagnostics")
		}
	}
}

func TestIntegrationRenameRecursiveUnrelatedSignature(t *testing.T) {
	sources := []Source{{"p.go", []byte(`package p
import f "github.com/goravel/framework/contracts/foundation"
type Recursive []Recursive
type P struct{}
func (P) Register(f.Application) {}
func (P) Boot(f.Application) {}
func (P) EnabledWithBindings() Recursive { return nil }
`)}}
	after, reports := integrationTestPlan(t, sources)
	if !reflect.DeepEqual(after, sources) || len(reports) != 0 {
		t.Fatalf("recursive unrelated signature was treated as integration: %#v", reports)
	}
}

func TestIntegrationRenameGenericSpecializationsStayManual(t *testing.T) {
	for name, raw := range map[string]string{
		"result specializes to strings": `package p
import f "github.com/goravel/framework/contracts/foundation"
type P[T ~string] struct{}
func (P[T]) Register(f.Application) {}
func (P[T]) Boot(f.Application) {}
func (P[T]) EnabledWithBindings() []T { return nil }
var _ f.ServiceProvider = P[string]{}
`,
		"provider parameter specializes to Application": `package p
import f "github.com/goravel/framework/contracts/foundation"
type P[T any] struct{}
func (P[T]) Register(T) {}
func (P[T]) Boot(T) {}
func (P[T]) EnabledWithBindings() []string { return nil }
var _ f.ServiceProvider = P[f.Application]{}
`,
	} {
		t.Run(name, func(t *testing.T) { assertIntegrationBlocked(t, raw) })
	}
}
