package database

import (
	"strings"
	"testing"
)

func TestPostgresIdentifierTruncatesToStoredName(t *testing.T) {
	long := "cms_publication_requests_tenant_id_page_revision_id_content_version_index"
	if got, want := postgresIdentifier(long), "cms_publication_requests_tenant_id_page_revision_id_content_ver"; got != want {
		t.Fatalf("postgresIdentifier = %q, want %q", got, want)
	}
	if short := "items_tenant_id_index"; postgresIdentifier(short) != short {
		t.Fatal("short identifiers must be unchanged")
	}
	if got := postgresIdentifier(strings.Repeat("a", 62) + "é"); got != strings.Repeat("a", 62) {
		t.Fatalf("multibyte boundary not respected: %q", got)
	}
}
