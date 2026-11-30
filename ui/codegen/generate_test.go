package codegen

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples"
)

func TestConcreteGenerationMatchesCheckedInContracts(t *testing.T) {
	registry, err := examples.Candidate()
	if err != nil {
		t.Fatal(err)
	}
	output, err := Generate(Spec{Package: "generated", RuntimeImport: "../../../resources/js/lib/ui/contract", Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		name  string
		value []byte
	}{{"wire_gen.go", output.Go}, {"wire.ts", output.TypeScript}, {"client-manifest.json", output.Manifest}} {
		existing, err := os.ReadFile(filepath.Join("..", "examples", "generated", item.name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(existing, item.value) {
			t.Errorf("%s has drift; run go generate ./ui/examples", item.name)
		}
	}
	if bytes.Contains(output.TypeScript, []byte(" any")) || bytes.Contains(output.TypeScript, []byte("unknown")) {
		t.Fatal("generated DTOs have an untyped fallback")
	}
	if !bytes.Contains(output.TypeScript, []byte("FieldExamplePhoneFieldV1")) || !bytes.Contains(output.Go, []byte("PhoneOptions")) {
		t.Fatal("separately packaged plugin not aggregated")
	}
	if !bytes.Contains(output.TypeScript, []byte("export interface AccessMembersIndexResponse")) || !bytes.Contains(output.Go, []byte("type AccessMembersIndexResponse struct")) {
		t.Fatal("response is not a named concrete DTO")
	}
}

func TestGenerationDoesNotDependOnRegistrationOrder(t *testing.T) {
	registry, err := examples.Candidate()
	if err != nil {
		t.Fatal(err)
	}
	application := examples.Application(registry.Manifest())
	for left, right := 0, len(application.Types)-1; left < right; left, right = left+1, right-1 {
		application.Types[left], application.Types[right] = application.Types[right], application.Types[left]
	}
	for left, right := 0, len(application.Modules)-1; left < right; left, right = left+1, right-1 {
		application.Modules[left], application.Modules[right] = application.Modules[right], application.Modules[left]
	}
	reordered, err := ui.Compile(application)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Generate(Spec{Package: "wire", RuntimeImport: "./runtime", Registry: registry})
	if err != nil {
		t.Fatal(err)
	}
	b, err := Generate(Spec{Package: "wire", RuntimeImport: "./runtime", Registry: reordered})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.Go, b.Go) || !bytes.Equal(a.TypeScript, b.TypeScript) || !bytes.Equal(a.Manifest, b.Manifest) {
		t.Fatal("registration order changed generated wire contracts")
	}
}

func TestGenerationRejectsAmbiguousAndOpenTypes(t *testing.T) {
	for _, typ := range []reflect.Type{reflect.TypeFor[map[string]string](), reflect.TypeFor[any](), reflect.TypeFor[[]byte](), reflect.TypeFor[func()](), reflect.TypeFor[float32](), reflect.TypeFor[struct{ Untagged string }]()} {
		g := &generator{names: map[reflect.Type]string{}, owners: map[string]reflect.Type{}, definitions: map[string]shape{}, declarations: map[string]string{}}
		if _, _, err := g.typeOf(typ); err == nil {
			t.Errorf("accepted unsupported type %s", typ)
		}
	}
}

func TestGeneratorRejectsCollidingResponseNames(t *testing.T) {
	registry, err := examples.Candidate()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Controls", "LoginData", "PageList", "LegacyPageSchema", "Definitions", "FieldExamplePhoneFieldV1"} {
		_, err := Generate(Spec{Package: "wire", RuntimeImport: "./runtime", Registry: registry, ResponseNames: map[ui.PageID]string{"access.authentication.login": name}})
		if err == nil || !strings.Contains(err.Error(), "collision") {
			t.Errorf("%s: want useful symbol collision failure, got %v", name, err)
		}
	}
}

func TestPortableConstraintRulesAndIntegerWidths(t *testing.T) {
	for _, pattern := range []string{`\Aabc\z`, `[[:alpha:]]+`, `\p{L}+`, `(?i)abc`, `^\x{41}$`, `^\a$`, `^\-$`, `^\s$`, `^+a`, `a$?`, `^{2}a`, `a$*`} {
		if _, err := constraints(shape{Kind: "string"}, "pattern="+pattern); err == nil {
			t.Errorf("accepted nonportable regex %s", pattern)
		}
	}
	g := &generator{}
	_, s, err := g.underlying(reflect.TypeFor[uint8]())
	if err != nil {
		t.Fatal(err)
	}
	if s.Minimum == nil || *s.Minimum != 0 || s.Maximum == nil || *s.Maximum != 255 {
		t.Fatal("uint8 bounds differ from Go")
	}
	_, s, err = g.underlying(reflect.TypeFor[int16]())
	if err != nil {
		t.Fatal(err)
	}
	if s.Minimum == nil || *s.Minimum != -32768 || s.Maximum == nil || *s.Maximum != 32767 {
		t.Fatal("int16 bounds differ from Go")
	}
}
