package manifest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestModuleKeyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		key   string
		valid bool
	}{
		{"a", false}, {"ab", true}, {strings.Repeat("a", 32), true}, {strings.Repeat("a", 33), false},
		{"core", false}, {"sample_2", true}, {"Sample", false}, {"2sample", false},
		{"sample-key", false}, {"sample.key", false}, {"sample/other", false}, {" sample", false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			input := changed(t, `"key": "sample"`, `"key": "`+tc.key+`"`)
			_, err := manifest.Decode(strings.NewReader(input))
			if (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
}

func TestCapabilityMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, old, replacement string
		valid                  bool
	}{
		{"consumer owner", `"consumer.reader"`, `"security.permissions"`, true},
		{"optional companion", `"consumer.reader"`, `"security.permissions.batch"`, true},
		{"snake case", `"consumer.reader"`, `"other_owner.record_reader"`, true},
		{"no namespace", `"consumer.reader"`, `"reader"`, false},
		{"empty segment", `"consumer.reader"`, `"consumer..reader"`, false},
		{"uppercase namespace", `"consumer.reader"`, `"Consumer.reader"`, false},
		{"hyphenated name", `"consumer.reader"`, `"consumer.record-reader"`, false},
		{"capability version", `"version": "1.2"`, `"version": "0.0"`, true},
		{"capability leading zero", `"version": "1.2"`, `"version": "01.2"`, false},
		{"capability missing minor", `"version": "1.2"`, `"version": "1"`, false},
		{"capability patch", `"version": "1.2"`, `"version": "1.2.3"`, false},
		{"capability prefix", `"version": "1.2"`, `"version": "v1.2"`, false},
		{"capability prerelease", `"version": "1.2"`, `"version": "1.2-beta"`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := manifest.Decode(strings.NewReader(changed(t, tc.old, tc.replacement)))
			if (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
}

func TestPackageVersionAndRanges(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"0.0.0", true}, {"1.2.3-rc.1", true}, {"1.2.3-rc.1+build.02", false}, {"1.2.3+001", false},
		{"1", false}, {"1.2", false}, {"v1.2.3", false}, {"01.2.3", false},
		{"1.2.3-01", false}, {"1.2.3-", false}, {"1.2.3+", false},
	} {
		t.Run("version/"+tc.value, func(t *testing.T) {
			literal, _ := json.Marshal(tc.value)
			_, err := manifest.Decode(strings.NewReader(changed(t, `"version": "1.2.3"`, `"version": `+string(literal))))
			if (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"^1", true}, {"~1.2", true}, {">=1.2 <2", true}, {"^0.7 || ^0.8", true},
		{"1.2.3-rc.1+build", true}, {"=v1.2.3", true}, {">1 <=2", true},
		{"", false}, {"latest", false}, {"*", false}, {"^", false}, {"1 ||", false},
		{"|| 1", false}, {"1 | 2", false}, {"1.2.3.4", false}, {"^01", false},
		{"1.2-rc", false}, {">= 1", false}, {"1,2", false},
	} {
		t.Run("range/"+tc.value, func(t *testing.T) {
			literal, _ := json.Marshal(tc.value)
			for _, old := range []string{`"core": "^0.7"`, `"range": "^1"`} {
				prefix, _, _ := strings.Cut(old, ":")
				_, err := manifest.Decode(strings.NewReader(changed(t, old, prefix+": "+string(literal))))
				if (err == nil) != tc.valid {
					t.Fatalf("%s valid = %t, error = %v", prefix, tc.valid, err)
				}
			}
		})
	}
}

func TestDuplicateDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement, path string }{
		{"provides", `[{"capability": "consumer.reader", "version": "1.2"}]`, `[{"capability":"consumer.reader","version":"1.2"},{"capability":"consumer.reader","version":"2.0"}]`, "manifest.provides"},
		{"requires", `"other.lookup"`, `"security.permissions"`, "manifest.requires"},
		{"conflicts", `[{"capability": "other.reader"}]`, `[{"capability":"other.reader"},{"capability":"other.reader"}]`, "manifest.conflicts"},
		{"environment", `[{"name": "SAMPLE_MODE", "default": false, "secret": false}]`, `[{"name":"SAMPLE_MODE","default":false},{"name":"SAMPLE_MODE","default":true}]`, "manifest.env"},
		{"scoped tables", `["sample_rows"]`, `["sample_rows","sample_rows"]`, "manifest.storage.scoped"},
		{"licences", `["resources/LICENSE"]`, `["resources/LICENSE","resources/LICENSE"]`, "manifest.licences"},
		{"sync patterns", `["sample.item.*"]`, `["sample.item.*","sample.item.*"]`, "manifest.sync.events"},
		{"kit types", `["react.custom"]`, `["react.custom","react.custom"]`, "manifest.ui.special"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := manifest.Decode(strings.NewReader(changed(t, tc.old, tc.replacement)))
			if err == nil || !strings.Contains(err.Error(), tc.path) {
				t.Fatalf("expected duplicate at %s, got %v", tc.path, err)
			}
		})
	}
}

func TestLicencePathsRemainRelative(t *testing.T) {
	for _, path := range []string{"../LICENSE", "/LICENSE", "a/../../LICENSE", "C:/LICENSE", `a\LICENSE`, "https://example.test/LICENSE", ".", "..", "a/./LICENSE", "a//LICENSE", "a/", "a/\x00LICENSE", "a/\u0085LICENSE"} {
		t.Run(path, func(t *testing.T) {
			literal, _ := json.Marshal(path)
			if _, err := manifest.Decode(strings.NewReader(changed(t, `"resources/LICENSE"`, string(literal)))); err == nil {
				t.Fatal("unsafe licence path accepted")
			}
		})
	}
	decode(t, changed(t, `"resources/LICENSE"`, `"nonexistent/THIRD-PARTY.txt"`))
}

func TestStaticDefaultsDoNotReadEnvironment(t *testing.T) {
	t.Setenv("SAMPLE_MODE", "deployment-specific")
	m := decode(t, sampleManifest)
	if len(m.Env) != 1 || string(m.Env[0].Default) != "false" {
		t.Fatalf("deployment environment affected static metadata: %#v", m.Env)
	}
}

func TestValidateReportsInvalidConstructedDefaults(t *testing.T) {
	for _, raw := range []string{`{}`, `[]`, `false true`, `{`, ``} {
		t.Run(raw, func(t *testing.T) {
			m := decode(t, sampleManifest)
			m.Env[0].Default = json.RawMessage(raw)
			m.Key = "x"
			err := manifest.Validate(m)
			if err == nil || !strings.Contains(err.Error(), "manifest.key") || !strings.Contains(err.Error(), "manifest.env[0].default") {
				t.Fatalf("independent malformed default was not reported: %v", err)
			}
		})
	}
}
