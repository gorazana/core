package catalogue

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestVocabularyChecksConfiguredAndDeveloperWordsInValuesOnly(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	t.Setenv("APP_NAME", "Synthetic Hidden Brand")
	t.Setenv("APP_TENANT_LABEL", "SyntheticUnit")
	t.Setenv("APP_TENANT_LABEL_PLURAL", "SyntheticUnits")
	writeVocabularyLanguage(t, root, entry.Path, "en", map[string]string{
		"app_name": "Payroll", "tenant.key": "{tenantLabel} {tenantLabelPlural} {productName} {tenant}",
		"brand": "Welcome to Synthetic Hidden Brand", "configured": "Choose a SyntheticUnit", "default": "Your organisation",
		"developer": "Switch tenants", "industry": "Pay the student", "boundary": "Restart the startermotor; patience is helpful.",
	})
	diagnostics, coverage := CheckVocabulary(root, []InventoryEntry{entry})
	for _, key := range []string{"brand", "configured", "default", "developer"} {
		if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return strings.Contains(d.Message, "message "+key+" ") }) {
			t.Fatalf("missing vocabulary finding for %s: %v", key, diagnostics)
		}
	}
	for _, d := range diagnostics {
		if strings.Contains(d.Message, "message tenant.key ") || strings.Contains(d.Message, "message boundary ") || strings.Contains(d.Message, "message industry ") {
			t.Fatalf("matched an identifier, placeholder, partial word or another module's industry term: %v", d)
		}
	}
	encoded, _ := json.Marshal(diagnostics)
	if strings.Contains(string(encoded), "Synthetic Hidden Brand") || strings.Contains(string(encoded), "SyntheticUnit") || len(coverage) == 0 {
		t.Fatalf("configuration values leaked or coverage omitted: %s", encoded)
	}
}

func TestVocabularyExceptionIsExactReviewedAndInvalidatedByTextChanges(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	text := "Partner organisations"
	writeVocabularyLanguage(t, root, entry.Path, "en", map[string]string{"app_name": "Payroll", "partners": text})
	policy := map[string]any{"schema": 1, "exceptions": []map[string]any{{
		"module": "payroll", "language": "en", "key": "partners", "rule": "tenantLabelPlural",
		"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(text))), "reason": "This synthetic field refers to separate partner directory records, not the organisation being managed.",
	}}}
	raw, _ := json.Marshal(policy)
	setVocabularyPolicy(t, raw)
	if diagnostics, _ := CheckVocabulary(root, []InventoryEntry{entry}); len(diagnostics) != 0 {
		t.Fatal(diagnostics)
	}
	writeVocabularyLanguage(t, root, entry.Path, "en", map[string]string{"app_name": "Payroll", "partners": "Your organisations"})
	diagnostics, _ := CheckVocabulary(root, []InventoryEntry{entry})
	if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "vocabulary.exception_stale" }) || !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "vocabulary.tenantLabelPlural" }) {
		t.Fatalf("changed copy retained an exception: %v", diagnostics)
	}
}

