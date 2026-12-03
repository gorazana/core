package moduleops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

const fixtureProfile = `{"schema": 1, "key": "sample", "title": "Sample", "summary": "Synthetic.", "defaultVariant": "small",
  "variants": [{"key": "small", "title": "Small", "tenantLabel": {"one": "Team", "other": "Teams"}}],
  "modules": [
    {"key": "journal", "mark": "recommended", "reason": "Pages."},
    {"key": "notes", "mark": "optional", "reason": "Memos."},
    {"key": "rosters", "mark": "required", "reason": "Shifts."}
  ],
  "labels": {}, "packs": []}`

func TestAddProfileOffersMissingSuggestionsAndAddsTheConfirmedList(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	writeFile(t, source, "catalogue/profiles/sample.json", []byte(fixtureProfile))
	product := newProduct(t, productPath, fixtureModules[0])
	choice, err := ChooseProfile(context.Background(), product, source, "sample", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(choice.TickedKeys(), ",") != "journal" || len(choice.Optional) != 1 || strings.Join(choice.Unavailable, ",") != "rosters" {
		t.Fatalf("choice = %+v", choice)
	}
	// No catalogue/ here and the recorded starter source cannot be fetched.
	sourceless := newProduct(t, productPath, fixtureModules[0])
	lock := readLock(t, sourceless)
	lock.Source = catalogue.LockSource{URL: filepath.Join(t.TempDir(), "missing.git"), Ref: "v1.0.0"}
	writeLock(t, sourceless, lock)
	if _, err := ChooseProfile(context.Background(), sourceless, "", "sample", ""); err == nil || !strings.Contains(err.Error(), "--from") {
		t.Fatalf("missing source: %v", err)
	}
	tools := &fakeTools{}
	before := snapshotTree(t, product)
	if _, err := Add(t.Context(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: choice.TickedKeys(), From: source, Apply: true}); err == nil || !strings.Contains(err.Error(), "ledger.service") {
		t.Fatalf("profile selection must not acquire an unconfirmed provider: %v", err)
	}
	sameTree(t, before, snapshotTree(t, product))
	report, err := Add(t.Context(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"journal", "ledger"}, Group: "work", From: source, Apply: true, Today: "2026-11-20"})
	if err != nil || strings.Join(report.Modules, ",") != "journal,ledger" {
		t.Fatalf("explicit profile selection or order changed: %+v, %v", report, err)
	}
	for _, folder := range []string{"modules/work/ledger", "modules/work/journal"} {
		if _, err := os.Stat(filepath.Join(product, folder, "module.json")); err != nil {
			t.Errorf("%s missing", folder)
		}
	}
	if _, err := Add(t.Context(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"notes", "journal"}, Group: "another", From: source}); err == nil || !strings.Contains(err.Error(), "module:move") {
		t.Fatalf("group on an already installed module must give move advice: %v", err)
	}
}

// LBL: module:add --profile writes the profile's words for the modules it
// adds to config/labels.json and records the profile; a later plain
// module:add adds the recorded words of the module it adds; words the
// developer already chose are kept.
func TestAddWritesTheProfileWordsOfTheAddedModules(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	product := newProduct(t, productPath, fixtureModules[0])
	writeFile(t, product, catalogue.ProductLabelsPath, []byte(`{"schema":1,"labels":{"ledger.labels.entry":{"en":"Mine"}}}`))
	profile := catalogue.LockProfile{Key: "sample", Variant: "small", Packs: []string{}, Labels: map[string]catalogue.LabelValue{
		"journal.labels.page": {En: "Leaf | Leaves", Fr: "Feuille | Feuilles"},
		"ledger.labels.entry": {En: "Line"},
		"notes.labels.note":   {En: "Memo"},
	}}
	tools := &fakeTools{}
	report, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"journal", "ledger"}, From: source, Profile: true, ProfileLabels: profile, Today: "2026-11-22"})
	if err != nil || !strings.Contains(strings.Join(report.Steps, "\n"), "sample profile's words for 2 noun(s)") {
		t.Fatalf("plan: %v %v", err, report)
	}
	if _, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"journal", "ledger"}, From: source, Profile: true, ProfileLabels: profile, Apply: true, Today: "2026-11-22"}); err != nil {
		t.Fatal(err)
	}
	words := readProductLabels(t, product)
	if words.Labels["journal.labels.page"]["fr"] != "Feuille | Feuilles" || words.Labels["ledger.labels.entry"]["en"] != "Mine" {
		t.Fatalf("words = %+v", words.Labels)
	}
	if _, ok := words.Labels["notes.labels.note"]; ok {
		t.Fatal("the words of a module not added were written")
	}
	if lock := readLock(t, product); lock.Profile.Key != "sample" {
		t.Fatalf("the lock does not record the profile: %+v", lock.Profile)
	}
	if _, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"notes"}, From: source, Apply: true, Today: "2026-11-22"}); err != nil {
		t.Fatal(err)
	}
	if words := readProductLabels(t, product); words.Labels["notes.labels.note"]["en"] != "Memo" {
		t.Fatalf("a module added later does not pick up the recorded profile words: %+v", words.Labels)
	}
	// P3: another profile's words would mix two vocabularies: refused.
	other := profile
	other.Key = "other"
	if _, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"rosters"}, From: source, Profile: true, ProfileLabels: other, Today: "2026-11-22"}); err == nil ||
		!strings.Contains(err.Error(), "mix two vocabularies") {
		t.Fatalf("a different profile was accepted: %v", err)
	}
}
