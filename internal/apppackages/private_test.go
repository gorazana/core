package apppackages

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPrivateDownloadsSkipsLocalCheckouts(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module sample\n\ngo 1.26.11\nreplace github.com/gorazana/defender => ../defender\n"), 0644); err != nil {
		t.Fatal(err)
	}
	got, err := PrivateDownloads(dir, []string{"access", "tenancy@v0.3.0", "example.org/other@v1.0.0"})
	if err != nil || !slices.Equal(got, []string{"github.com/gorazana/tenancy@v0.3.0"}) {
		t.Fatal(got, err)
	}
}
