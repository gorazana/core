package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/labels"
	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
)

// TestWizardEndToEnd drives the real System on a disposable clone with a
// scripted console. It is skipped unless STARTER_INIT_E2E_ROOT names that
// clone; it rewrites the clone, runs npm and artisan there and writes the
// transcript to STARTER_INIT_E2E_TRANSCRIPT. With STARTER_INIT_E2E_DB=postgres
// it uses PostgreSQL on 127.0.0.1:5432 (STARTER_INIT_E2E_PG_DATABASE,
// _PG_USER, _PG_PASSWORD). STARTER_INIT_E2E_BUILD=no skips npm.
// Without module variables the Modules step keeps its default: the Lean
// selection (base modules plus health).
func TestWizardEndToEnd(t *testing.T) {
	root := os.Getenv("STARTER_INIT_E2E_ROOT")
	if root == "" {
		t.Skip("STARTER_INIT_E2E_ROOT is not set")
	}
	script := happy()
	script[text("id.name")] = []string{"Acme Cloud"}
	script[text("id.module")] = []string{"github.com/acme/acmecloud"}
	script[text("id.slug")] = []string{"acmecloud"}
	script[text("id.label")] = []string{"Company"}
	script[text("app.tenant", "company")] = []string{"yes"}
	script[text("app.t.name", "Company")] = []string{"Example Company"}
	// STARTER_INIT_E2E_LABEL and _PLURAL replace the tenant label (Company).
	if label := os.Getenv("STARTER_INIT_E2E_LABEL"); label != "" {
		script[text("id.label")] = []string{label}
		script[text("id.plural")] = []string{os.Getenv("STARTER_INIT_E2E_PLURAL")}
		script[text("app.tenant", strings.ToLower(label))] = []string{"yes"}
		script[text("app.t.name", label)] = []string{"Example " + label}
	}
	if os.Getenv("STARTER_INIT_E2E_BUILD") == "no" {
		script[text("app.build")] = []string{"no"}
	}
	secrets := []string{adminPassword}
	if os.Getenv("STARTER_INIT_E2E_DB") == "postgres" {
		password := os.Getenv("STARTER_INIT_E2E_PG_PASSWORD")
		secrets = append(secrets, password)
		script[text("env.db")] = []string{"postgres"}
		script[text("env.pg.name")] = []string{os.Getenv("STARTER_INIT_E2E_PG_DATABASE")}
		script[text("env.pg.user")] = []string{os.Getenv("STARTER_INIT_E2E_PG_USER")}
		// First a wrong password (the test fails), then the right one.
		script[text("env.pg.password")] = []string{"wrong-password", password}
		script[text("env.retry")] = []string{"edit"}
	}
	// STARTER_INIT_E2E_PROFILE and _VARIANT choose a profile in the Modules
	// step; STARTER_INIT_E2E_MODULES (comma-separated) answers the checklist.
	if profile := os.Getenv("STARTER_INIT_E2E_PROFILE"); profile != "" {
		script[text("mod.profile")] = []string{profile}
		script[text("mod.variant", profile)] = []string{os.Getenv("STARTER_INIT_E2E_VARIANT")}
	}
	if modules := os.Getenv("STARTER_INIT_E2E_MODULES"); modules != "" {
		script[text("mod.pick")] = []string{modules}
	}
	if os.Getenv("STARTER_INIT_E2E_RERUN") != "" {
		delete(script, text("id.name"))
		delete(script, text("id.label"))
	}
	c := newConsole(script)
	w := &Wizard{Console: c, Host: System{Root: root, Artisan: []string{"go", "run", ".", "artisan"}}}
	err := w.Run(context.Background())
	transcript := c.out.String()
	for _, s := range secrets {
		if s != "" && strings.Contains(transcript, s) {
			t.Fatalf("secret printed")
		}
	}
	if path := os.Getenv("STARTER_INIT_E2E_TRANSCRIPT"); path != "" {
		_ = os.WriteFile(path, []byte(transcript), 0o644)
	}
	if err != nil {
		t.Fatalf("%v\n%s", err, transcript)
	}
	// LBL: the chosen profile's words are the product's (config/labels.json).
	if profile := os.Getenv("STARTER_INIT_E2E_PROFILE"); profile != "" {
		raw, err := os.ReadFile(filepath.Join(root, modulecatalogue.ProductLabelsPath))
		if err != nil {
			t.Fatal(err)
		}
		product, err := labels.DecodeProduct(raw)
		if err != nil || product.Profile != profile || len(product.Labels) == 0 {
			t.Fatalf("product labels after starter:init with %s: %+v %v", profile, product, err)
		}
	}
}