func TestVocabularyIndustryRulesApplyOnlyToCoreCataloguesAndHelp(t *testing.T) {
	root, manifests := presentationFixture(t)
	t.Setenv("APP_NAME", "SyntheticBrand")
	t.Setenv("APP_TENANT_LABEL", "SyntheticUnit")
	t.Setenv("APP_TENANT_LABEL_PLURAL", "SyntheticUnits")
	candidate := manifests[0]
	candidate.Key = "benefits"
	entries := []InventoryEntry{
		{Key: "payroll", Path: "modules/hr/payroll", Manifest: &manifests[0]},
		{Key: "benefits", Path: "catalogue/hr/benefits", Manifest: &candidate},
	}
	owners := append(append([]InventoryEntry{}, entries...), InventoryEntry{Key: "core", Path: "core"})
	for _, owner := range owners {
		for language, words := range map[string]string{
			"en": "tenant school student guest patient",
			"fr": "locataires écoles élèves invitées patientes",
		} {
			text := "SyntheticBrand SyntheticUnit SyntheticUnits " + words
			for file, contents := range map[string]string{
				owner.Path + "/resources/lang/" + language + ".json":                `{"app_name":"Example","example":"` + text + `"}`,
				owner.Path + "/providers/help_articles/example/" + language + ".md": "# Example\n\n" + text + "\n",
			} {
				filename := filepath.Join(root, filepath.FromSlash(file))
				if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	diagnostics, _ := CheckVocabulary(root, entries)
	counts := map[string]int{}
	for _, diagnostic := range diagnostics {
		counts[diagnostic.Module+"/"+diagnostic.Code]++
	}
	for _, owner := range owners {
		for _, rule := range []string{"developer.tenant", "productName", "tenantLabel", "tenantLabelPlural", "industry.school", "industry.student", "industry.guest", "industry.patient"} {
			want := 4 // English and French catalogue values and help article prose.
			if owner.Key != "core" && strings.HasPrefix(rule, "industry.") {
				want = 0
			}
			key := owner.Key + "/vocabulary." + rule
			if got := counts[key]; got != want {
				t.Errorf("%s: got %d findings, want %d; diagnostics=%v", key, got, want, diagnostics)
			}
			delete(counts, key)
		}
	}
	if len(counts) != 0 {
		t.Fatalf("unexpected findings: %v", counts)
	}
}

func TestVocabularyReportsObsoleteOtherModuleIndustryException(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	text := "Invite a guest"
	writeVocabularyLanguage(t, root, entry.Path, "en", map[string]string{"app_name": "Payroll", "invitation": text})
	policy := map[string]any{"schema": 1, "exceptions": []map[string]any{{
		"module": "payroll", "language": "en", "key": "invitation", "rule": "industry.guest",
		"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(text))), "reason": "Synthetic former exception for an invitation.",
	}}}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	setVocabularyPolicy(t, raw)
	diagnostics, _ := CheckVocabulary(root, []InventoryEntry{entry})
	if len(diagnostics) != 1 || diagnostics[0].Code != "vocabulary.exception_unused" || !strings.Contains(diagnostics[0].Message, "industry.guest") {
		t.Fatalf("obsolete industry exception was not reported unused: %v", diagnostics)
	}
}

func writeVocabularyLanguage(t *testing.T, root, directory, language string, values map[string]string) {
	t.Helper()
	raw, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, directory, "resources/lang", language+".json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
}

// Help article Markdown has no label interpolation, so its prose is checked
// like catalogue values; link targets, URLs and code stay technical.
func TestVocabularyChecksHelpArticleProseButNotLinksOrCode(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	articles := map[string]string{
		"branding/en.md":  "# Review the name\n\nReview the saved name and logo on your tenant profile.\n",
		"technical/en.md": "# Safe\n\nUse `tenant_id` only in code.\n\n```\ntenant:migrate\n```\n\nSee <https://example.test/tenants> and https://example.test/tenant.\n\n[Open the managed spaces](/admin/tenants \"tenants\")\n",
		"technical/fr.md": "# Sûr\n\nEnvoyez maintenant. [Ouvrir](/admin/tenants)\n",
		"local/fr.md":     "# Locataires\n\nLes locataires gèrent leur espace.\n",
	}
	for name, content := range articles {
		file := filepath.Join(root, entry.Path, "providers/help_articles", name)
		if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	diagnostics, coverage := CheckVocabulary(root, []InventoryEntry{entry})
	found := map[string]bool{}
	for _, d := range diagnostics {
		if d.Code == "vocabulary.developer.tenant" {
			found[d.Path] = true
		}
	}
	base := entry.Path + "/providers/help_articles/"
	if !found[base+"branding/en.md"] || !found[base+"local/fr.md"] || len(found) != 2 {
		t.Fatalf("help article prose findings = %v (all: %v)", found, diagnostics)
	}
	if !strings.Contains(strings.Join(coverage, " "), " 4 help article files") {
		t.Fatalf("coverage omits help articles: %v", coverage)
	}
	// A reviewed exception binds the exact article source.
	raw := articles["branding/en.md"]
	policy := map[string]any{"schema": 1, "exceptions": []map[string]any{{
		"module": "payroll", "language": "en", "key": "help_article:branding", "rule": "developer.tenant",
		"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(raw))), "reason": "Synthetic reviewed exception for a fixture article.",
	}}}
	encoded, _ := json.Marshal(policy)
	setVocabularyPolicy(t, encoded)
	diagnostics, _ = CheckVocabulary(root, []InventoryEntry{entry})
	if slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Path == base+"branding/en.md" }) {
		t.Fatalf("exact reviewed article exception was not applied: %v", diagnostics)
	}
	// Editing or removing the article invalidates the exception, reported
	// against the article rather than the language catalogue.
	stale := func(want string) {
		t.Helper()
		diagnostics, _ := CheckVocabulary(root, []InventoryEntry{entry})
		if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool {
			return d.Code == "vocabulary.exception_stale" && d.Path == base+"branding/en.md" && strings.Contains(d.Message, "help article branding ")
		}) || !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == want }) {
			t.Fatalf("stale article exception misreported: %v", diagnostics)
		}
	}
	if err := os.WriteFile(filepath.Join(root, base, "branding/en.md"), []byte(raw+"\nUpdated.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	stale("vocabulary.developer.tenant")
	if err := os.Remove(filepath.Join(root, base, "branding/en.md")); err != nil {
		t.Fatal(err)
	}
	stale("vocabulary.exception_stale")
}

// The repository's own help articles must pass the same check: they are
// ordinary-user copy, including staff administration pages.
func TestRepositoryHelpArticlesUseEverydayVocabulary(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	// Core's articles are in its own packages, not in an application's
	// modules/ inventory. Inspect the entire checkout as the Core owner.
	owner := InventoryEntry{Key: "core", Path: "."}
	articles, articleDiagnostics := helpArticleFiles(root, owner)
	if len(articleDiagnostics) != 0 {
		t.Fatal(articleDiagnostics)
	}
	count := len(articles["en"]) + len(articles["fr"])
	if count == 0 {
		t.Fatal("help article guard did not inspect any Core article")
	}
	// Source defaults only: a developer's .env or shell labels must not
	// change the result (the artisan check still reviews those).
	diagnostics, coverage := checkVocabulary(root, []InventoryEntry{owner}, false)
	if len(coverage) == 0 || !strings.Contains(coverage[0], fmt.Sprintf("and %d help article files;", count)) {
		t.Fatalf("help article vocabulary guard did not cover all %d files: %v", count, coverage)
	}
	for _, d := range diagnostics {
		if strings.Contains(d.Path, "/help_articles/") {
			t.Errorf("%s %s: %s", d.Code, d.Path, d.Message)
		}
	}
}

// The source-only variant ignores .env and process labels; the artisan check
// still reports a deployer's configured label.
func TestVocabularySourceOnlyIgnoresDeploymentLabels(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	t.Setenv("APP_TENANT_LABEL", "Space")
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("APP_NAME=Workspace\n"), 0644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, entry.Path, "providers/help_articles/domain/en.md")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("# Domain\n\nOpen the managed space in your workspace.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	deployed, _ := CheckVocabulary(root, []InventoryEntry{entry})
	for _, code := range []string{"vocabulary.tenantLabel", "vocabulary.productName"} {
		if !slices.ContainsFunc(deployed, func(d Diagnostic) bool { return d.Code == code }) {
			t.Fatalf("deployment check lost %s: %v", code, deployed)
		}
	}
	source, _ := checkVocabulary(root, []InventoryEntry{entry}, false)
	if slices.ContainsFunc(source, func(d Diagnostic) bool {
		return d.Code == "vocabulary.tenantLabel" || d.Code == "vocabulary.productName"
	}) {
		t.Fatalf("source-only check used deployment labels: %v", source)
	}
}

// A reviewed exception for a configured label is not needed once a product
// names its organisations differently (starter:init, then module:add): it is
// not reported as unused. Fixed rules still report unused exceptions.
func TestVocabularyLabelExceptionMayGoUnusedUnderAnotherLabel(t *testing.T) {
	root, manifests := presentationFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	text := "Partner teams"
	writeVocabularyLanguage(t, root, entry.Path, "en", map[string]string{"app_name": "Payroll", "partners": text})
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(text)))
	for rule, wantUnused := range map[string]bool{"tenantLabelPlural": false, "developer.tenant": true} {
		policy := map[string]any{"schema": 1, "exceptions": []map[string]any{{
			"module": "payroll", "language": "en", "key": "partners", "rule": rule, "sha256": digest,
			"reason": "This synthetic field refers to separate partner directory records, not the organisation being managed.",
		}}}
		raw, _ := json.Marshal(policy)
		setVocabularyPolicy(t, raw)
		diagnostics, _ := CheckVocabulary(root, []InventoryEntry{entry})
		unused := slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "vocabulary.exception_unused" })
		if unused != wantUnused {
			t.Fatalf("%s: unused reported %v, want %v: %v", rule, unused, wantUnused, diagnostics)
		}
	}
}

