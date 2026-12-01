//go:build !windows

package appui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUIPublicationWholeApplicationRebasesExternalRelativeLink(t *testing.T) {
	workspace := t.TempDir()
	stagingParent := filepath.Join(workspace, ".gorazana-new-ui-proof")
	source := filepath.Join(stagingParent, "app")
	inner := filepath.Join(stagingParent, ".gorazana-ui-stage-proof")
	destination := filepath.Join(workspace, "app")
	writeFixture(t, workspace, "shared/index.js", "external dependency")
	writeFixture(t, source, "package.json", "prepared app")
	writeFixture(t, inner, "package.json", "prepared app")
	if err := os.MkdirAll(filepath.Join(inner, "node_modules"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{
		"relative": filepath.FromSlash("../../../shared"),
		"absolute": filepath.Join(workspace, "shared"),
	} {
		if err := os.Symlink(target, filepath.Join(inner, "node_modules", name)); err != nil {
			t.Fatal(err)
		}
	}
	before, err := sourceTree(source, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := publish(source, inner, before, nil, []string{"node_modules"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(inner); err != nil {
		t.Fatal(err)
	}
	if target := publicationReadlink(t, filepath.Join(source, "node_modules", "relative")); target != filepath.FromSlash("../../../shared") {
		t.Fatalf("changed a relative link that already survived the first move: %s", target)
	}
	if err := PublishPreparedApplication(source, destination, func() error { return os.Rename(source, destination) }); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(stagingParent); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"relative", "absolute"} {
		publicationAssertBytes(t, filepath.Join(destination, "node_modules", name, "index.js"), "external dependency")
	}
	if target := publicationReadlink(t, filepath.Join(destination, "node_modules", "relative")); target != filepath.FromSlash("../../shared") {
		t.Fatalf("relative external link was not rebased: %s", target)
	}
	if target := publicationReadlink(t, filepath.Join(destination, "node_modules", "absolute")); target != filepath.Join(workspace, "shared") {
		t.Fatalf("changed an absolute external link: %s", target)
	}
}
