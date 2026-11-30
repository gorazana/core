package ui_test

import (
	"errors"
	"regexp"
	"testing"

	"github.com/gorazana/core/ui"
)

type nonportableHexOptions struct {
	Value string `json:"value" ui:"pattern=^\\x{41}$"`
}

func TestManifestRejectsGoOnlyPatternSyntax(t *testing.T) {
	definition := ui.DefineType(ui.TypeSpec[nonportableHexOptions]{Ref: ui.TypeRef{ID: "kit.field.hex", Version: 1}, Family: ui.FieldFamily})
	if _, err := ui.BuildManifest("fixture.kit", "1", []ui.TypeDefinition{definition.Definition()}); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("Go-only hex-brace pattern accepted for JavaScript generation: %v", err)
	}
}

type float32Options struct {
	Ratio float32 `json:"ratio"`
}
type float32Data struct {
	Rows  []member `json:"rows"`
	Ratio float32  `json:"ratio"`
}

func TestContractRejectsFloat32OptionsAndData(t *testing.T) {
	definition := ui.DefineType(ui.TypeSpec[float32Options]{Ref: ui.TypeRef{ID: "kit.field.ratio", Version: 1}, Family: ui.FieldFamily})
	if _, err := ui.BuildManifest("fixture.kit", "1", []ui.TypeDefinition{definition.Definition()}); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("float32 option accepted despite incompatible JSON number range: %v", err)
	}
	app := basicApplication(t)
	base := compileRegistry(t, app)
	page := document(t, base, "access.members.index", ui.SchemaV2).Schema().Page
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[float32Data](ui.PageSpec{Page: page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	if _, err := ui.Compile(app); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("float32 response DTO accepted despite incompatible JSON number range: %v", err)
	}
}

func TestPortablePatternAllowsSharedSyntax(t *testing.T) {
	patterns := []string{
		`^[A-Z]{2}$`,
		`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`,
		`^\d{1,3}$`, `^\D+$`, `^\w+$`, `^\W+$`,
		`^[\t\n\r\f\v]+$`, `^[a-z\-.]+$`, `^[^\n]+$`,
		`^(a|b)+$`, `^a{0,3}b?$`, `^a{2,}$`, `^a+?$`, `^\^+$`, `^\$?$`, `(^)+a`, `a($){2}`,
		`^\.\+\?\*\(\)\[\]\{\}\^\$\|\\\/$`,
		`^[\[\]\\]+$`, `^[é😀]+$`,
	}
	for _, pattern := range patterns {
		t.Run(pattern, func(t *testing.T) {
			if err := ui.ValidatePattern(pattern); err != nil {
				t.Fatal(err)
			}
			if _, err := regexp.Compile(pattern); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPortablePatternRejectsDivergentEscapesAndGrammar(t *testing.T) {
	patterns := []string{
		`^\x{41}$`, `^\x41$`, `^\a$`, `^\010$`, `^\0$`, `^\123$`,
		`^\-$`, `^\!$`, `^\s+$`, `^\S+$`, `^\bword\b$`, `^\q$`, `^\u0041$`,
		`^.$`, `^.+$`, `(?:a)`, `(?i)a`, `(?P<name>a)`, `(?=a)`,
		`^[[:alpha:]]$`, `^\p{L}$`, `^\P{L}$`, `^\Aword\z$`,
		`^a{01}$`, `^a{word}$`, `^a}$`, `^]$`, `^[]a]$`,
		`^+a`, `a$?`, `^{2}a`, `a$*`, `^?a`, `a${1,2}`,
		`^[\d-a]$`, `^[a-\d]$`, `^[a-b-c]$`, `^a\`, "^a\nb$",
	}
	for _, pattern := range patterns {
		t.Run(pattern, func(t *testing.T) {
			if err := ui.ValidatePattern(pattern); !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("nonportable pattern accepted: %v", err)
			}
		})
	}
}
