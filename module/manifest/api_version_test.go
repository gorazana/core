package manifest_test

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestAPIVersionWireBoundaries(t *testing.T) {
	schema := compileSchema(t)
	maximum := strconv.Itoa(int(^uint(0) >> 1))
	overflow := strconv.FormatUint(uint64(^uint(0)>>1)+1, 10)
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"0.0", true}, {"1.2", true}, {maximum + "." + maximum, true},
		{"-1.2", false}, {"1.-2", false}, {"01.2", false}, {"1.02", false},
		{"1", false}, {"1.2.3", false}, {"1..2", false}, {"v1.2", false},
		{"1.2-rc", false}, {"1.2+build", false}, {"1.2\n", false},
		{"1.2 ", false}, {" 1.2", false}, {"１.２", false},
		{maximum + "0.0", false}, {"0." + maximum + "0", false},
		{overflow + ".0", false}, {"0." + overflow, false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			literal, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			input := changed(t, `"version": "1.2"`, `"version": `+string(literal))
			assertSchemaAndDecode(t, schema, input, tc.valid)
		})
	}
	for _, literal := range []string{`null`, `1.2`, `{ "Major": 1, "Minor": 2 }`, `[]`, `true`} {
		t.Run(literal, func(t *testing.T) {
			assertSchemaAndDecode(t, schema, changed(t, `"version": "1.2"`, `"version": `+literal), false)
		})
	}
}

func TestPackageVersionUsesFinalSemanticValueGrammar(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"0.0.0", true}, {"1.2.3-rc.1", true}, {"1.2.3-0", true},
		{"1.2.3-01a", true}, {"1.2.3-x-y-z.--", true},
		{"1.2.3-" + strings.Repeat("9", 100), true},
		{"v1.2.3", false}, {"1.2.3+build", false}, {"1.2.3-alpha+build", false},
		{"01.2.3", false}, {"1.02.3", false}, {"1.2.03", false},
		{"1.2.3-01", false}, {"1.2.3-alpha..1", false}, {"1.2.3-alpha_1", false},
		{"1.2.3-β", false}, {"1.2.3 ", false},
		{strconv.Itoa(int(^uint(0)>>1)) + "0.2.3", false},
		{"1." + strconv.FormatUint(uint64(^uint(0)>>1)+1, 10) + ".3", false},
		{"1.2." + strconv.FormatUint(uint64(^uint(0)>>1)+1, 10), false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			literal, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			assertSchemaAndDecode(t, schema, changed(t, `"version": "1.2.3"`, `"version": `+string(literal)), tc.valid)
		})
	}
}

func TestAPIVersionHasSemanticFieldsAndStringWire(t *testing.T) {
	m := decode(t, sampleManifest)
	want := manifest.APIVersion{Major: 1, Minor: 2}
	if m.Provides[0].Version != want {
		t.Fatalf("capability version = %#v, want %#v", m.Provides[0].Version, want)
	}
	for _, version := range []manifest.APIVersion{{}, want, {Major: 7, Minor: 12}} {
		raw, err := json.Marshal(version)
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != `"`+strconv.Itoa(version.Major)+`.`+strconv.Itoa(version.Minor)+`"` {
			t.Fatalf("API version wire shape changed: %s", raw)
		}
		var decoded manifest.APIVersion
		if err := json.Unmarshal(raw, &decoded); err != nil || decoded != version {
			t.Fatalf("API version round trip = %#v, %v", decoded, err)
		}
	}
}

func TestAPIVersionRejectsInvalidValuesWithoutChangingReceiver(t *testing.T) {
	for _, invalid := range []string{`null`, `"1"`, `"01.2"`, `"1.2.3"`, `"1.-2"`, `"1.2+build"`, `"9223372036854775808.0"`, `{ "Major": 1, "Minor": 2 }`} {
		before := manifest.APIVersion{Major: 3, Minor: 4}
		value := before
		if err := json.Unmarshal([]byte(invalid), &value); err == nil {
			t.Fatalf("invalid API version accepted: %s", invalid)
		}
		if value != before {
			t.Fatalf("failed decoding changed API version: %#v -> %#v", before, value)
		}
	}
	for _, invalid := range []manifest.APIVersion{{Major: -1}, {Minor: -1}} {
		if _, err := json.Marshal(invalid); err == nil {
			t.Fatalf("negative API version encoded: %#v", invalid)
		}
		m := decode(t, sampleManifest)
		m.Provides[0].Version = invalid
		if err := manifest.Validate(m); err == nil || !strings.Contains(err.Error(), "manifest.provides[0].version") {
			t.Fatalf("invalid semantic version validation = %v", err)
		}
	}
}
