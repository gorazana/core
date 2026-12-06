package moduleops

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPublicationPreservesDescriptorBytesWhenTheyContainTheSourcePath(t *testing.T) {
	source := t.TempDir()
	destination := filepath.Join(t.TempDir(), "orders")
	raw := []byte("{ \"schema\": 2, \"key\": \"orders\", \"package\": \"example.test/orders\", \"core\": \"^0.9.0\", \"version\": \"1.0.0\", \"title\": \"Orders\", \"summary\": \"See catalogue/sales/orders for examples\" }\n")
	if err := os.WriteFile(filepath.Join(source, "module.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
	rewrite := newPathRewriter([2]string{"catalogue/sales/orders", "modules/orders"})
	if _, err := copyTree(source, destination, rewrite.rewrite); err != nil {
		t.Fatal(err)
	}
	result, err := os.ReadFile(filepath.Join(destination, "module.json"))
	if err != nil || !bytes.Equal(result, raw) {
		t.Fatalf("publication rewrote descriptor bytes: %s, %v", result, err)
	}
}
