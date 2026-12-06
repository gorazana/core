package module_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

var rangeGrammarCases = []struct {
	text  string
	valid bool
}{
	{"^1", true}, {"~1.2", true}, {">=1.2 <2", true}, {"^0.7 || ^0.8", true},
	{"1.2.3-rc.1+build", true}, {"=v1.2.3", true}, {">1 <=2", true},
	{"\t>=1\r\n<2 \t||\r\n=3 ", true}, {"1||2", true}, {"=1.2.3+001", true},
	{"1.2.3-alpha-1.0.x+build-1.02", true}, {"1.2.3-0", true}, {"1.2.3--", true},
	{strings.Repeat("9", 80) + ".2.3", true}, {"1." + strings.Repeat("9", 80), true},
	{"", false}, {" \t\r\n", false}, {"latest", false}, {"*", false}, {"^", false},
	{"1 ||", false}, {"|| 1", false}, {"1 | 2", false}, {"1 || || 2", false},
	{"1.2.3.4", false}, {"^01", false}, {"1.02", false}, {"1.2.03", false},
	{"1.2-rc", false}, {"1-rc.1", false}, {"1+build", false}, {"1.2+build", false},
	{">= 1", false}, {"^ v1", false}, {"1,2", false}, {"!=1", false}, {"==1", false},
	{"vv1", false}, {"V1", false}, {"-1", false}, {"1.2.3-01", false},
	{"1.2.3-", false}, {"1.2.3+", false}, {"1.2.3-rc..1", false}, {"1.2.3+build..1", false},
	{"1.2.3+one+two", false}, {"1.2.3-rc_1", false}, {"1.2.3+build_1", false},
	{"\v1", false}, {"1\f<2", false}, {"\u00a01", false}, {"1\u2003<2", false},
	{"1\x00", false}, {"1\xff", false}, {"１", false},
}

func rangeManifest(text string) manifest.Manifest {
	return manifest.Manifest{Schema: 2, Key: "sample", Package: "example.test/sample", Version: "1.0.0", Core: text, Title: "sample.title", Summary: "sample.summary"}
}

func TestRangeGrammarMatchesManifest(t *testing.T) {
	for _, tc := range rangeGrammarCases {
		t.Run(tc.text, func(t *testing.T) {
			metadata := rangeManifest(tc.text)
			if valid := manifest.Validate(metadata) == nil; valid != tc.valid {
				t.Fatalf("manifest fixture valid=%v want=%v", valid, tc.valid)
			}
			metadata.Core = "^1"
			metadata.Requires = []manifest.Requirement{{Capability: "sample.reader", Range: tc.text}}
			if valid := manifest.Validate(metadata) == nil; valid != tc.valid {
				t.Fatalf("requirement fixture valid=%v want=%v", valid, tc.valid)
			}
			r, err := module.ParseRange(tc.text)
			if (err == nil) != tc.valid {
				t.Fatalf("ParseRange error = %v, want valid=%v", err, tc.valid)
			}
			if err == nil {
				if r.String() != tc.text {
					t.Fatalf("input changed: %q", r.String())
				}
				return
			}
			var typed *errs.Error
			if !errors.As(err, &typed) || typed.Kind != errs.Invalid || !errs.Is(err, "core.module.invalid_range") {
				t.Fatalf("wrong range error: %T %v", err, err)
			}
			if r.String() != "" || r.Allows(module.Version{}) {
				t.Fatal("invalid range retained a partial match")
			}
		})
	}
}

func FuzzRangeMatchesManifest(f *testing.F) {
	for _, tc := range rangeGrammarCases {
		f.Add(tc.text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		valid := manifest.Validate(rangeManifest(text)) == nil
		r, err := module.ParseRange(text)
		if (err == nil) != valid {
			t.Fatalf("manifest and ParseRange disagree for %q: %v", text, err)
		}
		if err != nil {
			if !errs.Is(err, "core.module.invalid_range") {
				t.Fatalf("wrong error: %v", err)
			}
			return
		}
		if r.String() != text {
			t.Fatal("parser changed input text")
		}
		copy := r
		for _, v := range []module.Version{{}, {Major: 1, Minor: 2, Patch: 3}, {Major: 1, Minor: 2, Patch: 3, Pre: "rc.1"}} {
			first := r.Allows(v)
			if first != copy.Allows(v) || r.String() != text {
				t.Fatal("range evaluation mutated parsed state")
			}
		}
	})
}
