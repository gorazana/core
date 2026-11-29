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
    {"key": "rosters", "mark": "optional", "reason": "Shifts.", "area": "hr", "variants": {"large": "recommended"}}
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
		"base module": func(s string) string {
			return strings.Replace(s, `"key": "payroll", "mark"`, `"key": "access", "mark"`, 1)
		},
		"unknown mark":    func(s string) string { return strings.Replace(s, `"mark": "required"`, `"mark": "must"`, 1) },
		"unknown variant": func(s string) string { return strings.Replace(s, `"variants": {"large"`, `"variants": {"huge"`, 1) },
		"default": func(s string) string {
			return strings.Replace(s, `"defaultVariant": "small"`, `"defaultVariant": "tiny"`, 1)
		},
		"label key":     func(s string) string { return strings.Replace(s, `"payroll.labels.run"`, `"payroll.run"`, 1) },
		"pack prefix":   func(s string) string { return strings.Replace(s, `"sample.codes"`, `"other.codes"`, 1) },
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
	if row := got.Modules[1]; row.Key != "rosters" || row.State != StateUnavailable || row.Mark != MarkRecommended || row.Area != "hr" {
		t.Fatalf("rosters row = %+v", row)
	}
	out.Reset()
	if err := Run(t.Context(), root, []string{"module:list", "--profile", "sample", "--installed"}, &out); err != nil {
		t.Fatal(err)
	}
	if text := out.String(); !strings.Contains(text, "payroll\trequired") || strings.Contains(text, "rosters") {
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

// The starter's own profiles (removed from a product by starter:init) must
// decode and suggest only modules whose keys are valid and not base.
func TestRepositoryProfilesAreValid(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := ReadProfiles(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(ProfilesDirectory))); statErr == nil && len(profiles) == 0 {
		t.Fatal("catalogue/profiles exists but holds no profile")
	}
	for _, profile := range profiles {
		if len(profile.Suggestions("")) == 0 {
			t.Errorf("%s suggests nothing", profile.Key)
		}
	}
}

// LBL, P2: every shipped profile's label values, for every variant, are
// valid product words with both forms ("One | Other") in English and French.
func TestShippedProfileLabelsAreValidProductWords(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	keys, err := ProfileKeys(root)
	if err != nil || len(keys) == 0 {
		t.Skipf("no shipped profiles: %v", err)
	}
	for _, key := range keys {
		profile, err := ReadProfile(root, key)
		if err != nil {
			t.Fatal(err)
		}
		for _, variant := range profile.Variants {
			record := LockProfile{Key: key, Variant: variant.Key, Labels: profile.LabelsFor(variant.Key)}
			product := labels.Product{Schema: labels.ProductSchema, Profile: key, Variant: variant.Key, Labels: record.Words(nil)}
			if err := product.Validate(); err != nil {
				t.Errorf("%s (%s): %v", key, variant.Key, err)
			}
			// P2: every word names both forms, in English and in French.
			for setting, value := range record.Labels {
				for locale, text := range map[string]string{"en": value.En, "fr": value.Fr} {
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
