package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWritePackageEditsRollsBackBaselineCreationAndManifest(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(map[bool]string{false: "created baseline", true: "existing baseline"}[existing], func(t *testing.T) {
			root := t.TempDir()
			manifestPath := filepath.Join(root, "module.json")
			writePackageTableFixture(t, manifestPath, []byte("original manifest"))
			original, err := os.Stat(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			baselinePath := filepath.Join(root, "testing", "archtest", "baseline", "P-3.json")
			var baseline []byte
			if existing {
				baseline = []byte("[]\n")
				writePackageTableFixture(t, baselinePath, baseline)
			}
			late := filepath.Join(root, "source.go")
			writePackageTableFixture(t, late, []byte("changed after planning"))
			err = writePackageEdits([]packageEdit{
				{manifestPath, []byte("original manifest"), []byte("schema 2 manifest")},
				{baselinePath, baseline, []byte("historical table baseline")},
				{late, []byte("planned source"), []byte("converted source")},
			})
			if err == nil || !strings.Contains(err.Error(), "changed since upgrade planning") {
				t.Fatalf("late input conflict did not stop transaction: %v", err)
			}
			assertPackageTableBytes(t, manifestPath, []byte("original manifest"))
			restored, err := os.Stat(manifestPath)
			if err != nil || !os.SameFile(original, restored) || original.Mode() != restored.Mode() {
				t.Fatalf("rollback lost original file identity/mode: %v", err)
			}
			if existing {
				assertPackageTableBytes(t, baselinePath, baseline)
			} else if _, err := os.Lstat(filepath.Join(root, "testing")); !os.IsNotExist(err) {
				t.Fatalf("rolled-back creation left a baseline or its directories: %v", err)
			}
			assertPackageTableBytes(t, late, []byte("changed after planning"))
			assertNoPackageUpgradeFiles(t, root)
		})
	}
}

func TestWritePackageEditsDoesNotOverwriteUnexpectedNewFile(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "module.json")
	baselinePath := filepath.Join(root, "P-3.json")
	writePackageTableFixture(t, manifestPath, []byte("original"))
	writePackageTableFixture(t, baselinePath, []byte("created by package owner"))
	err := writePackageEdits([]packageEdit{
		{manifestPath, []byte("original"), []byte("converted")},
		{baselinePath, nil, []byte("planned baseline")},
	})
	if err == nil {
		t.Fatal("creation replaced a file absent from the plan")
	}
	assertPackageTableBytes(t, manifestPath, []byte("original"))
	assertPackageTableBytes(t, baselinePath, []byte("created by package owner"))
	assertNoPackageUpgradeFiles(t, root)
}

func TestPackageTableBaselineRejectsLinkedPaths(t *testing.T) {
	for _, component := range []string{"file", "directory"} {
		t.Run(component, func(t *testing.T) {
			root := t.TempDir()
			external := filepath.Join(t.TempDir(), "owned")
			writePackageTableFixture(t, filepath.Join(external, "P-3.json"), []byte("[]\n"))
			selected := filepath.Join(root, "baseline")
			if component == "directory" {
				if err := os.Symlink(external, selected); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Mkdir(selected, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(filepath.Join(external, "P-3.json"), filepath.Join(selected, "P-3.json")); err != nil {
					t.Fatal(err)
				}
			}
			if _, _, err := readPackageEditFile(filepath.Join(selected, "P-3.json")); err == nil || !strings.Contains(err.Error(), "symlinks") {
				t.Fatalf("baseline input followed a %s symlink: %v", component, err)
			}
			if err := writePackageEdits([]packageEdit{{filepath.Join(selected, "P-3.json"), []byte("[]\n"), []byte("changed")}}); err == nil {
				t.Fatalf("baseline output followed a %s symlink", component)
			}
			assertPackageTableBytes(t, filepath.Join(external, "P-3.json"), []byte("[]\n"))
		})
	}
}

func TestWritePackageEditsPreservesOtherHardLinkContents(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(root, "owner.json")
	baseline := filepath.Join(root, "P-3.json")
	writePackageTableFixture(t, external, []byte("[]\n"))
	if err := os.Link(external, baseline); err != nil {
		t.Fatal(err)
	}
	if err := writePackageEdits([]packageEdit{{baseline, []byte("[]\n"), []byte("new baseline")}}); err != nil {
		t.Fatal(err)
	}
	assertPackageTableBytes(t, external, []byte("[]\n"))
	assertPackageTableBytes(t, baseline, []byte("new baseline"))
	assertNoPackageUpgradeFiles(t, root)
}
