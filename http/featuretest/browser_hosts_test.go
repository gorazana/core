package featuretest

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// ADR-23 R60.11: the synthetic tenant host is the e2e harness's default
// tenant host (deleted with the front-end stubs in step 18).
func TestBrowserTenantHostIsTheE2EDefault(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "stubs", "tests", "e2e", "fixtures.ts"))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`export const TENANT_HOST = process\.env\.STARTER_E2E_TENANT_HOST \?\? '([^']+)'`).FindSubmatch(raw)
	if match == nil || string(match[1]) != BrowserTenantHost {
		t.Fatalf("fixtures.ts TENANT_HOST default = %q; want %q", match, BrowserTenantHost)
	}
}
