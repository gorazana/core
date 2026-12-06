package catalogue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/labels"
)

// sampleProfile is a synthetic profile: neutral words only.
const sampleProfile = `{
  "schema": 1, "key": "sample", "title": "Sample", "summary": "A synthetic profile.",
  "defaultVariant": "small",
  "variants": [
    {"key": "small", "title": "Small", "tenantLabel": {"one": "Team", "other": "Teams"}},
    {"key": "large", "title": "Large", "tenantLabel": {"one": "Division", "other": "Divisions"}}
  ],
  "modules": [
    {"key": "payroll", "mark": "required", "reason": "Pay runs."},
    {"key": "rosters", "mark": "optional", "reason": "Shifts.", "variants": {"large": "recommended"}}
  ],
  "labels": {
    "payroll.labels.run": {"*": {"en": "Pay run", "fr": "Paie"}, "large": {"en": "Payroll cycle"}}
  },
  "packs": [{"key": "sample.codes", "usedBy": ["payroll"]}, {"key": "sample.demo", "usedBy": [], "demo": true}]
}`

func writeSampleProfile(t *testing.T, root string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(ProfilesDirectory), "sample.json")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(sampleProfile), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestProfileResolvesVariantsLabelsAndPacks(t *testing.T) {
	root := t.TempDir()
	writeSampleProfile(t, root)
	profile, err := ReadProfile(root, "sample")
	if err != nil {
		t.Fatal(err)
	}
	if variant, err := profile.ResolveVariant(""); err != nil || variant.Key != "small" || variant.TenantLabel.One != "Team" {
		t.Fatalf("default variant = %+v, %v", variant, err)
	}
	if _, err := profile.ResolveVariant("medium"); err == nil || !strings.Contains(err.Error(), "small, large") {
		t.Fatalf("unknown variant error = %v", err)
	}
	marks := map[string]string{}
	for _, s := range profile.Suggestions("large") {
		marks[s.Key] = s.Mark
	}
	if marks["payroll"] != MarkRequired || marks["rosters"] != MarkRecommended {
		t.Fatalf("large marks = %v", marks)
	}
	if got := profile.Suggestions("")[1].Mark; got != MarkOptional {
		t.Fatalf("small rosters mark = %s", got)
	}
	if got := profile.LabelsFor("small")["payroll.labels.run"]; got != (LabelValue{En: "Pay run", Fr: "Paie"}) {
		t.Fatalf("small label = %+v", got)
	}
	if got := profile.LabelsFor("large")["payroll.labels.run"]; got.En != "Payroll cycle" {
		t.Fatalf("large label = %+v", got)
	}
	if got := strings.Join(profile.PackKeys(false), ","); got != "sample.codes" {
		t.Fatalf("packs without demo = %s", got)
	}
	if got := strings.Join(profile.PackKeys(true), ","); got != "sample.codes,sample.demo" {
		t.Fatalf("packs with demo = %s", got)
	}
	if _, err := ReadProfile(root, "other"); err == nil || !strings.Contains(err.Error(), "choose one of: sample") {
		t.Fatalf("missing profile error = %v", err)
	}
}