// setVocabularyPolicy replaces the embedded reviewed policy for one test.
func setVocabularyPolicy(t *testing.T, raw []byte) {
	t.Helper()
	previous := vocabularyPolicy
	vocabularyPolicy = raw
	t.Cleanup(func() { vocabularyPolicy = previous })
}

// A generated application has no Core checkout under its inventory root, so
// the reviewed policy must come from the Core module itself. Tenancy v0.6.0
// (323456e800813f5278eaea162d8538b4c44f9e9a) keeps two developer command
// names; its reviewed exceptions apply without a core/ directory.
func TestVocabularyPolicyAppliesInGeneratedApplication(t *testing.T) {
	root := t.TempDir()
	m, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"tenancy","package":"github.com/gorazana/tenancy","version":"0.6.0","core":"^0.9.0","title":"Tenancy","summary":"Organisations.","kind":"module"}`))
	if err != nil {
		t.Fatal(err)
	}
	catalogues := map[string]map[string]string{
		"en": {
			"artisan_tenant_migrate":    "artisan tenant:migrate",
			"permissions_not_installed": "It was created, but the apps’ permissions could not be installed for this {tenantLabel} yet. Try inviting the owner again later or run tenant:permissions.",
		},
		"fr": {
			"artisan_tenant_migrate":    "artisan tenant:migrate",
			"permissions_not_installed": "La création a réussi, mais les permissions des applications n’ont pas encore pu être installées pour votre {tenantLabel}. Réessayez d’inviter le responsable plus tard ou lancez tenant:permissions.",
		},
	}
	files := map[string]string{
		"go.mod":        "module example.test/product\n\ngo 1.26.11\n",
		"config/app.go": "package config\nfunc defaults(){config.Env(\"APP_NAME\", \"Starter\");config.Env(\"APP_TENANT_LABEL\", \"Organisation\");config.Env(\"APP_TENANT_LABEL_PLURAL\", \"Organisations\")}\n",
	}
	for language, values := range catalogues {
		raw, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		files["modules/tenancy/resources/lang/"+language+".json"] = string(raw)
	}
	for file, contents := range files {
		filename := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "core")); !os.IsNotExist(err) {
		t.Fatalf("generated application layout must not contain a Core checkout: %v", err)
	}
	entry := InventoryEntry{Key: "tenancy", Path: "modules/tenancy", Manifest: &m}
	diagnostics, coverage := checkVocabulary(root, []InventoryEntry{entry}, false)
	if len(diagnostics) != 0 {
		t.Fatalf("reviewed tenancy exceptions did not apply in a generated application: %v", diagnostics)
	}
	if len(coverage) == 0 || !strings.Contains(coverage[0], "; 4 exact source-hash-bound exceptions applied.") {
		t.Fatalf("coverage = %v, want the four reviewed tenancy exceptions applied", coverage)
	}
	// The exceptions stay exact: changed copy is reported, not inherited.
	catalogues["en"]["permissions_not_installed"] += " Then switch tenants."
	raw, err := json.Marshal(catalogues["en"])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "modules/tenancy/resources/lang/en.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	diagnostics, _ = checkVocabulary(root, []InventoryEntry{entry}, false)
	if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "vocabulary.exception_stale" }) || !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "vocabulary.developer.tenant" }) {
		t.Fatalf("changed tenancy copy kept its exception: %v", diagnostics)
	}
}
