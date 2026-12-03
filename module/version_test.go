package module_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

func TestParseVersionRoundTripsCanonicalVersions(t *testing.T) {
	t.Parallel()
	maximum := int(^uint(0) >> 1)
	largePre := strings.Repeat("9", 80)
	for _, tt := range []struct {
		input string
		want  module.Version
	}{
		{"0.0.0", module.Version{}},
		{"1.2.3", module.Version{Major: 1, Minor: 2, Patch: 3}},
		{"1.2.3-rc.1", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "rc.1"}},
		{"1.2.3-0", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "0"}},
		{"1.2.3-01a", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "01a"}},
		{"1.2.3-x-y-z.--", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "x-y-z.--"}},
		{"1.2.3--", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "-"}},
		{"1.2.3-RC.1", module.Version{Major: 1, Minor: 2, Patch: 3, Pre: "RC.1"}},
		{"1.2.3-" + largePre, module.Version{Major: 1, Minor: 2, Patch: 3, Pre: largePre}},
		{strconv.Itoa(maximum) + "." + strconv.Itoa(maximum) + "." + strconv.Itoa(maximum), module.Version{Major: maximum, Minor: maximum, Patch: maximum}},
	} {
		t.Run(tt.input, func(t *testing.T) {
			got, err := module.ParseVersion(tt.input)
			if err != nil || got != tt.want {
				t.Fatalf("ParseVersion(%q) = %#v, %v; want %#v", tt.input, got, err, tt.want)
			}
			if text := got.String(); text != tt.input {
				t.Errorf("version.String() = %q, want %q", text, tt.input)
			}
		})
	}
}

func TestParseVersionRejectsNoncanonicalOrUnsupportedForms(t *testing.T) {
	t.Parallel()
	for _, input := range []string{
		"", "1", "1.2", "1.2.3.4", "v1.2.3", "V1.2.3",
		"1.2.3+build", "1.2.3-alpha+build", "1.2.3+", "1.2.3-alpha+",
		"01.2.3", "1.02.3", "1.2.03", "+1.2.3", "-1.2.3",
		"1.-2.3", "1.2.-3", "1.x.3", "1..3", ".2.3", "1.2.",
		"1.2.3-", "1.2.3-01", "1.2.3-alpha.01", "1.2.3-alpha..1",
		"1.2.3-.alpha", "1.2.3-alpha.", "1.2.3-alpha_1", "1.2.3-\u00e9",
		" 1.2.3", "1.2.3 ", "1.2.3\n", "1.2.3-rc 1", "\uff11.2.3",
	} {
		t.Run(input, func(t *testing.T) {
			got, err := module.ParseVersion(input)
			var failure *errs.Error
			if !errors.As(err, &failure) || failure.Kind != errs.Invalid || failure.Code != "core.module.invalid_version" {
				t.Fatalf("ParseVersion(%q) error = %T %v; want typed invalid_version", input, err, err)
			}
			if got != (module.Version{}) {
				t.Errorf("ParseVersion(%q) returned partial version %#v", input, got)
			}
		})
	}
}

func TestParseVersionRejectsComponentOverflowWithItsCause(t *testing.T) {
	t.Parallel()
	overflow := strconv.FormatUint(uint64(^uint(0)>>1)+1, 10)
	for _, input := range []string{
		overflow + ".0.0",
		"0." + overflow + ".0",
		"0.0." + overflow,
	} {
		t.Run(input, func(t *testing.T) {
			got, err := module.ParseVersion(input)
			var failure *errs.Error
			if !errors.As(err, &failure) || failure.Kind != errs.Invalid || failure.Code != "core.module.invalid_version" {
				t.Fatalf("overflow error = %T %v; want typed invalid_version", err, err)
			}
			if !errors.Is(err, strconv.ErrRange) {
				t.Errorf("overflow error = %v; want wrapped strconv.ErrRange", err)
			}
			if got != (module.Version{}) {
				t.Errorf("overflow returned partial version %#v", got)
			}
		})
	}
}

func TestVersionCompareUsesSemanticVersionPrecedence(t *testing.T) {
	t.Parallel()
	// These versions are in increasing precedence, including identifiers too
	// large for an int and the SemVer specification's prerelease ordering.
	ordered := []string{
		"0.9.9",
		"1.0.0-0", "1.0.0-1", "1.0.0-1.0",
		"1.0.0-" + strings.Repeat("9", 80),
		"1.0.0-1" + strings.Repeat("0", 80),
		"1.0.0--", "1.0.0-A", "1.0.0-Z", "1.0.0-a",
		"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta",
		"1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1",
		"1.0.0", "1.0.1-0", "1.0.1", "1.1.0", "2.0.0",
	}
	versions := make([]module.Version, len(ordered))
	for i, input := range ordered {
		var err error
		versions[i], err = module.ParseVersion(input)
		if err != nil {
			t.Fatalf("ParseVersion(%q): %v", input, err)
		}
	}
	for i, left := range versions {
		for j, right := range versions {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := left.Compare(right); got != want {
				t.Errorf("%s.Compare(%s) = %d, want %d", ordered[i], ordered[j], got, want)
			}
		}
	}
}

func TestVersionZeroValueIsTheZeroRelease(t *testing.T) {
	t.Parallel()
	var zero module.Version
	if text := zero.String(); text != "0.0.0" {
		t.Fatalf("zero version.String() = %q, want 0.0.0", text)
	}
	prerelease, err := module.ParseVersion("0.0.0-0")
	if err != nil {
		t.Fatal(err)
	}
	if got := zero.Compare(prerelease); got != 1 {
		t.Errorf("zero release.Compare(prerelease) = %d, want 1", got)
	}
}