func TestProfileValidationRefusesBadDocuments(t *testing.T) {
	for name, edit := range map[string]func(string) string{
		"reserved Core key": func(s string) string {
			return strings.Replace(s, `"key": "payroll", "mark"`, `"key": "core", "mark"`, 1)
		},
		"unknown mark":    func(s string) string { return strings.Replace(s, `"mark": "required"`, `"mark": "must"`, 1) },
		"unknown variant": func(s string) string { return strings.Replace(s, `"variants": {"large"`, `"variants": {"huge"`, 1) },
		"default": func(s string) string {
			return strings.Replace(s, `"defaultVariant": "small"`, `"defaultVariant": "tiny"`, 1)
		},
		"label key":   func(s string) string { return strings.Replace(s, `"payroll.labels.run"`, `"payroll.run"`, 1) },
		"pack prefix": func(s string) string { return strings.Replace(s, `"sample.codes"`, `"other.codes"`, 1) },
		"removed area": func(s string) string {
			return strings.Replace(s, `"reason": "Shifts."`, `"reason": "Shifts.", "area": "hr"`, 1)
		},
		"unknown field": func(s string) string { return strings.Replace(s, `"schema": 1,`, `"schema": 1, "kits": [],`, 1) },
	} {
		if _, err := DecodeProfile(strings.NewReader(edit(sampleProfile))); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestModuleListShowsProfileSuggestionsWithState(t *testing.T) {
	root, _ := commandFixture(t)
	writeSampleProfile(t, root)
	var out bytes.Buffer
	if err := Run(t.Context(), root, []string{"module:list", "--profile", "sample", "--variant", "large", "--json"}, &out); err != nil {
		t.Fatal(err, out.String())
	}
	var got listResult
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Profile != "sample" || got.Variant != "large" || len(got.Modules) != 2 {
		t.Fatalf("listing = %+v", got)
	}
	if row := got.Modules[0]; row.Key != "payroll" || row.State != "installed" || row.Mark != MarkRequired || row.Reason != "Pay runs." {
		t.Fatalf("payroll row = %+v", row)
	}
	if row := got.Modules[1]; row.Key != "rosters" || row.State != StateUnavailable || row.Mark != MarkRecommended || row.Title != "" || row.Kind != "" || row.Version != "" {
		t.Fatalf("rosters row = %+v", row)
	}
	out.Reset()
	if err := Run(t.Context(), root, []string{"module:list", "--profile", "sample", "--installed"}, &out); err != nil {
		t.Fatal(err)
	}
	if text := out.String(); (!strings.Contains(text, "payroll\t") || !strings.Contains(text, "\trequired\tPay runs.")) || strings.Contains(text, "rosters") {
		t.Fatalf("installed profile listing:\n%s", text)
	}
	if err := Run(t.Context(), root, []string{"module:list", "--variant", "large"}, &out); err == nil {
		t.Fatal("--variant without --profile accepted")
	}
}

func TestLockRecordsAProfile(t *testing.T) {
	lock := Lock{Schema: 1, Source: LockSource{URL: "u", Ref: "r"}, ModulePath: "example.test/product", Modules: map[string]LockedModule{}, Retired: map[string]RetiredModule{},
		Profile: LockProfile{Key: "sample", Variant: "small", Labels: map[string]LabelValue{"payroll.labels.run": {En: "Pay run"}}, Packs: []string{"sample.codes"}}}
	raw, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeLock(bytes.NewReader(raw))
	if err != nil || decoded.Profile.Variant != "small" {
		t.Fatalf("round trip: %+v, %v", decoded.Profile, err)
	}
	lock.Profile.Packs = []string{"other.codes"}
	if err := lock.Validate(); err == nil {
		t.Fatal("foreign pack accepted")
	}
	lock.Profile = LockProfile{}
	raw, _ = json.Marshal(lock)
	if strings.Contains(string(raw), "profile") {
		t.Fatalf("empty profile written: %s", raw)
	}
}

// Core owns the catalogue mechanism, not a shipped starter product catalogue.
// Exercise its file readers with an explicit profile fixture; the separate
// profiles package checks Core's pinned package-installation profiles.
func TestFixtureProfilesAreValid(t *testing.T) {
	root := t.TempDir()
	writeSampleProfile(t, root)
	profiles, err := ReadProfiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(profiles) != 1 || profiles[0].Key != "sample" {
		t.Fatalf("profile guard inspected %v; want the sample fixture", profiles)
	}
	for _, profile := range profiles {
		if len(profile.Suggestions("")) == 0 {
			t.Errorf("%s suggests nothing", profile.Key)
		}
	}

	// A second invalid file must be checked, not silently omitted by discovery.
	raw := strings.NewReplacer(`"key": "sample"`, `"key": "zzbroken"`,
		`sample.codes`, `zzbroken.codes`, `sample.demo`, `zzbroken.demo`,
		`"key": "payroll", "mark"`, `"key": "core", "mark"`).Replace(sampleProfile)
	file := filepath.Join(root, filepath.FromSlash(ProfilesDirectory), "zzbroken.json")
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadProfiles(root); err == nil || !strings.Contains(err.Error(), "zzbroken.json") {
		t.Fatalf("invalid profile file was not rejected: %v", err)
	}
}

// LBL, P2: every fixture variant reaches product labels with both plural forms
// in English and French. This does not claim coverage of an absent product
// catalogue; applications check their own shipped profiles.
func TestFixtureProfileLabelsAreValidProductWords(t *testing.T) {
	root := t.TempDir()
	writeSampleProfile(t, root)
	raw := strings.NewReplacer(
		`"Pay run"`, `"Pay run | Pay runs"`,
		`"Paie"`, `"Paie | Paies"`,
		`"en": "Payroll cycle"`, `"en": "Payroll cycle | Payroll cycles", "fr": "Cycle de paie | Cycles de paie"`,
	).Replace(sampleProfile)
	file := filepath.Join(root, filepath.FromSlash(ProfilesDirectory), "sample.json")
	if err := os.WriteFile(file, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	keys, err := ProfileKeys(root)
	if err != nil || len(keys) != 1 || keys[0] != "sample" {
		t.Fatalf("profile label guard inspected %v: %v", keys, err)
	}
	for _, key := range keys {
		profile, err := ReadProfile(root, key)
		if err != nil {
			t.Fatal(err)
		}
		if len(profile.Variants) != 2 {
			t.Fatalf("profile label guard inspected %d variants; want 2", len(profile.Variants))
		}
		for _, variant := range profile.Variants {
			record := LockProfile{Key: key, Variant: variant.Key, Labels: profile.LabelsFor(variant.Key)}
			if len(record.Labels) == 0 {
				t.Fatalf("%s (%s): profile label guard inspected no labels", key, variant.Key)
			}
			product := labels.Product{Schema: labels.ProductSchema, Profile: key, Variant: variant.Key, Labels: record.Words(nil)}
			if err := product.Validate(); err != nil {
				t.Errorf("%s (%s): %v", key, variant.Key, err)
			}
			// P2: every word names both forms, in English and in French.
			for setting, value := range record.Labels {
				for locale, text := range map[string]string{"en": value.En, "fr": value.Fr} {
					if product.Labels[setting][locale] != text {
						t.Errorf("%s (%s) %s %s: product words lost %q", key, variant.Key, setting, locale, text)
					}
					one, other, ok := strings.Cut(text, "|")
					if !ok || strings.TrimSpace(one) == "" || strings.TrimSpace(other) == "" {
						t.Errorf("%s (%s) %s %s: %q needs \"One | Other\"", key, variant.Key, setting, locale, text)
					}
				}
			}
		}
	}
}

func TestProfileRolePresetTitlesReachProductLabels(t *testing.T) {
	raw := strings.Replace(sampleProfile, `"packs": [`,
		`"rolePresets": {"cash_desk": {"en": "Cash desk", "fr": "Caisse"}}, "packs": [`, 1)
	profile, err := DecodeProfile(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if value := profile.LabelsFor("small")["access.labels.role_cash_desk"]; value.En != "Cash desk | Cash desk" || value.Fr != "Caisse | Caisse" {
		t.Fatalf("role title lost: %#v", value)
	}
	// All variants and product rename plans use the same neutral defaults.
	if value := profile.LabelsFor("large")["access.labels.role_cash_desk"]; value.Fr != "Caisse | Caisse" {
		t.Fatalf("variant lost role title: %#v", value)
	}
	for name, values := range map[string]string{
		"unknown-key":  `"rolePresets": {"owner": {"en": "Owner", "fr": "Propriétaire"}}, "packs": [`,
		"empty-locale": `"rolePresets": {"cash_desk": {"en": "Cash desk"}}, "packs": [`,
		"control-char": `"rolePresets": {"cash_desk": {"en": "Cash desk", "fr": " Caisse"}}, "packs": [`,
	} {
		input := strings.Replace(sampleProfile, `"packs": [`, values, 1)
		if _, err := DecodeProfile(strings.NewReader(input)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
