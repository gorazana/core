package appui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFixture(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestUIStageAndPublicationDetectConcurrentChanges(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	writeFixture(t, root, "package.json", `{"private":true}`)
	writeFixture(t, root, "bootstrap/app.go", "original")
	writeFixture(t, root, "storage/sentinel", "operational data")
	before, err := stageApplication(root, stage)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stage, "storage/sentinel")); !os.IsNotExist(err) {
		t.Fatal("copied operational storage")
	}
	writeFixture(t, stage, "bootstrap/app.go", "new UI hook")
	writeFixture(t, root, "bootstrap/app.go", "concurrent app edit")
	err = publish(root, stage, before, []string{"bootstrap/app.go"}, nil)
	if err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("missing concurrency refusal: %v", err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "bootstrap/app.go"))
	if string(data) != "concurrent app edit" {
		t.Fatal("overwrote concurrent edit")
	}
	data, _ = os.ReadFile(filepath.Join(root, "storage/sentinel"))
	if string(data) != "operational data" {
		t.Fatal("changed operational storage")
	}
}

func TestUIPublicationMovesExactPreparedArtifact(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	writeFixture(t, root, "package.json", "old package")
	writeFixture(t, root, "node_modules/old/index.js", "old artifact")
	before, err := stageApplication(root, stage)
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, stage, "package.json", "selected package")
	writeFixture(t, stage, "node_modules/@gorazana/ui-react/dist/index.js", "prepared artifact bytes")
	if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "node_modules/@gorazana/ui-react/dist/index.js"))
	if err != nil || string(data) != "prepared artifact bytes" {
		t.Fatalf("artifact changed: %q %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules/old")); !os.IsNotExist(err) {
		t.Fatal("left old dependency tree")
	}
}

func TestUIStageRejectsLinks(t *testing.T) {
	root, stage := t.TempDir(), t.TempDir()
	outside := filepath.Join(t.TempDir(), "app.go")
	if err := os.WriteFile(outside, []byte("outside"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "app.go")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := stageApplication(root, stage); err == nil {
		t.Fatal("accepted untrusted link")
	}
}
