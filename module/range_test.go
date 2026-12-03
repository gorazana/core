package module_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func rangeVersion(t *testing.T, text string) module.Version {
	t.Helper()
	v, err := module.ParseVersion(text)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestRangePackageSemantics(t *testing.T) {
	for _, tc := range []struct {
		expression, version string
		want                bool
	}{
		{"1", "1.0.0", true}, {"1", "1.0.1", false},
		{"1.2", "1.2.0", true}, {"1.2", "1.2.1", false},
		{"=1.2.3", "1.2.3", true}, {"=1.2.3", "1.2.4", false},
		{">=1.2.3", "1.2.3", true}, {">=1.2.3", "1.2.2", false},
		{">1.2.3", "1.2.3", false}, {">1.2.3", "1.2.4", true},
		{"<=1.2.3", "1.2.3", true}, {"<=1.2.3", "1.2.4", false},
		{"<1.2.3", "1.2.3", false}, {"<1.2.3", "1.2.2", true},
		{"^1.2.3", "1.2.2", false}, {"^1.2.3", "1.2.3", true},
		{"^1.2.3", "1.9.9", true}, {"^1.2.3", "2.0.0", false},
		{"^0.8.0", "0.7.9", false}, {"^0.8.0", "0.8.9", true}, {"^0.8.0", "0.9.0", false},
		{"^0.0.3", "0.0.2", false}, {"^0.0.3", "0.0.3", true}, {"^0.0.3", "0.0.4", false},
		{"^0", "0.0.0", true}, {"^0", "0.9.9", true}, {"^0", "1.0.0", false},
		{"^0.0", "0.0.9", true}, {"^0.0", "0.1.0", false},
		{"^0.0.0", "0.0.0", true}, {"^0.0.0", "0.0.1", false},
		{"~1", "1.0.0", true}, {"~1", "1.9.9", true}, {"~1", "2.0.0", false},
		{"~1.2", "1.2.9", true}, {"~1.2", "1.3.0", false},
		{"~1.2.3", "1.2.2", false}, {"~1.2.3", "1.2.9", true},
		{">=1.2 <2", "1.2.0", true}, {">=1.2 <2", "2.0.0", false},
		{">=1.2 <2 || =3", "3.0.0", true}, {">=1.2 <2 || =3", "2.5.0", false},
		{"\t>=v1.2.0+build.02\r\n<2 || =3\t", "1.8.0", true},
		{">=1.2.3", "1.3.0-rc.1", false},
		{"^1.2.3-rc.1", "1.2.3-rc.2", true}, {"^1.2.3-rc.1", "1.2.4-rc.1", false},
		{"^1.2.3-rc.1", "1.2.3", true}, {"^1.2.3-rc.1", "1.3.0", true},
		{">=1.2.3-alpha.2 <1.2.3", "1.2.3-alpha.10", true},
		{">=1.2.3-alpha.10 <1.2.3", "1.2.3-alpha.2", false},
		{">1.2.3-rc.2 <1.2.3", "1.2.3-rc.1", false},
		{">=1 || =2.0.0-rc.1", "1.5.0-rc.1", false},
		{">=1 || =2.0.0-rc.1", "2.0.0-rc.1", true},
		{"=v1.2.3-rc.1+build.02", "1.2.3-rc.1", true},
	} {
		t.Run(tc.expression+"/"+tc.version, func(t *testing.T) {
			r, err := module.ParseRange(tc.expression)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Allows(rangeVersion(t, tc.version)); got != tc.want {
				t.Fatalf("Allows(%s) = %v, want %v", tc.version, got, tc.want)
			}
			if r.String() != tc.expression {
				t.Fatalf("range text changed: %q", r.String())
			}
		})
	}
}

func TestRangeAPISemantics(t *testing.T) {
	for _, tc := range []struct {
		expression   string
		major, minor int
		want         bool
	}{
		{"^1", 1, 0, true}, {"^1", 1, 9, true}, {"^1", 2, 0, false},
		{">=1.2 <2", 1, 2, true}, {">=1.2 <2", 1, 1, false},
		{"~1.2", 1, 2, true}, {"~1.2", 1, 3, false},
		{"=1.2", 1, 2, true}, {">1.2", 1, 2, false},
		{"^1 || >=2.3 <3", 2, 3, true}, {"^1 || >=2.3 <3", 2, 2, false},
		{"^0.1", 0, 1, true}, {"^0.1", 0, 9, true}, {"^0.1", 0, 0, false}, {"^0.1", 1, 0, false},
		{"^0.0", 0, 9, true}, {"^0.0.0", 0, 9, true},
		{"~1", 1, 9, true}, {"~1", 2, 0, false},
		{"1", 1, 0, true}, {"1.2.0", 1, 2, true}, {"1.2.1", 1, 2, false},
		{"<1.2.1", 1, 2, true}, {"^1.2.1", 1, 2, false}, {"^1.2.1", 1, 3, true},
		{"^0.0.3", 0, 0, false}, {"^0.0.3", 0, 1, true},
		{"^1.2.0-rc.1", 1, 2, true}, {"=1.2.0-rc.1", 1, 2, false},
		{"<1", -1, 0, false}, {">=0", 1, -1, false},
	} {
		t.Run(tc.expression+"/"+strconv.Itoa(tc.major)+"."+strconv.Itoa(tc.minor), func(t *testing.T) {
			r, err := module.ParseRange(tc.expression)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.AllowsAPI(manifest.APIVersion{Major: tc.major, Minor: tc.minor}); got != tc.want {
				t.Fatalf("AllowsAPI(%d.%d) = %v, want %v", tc.major, tc.minor, got, tc.want)
			}
		})
	}
}

// These are every range case from internal/corecompat/range_test.go. R12 changes
// only the empty-range/(devel) case: schema 2 requires a nonempty range.
func TestRangePreservesCoreCompatibilityCases(t *testing.T) {
	for _, tc := range []struct {
		expression, version string
		want                bool
	}{
		{"", "(devel)", false}, {"^0.6", "v0.6.0", true}, {"^0.6", "0.7.0", false},
		{"^0.6", "0.6.1-rc.1", false}, {"^0.6.1-rc.1", "v0.6.1-rc.2", true},
		{"^0.6.1-rc.1", "v0.6.2-rc.1", false}, {"^0.0.1", "v0.0.2", false},
		{"^2", "2.9.1", true}, {"~1.2", "1.3.0", false},
		{">=0.6.0 <0.7.0 || =2", "v2.0.0", true}, {"1.2.3", "1.2.3+build", true},
		{"~broken", "v1", false}, {"^1 ||", "v1", false},
	} {
		t.Run(tc.expression+"/"+tc.version, func(t *testing.T) {
			r, err := module.ParseRange(tc.expression)
			got := false
			if err == nil {
				text, _, _ := strings.Cut(strings.TrimPrefix(tc.version, "v"), "+")
				got = r.Allows(rangeVersion(t, text))
			}
			if got != tc.want {
				t.Fatalf("range compatibility = %v, want %v (%v)", got, tc.want, err)
			}
		})
	}
}

func TestRangeZeroValueAndInvalidVersionsFailClosed(t *testing.T) {
	var zero module.Range
	if zero.String() != "" || zero.Allows(module.Version{}) || zero.AllowsAPI(manifest.APIVersion{}) {
		t.Fatal("zero range allows a version")
	}
	r, err := module.ParseRange(">=0")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []module.Version{{Major: -1}, {Minor: -1}, {Patch: -1}, {Pre: "01"}, {Pre: "rc..1"}} {
		if r.Allows(v) {
			t.Fatalf("invalid semantic version allowed: %#v", v)
		}
	}
}

func TestRangeBoundsDoNotOverflow(t *testing.T) {
	large := strings.Repeat("9", 80)
	maximum := int(^uint(0) >> 1)
	for _, tc := range []struct {
		expression string
		version    module.Version
		want       bool
	}{
		{"<" + large, module.Version{Major: maximum}, true},
		{">=" + large, module.Version{Major: maximum}, false},
		{"<1." + large, module.Version{Major: 1, Minor: maximum}, true},
		{">1." + large, module.Version{Major: 2}, true},
		{"<=1.2." + large, module.Version{Major: 1, Minor: 2, Patch: maximum}, true},
		{"^1.2." + large, module.Version{Major: 1, Minor: 3}, true},
		{"~1.2." + large, module.Version{Major: 1, Minor: 3}, false},
		{"^0.0." + large, module.Version{Minor: 1}, false},
		{"<1.2." + large + "-rc.1", module.Version{Major: 1, Minor: 2, Patch: maximum, Pre: "rc.1"}, false},
	} {
		t.Run(tc.expression+"/"+tc.version.String(), func(t *testing.T) {
			r, err := module.ParseRange(tc.expression)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Allows(tc.version); got != tc.want {
				t.Fatalf("Allows = %v, want %v", got, tc.want)
			}
		})
	}
}
