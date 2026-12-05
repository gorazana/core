package manifest_test

import (
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestCheckKeyAndGroupGrammar(t *testing.T) {
	for _, tc := range []struct {
		name       string
		key, group bool
	}{
		{"", false, false}, {"a", false, true}, {"ab", true, true},
		{"sample_2", true, true}, {"api", true, true}, {"platform", false, true},
		{strings.Repeat("a", 32), true, true}, {strings.Repeat("a", 33), false, false},
		{"Sample", false, false}, {"2sample", false, false}, {"_sample", false, false},
		{"sample-key", false, false}, {"sample.key", false, false}, {"sample/other", false, false},
		{" ", false, false}, {" sample", false, false}, {"sample ", false, false},
		{"sample\n", false, false}, {"\nsample", false, false}, {"sample\t", false, false},
		{"sample\r", false, false}, {"sample\x00", false, false}, {"sample\u00a0", false, false},
		{"échantillon", false, false}, {"sa\xff", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := manifest.CheckKey(tc.name); (err == nil) != tc.key {
				t.Errorf("CheckKey(%q): want valid=%t, got %v", tc.name, tc.key, err)
			}
			if err := manifest.CheckGroup(tc.name); (err == nil) != tc.group {
				t.Errorf("CheckGroup(%q): want valid=%t, got %v", tc.name, tc.group, err)
			}
		})
	}
}

func TestNameRulesPreserveReservations(t *testing.T) {
	want := make(map[string]string)
	for reason, names := range map[string]string{
		"a repository root":           "core bootstrap config modules tests",
		"the reserved examples group": "examples",
		"a framework config root":     "app auth database http session cache queue mail logging filesystems hashing cors inertia jwt grpc telemetry ai",
		"a core name":                 "workspace security public tenant member ui target",
		"an npm scope":                "types vitejs testing_library inertiajs eslint",
		"a Go keyword":                "break default func interface select case defer go map struct chan else goto package switch const fallthrough if range type continue for import return var",
	} {
		for _, name := range strings.Fields(names) {
			want[name] = reason
		}
	}
	rules := manifest.NameRules()
	if !reflect.DeepEqual(rules.Reserved, want) || !reflect.DeepEqual(rules.KeyOnlyReserved, map[string]string{"platform": "a core name"}) {
		t.Fatalf("reserved tables changed: %#v", rules)
	}
	for name, reason := range want {
		t.Run(name, func(t *testing.T) {
			for role, check := range map[string]func(string) error{"key": manifest.CheckKey, "group": manifest.CheckGroup} {
				if err := check(name); err == nil || !strings.Contains(err.Error(), reason) {
					t.Errorf("%s %q lost reservation %q: %v", role, name, reason, err)
				}
			}
		})
	}
}

func TestNameRulesAreIndependentAndPortable(t *testing.T) {
	want := manifest.NameRules()
	rules := manifest.NameRules()
	if rules.Key != `^[a-z][a-z0-9_]{1,31}$` || rules.Group != `^[a-z][a-z0-9_]{0,31}$` {
		t.Fatalf("wrong exported grammar: %#v", rules)
	}
	for _, name := range []string{"", "a", "ab", "api", "core", "platform", "a_2", "Alpha", "alpha\n", strings.Repeat("a", 33)} {
		for _, tc := range []struct {
			pattern string
			check   func(string) error
			key     bool
		}{{rules.Key, manifest.CheckKey, true}, {rules.Group, manifest.CheckGroup, false}} {
			valid := regexp.MustCompile(tc.pattern).MatchString(name) && rules.Reserved[name] == "" && (!tc.key || rules.KeyOnlyReserved[name] == "")
			if (tc.check(name) == nil) != valid {
				t.Errorf("exported rule and check disagree for %q, key=%t", name, tc.key)
			}
		}
	}
	raw, err := json.Marshal(rules)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire) != 4 || wire["key"] == nil || wire["group"] == nil || wire["reserved"] == nil || wire["keyOnlyReserved"] == nil {
		t.Fatalf("exported names contract changed: %s", raw)
	}
	delete(rules.Reserved, "core")
	delete(rules.KeyOnlyReserved, "platform")
	rules.Reserved["api"] = "a caller's reservation"
	rules.KeyOnlyReserved["sample"] = "a caller's reservation"
	rules.Key, rules.Group = ".*", ".*"
	if !reflect.DeepEqual(manifest.NameRules(), want) || manifest.CheckKey("core") == nil || manifest.CheckKey("platform") == nil || manifest.CheckGroup("core") == nil {
		t.Fatal("caller mutation changed the naming policy")
	}
	if manifest.CheckKey("api") != nil || manifest.CheckKey("sample") != nil {
		t.Fatal("caller reservations escaped their independent copy")
	}
}
