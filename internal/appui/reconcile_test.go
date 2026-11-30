package appui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/corepublication"
)

func TestOwnershipReconciliationClaimsOnlyCleanMergedFiles(t *testing.T) {
	root := t.TempDir()
	raw, err := os.ReadFile("testdata/react/application-lock.json")
	if err != nil {
		t.Fatal(err)
	}
	lock, err := decodeLock(raw)
	if err != nil {
		t.Fatal(err)
	}
	const original = "original managed bootstrap\n"
	lock.ManagedFiles["bootstrap/app.go"] = corepublication.Digest([]byte(original))
	const editedVite = "app-customized Vite config\n"
	writeFixture(t, root, "bootstrap/app.go", original)
	writeFixture(t, root, "vite.config.ts", editedVite)
	raw, err = encodeJSON(lock)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	fields["futureMetadata"] = json.RawMessage(`{"preserve":{"exact":"yes"}}`)
	raw, err = encodeJSON(fields)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, LockName, string(raw))
	changes := map[string][]byte{"bootstrap/app.go": []byte("merged managed bootstrap\n"), "vite.config.ts": []byte("merged customized Vite config\n"), "unrelated.txt": []byte("unowned")}
	updated, unclaimed, err := ReconcileOwnership(root, changes)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(unclaimed, []string{"vite.config.ts"}) {
		t.Fatalf("wrong unclaimed merge report: %v", unclaimed)
	}
	var result map[string]json.RawMessage
	if err = json.Unmarshal(updated, &result); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(result["futureMetadata"]), "yes") {
		t.Fatal("discarded additive non-ownership metadata")
	}
	var managed map[string]string
	if err = json.Unmarshal(result["managedFiles"], &managed); err != nil {
		t.Fatal(err)
	}
	if managed["bootstrap/app.go"] != corepublication.Digest(changes["bootstrap/app.go"]) {
		t.Fatal("clean merge did not receive its updated ownership hash")
	}
	if managed["vite.config.ts"] != lock.ManagedFiles["vite.config.ts"] {
		t.Fatal("silently took ownership of an app customization")
	}
	current, err := os.ReadFile(filepath.Join(root, LockName))
	if err != nil {
		t.Fatal(err)
	}
	if string(current) != string(raw) {
		t.Fatal("pure helper wrote the application lock before its caller's transaction")
	}
	if _, _, err = ReconcileOwnership(root, map[string][]byte{"bootstrap/app.go": nil}); err == nil || !strings.Contains(err.Error(), "required managed UI file") {
		t.Fatalf("UI deletion was not refused: %v", err)
	}
}
