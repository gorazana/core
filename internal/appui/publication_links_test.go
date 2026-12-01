package appui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestUIPublicationRelocatesPreparedDependencyLinks(t *testing.T) {
	for _, alias := range []bool{false, true} {
		name := "physical paths"
		if alias {
			name = "aliased ancestor"
		}
		t.Run(name, func(t *testing.T) {
			root, stage, before := publicationLinkFixture(t, alias)
			prepared := publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))
			untouched := map[string]string{
				"external": publicationReadlink(t, filepath.Join(stage, "node_modules", "external")),
			}
			if runtime.GOOS != "windows" {
				untouched["relative"] = publicationReadlink(t, filepath.Join(stage, "node_modules", "relative"))
			}
			if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(stage); err != nil {
				t.Fatal(err)
			}
			for _, dependency := range []string{"dep", "chain", ".pnpm/consumer/node_modules/dep"} {
				path := filepath.Join(root, "node_modules", filepath.FromSlash(dependency), "index.js")
				publicationAssertBytes(t, path, "prepared dependency")
				if !os.SameFile(prepared, publicationFileInfo(t, path)) {
					t.Fatalf("publication replaced the prepared file behind %s", dependency)
				}
			}
			for _, dependency := range []string{"external", "external-chain"} {
				publicationAssertBytes(t, filepath.Join(root, "node_modules", dependency, "index.js"), "external dependency")
			}
			for dependency, target := range untouched {
				path := filepath.Join(root, "node_modules", dependency)
				if got := publicationReadlink(t, path); got != target {
					t.Fatalf("changed valid %s link: %q -> %q", dependency, target, got)
				}
			}
		})
	}
}

func TestUIPublicationRejectsLinksToUnpublishedStagingFiles(t *testing.T) {
	root, stage, before := publicationLinkFixture(t, false)
	writeFixture(t, stage, "unpublished/index.js", "staged-only dependency")
	publicationDirectoryLink(t, filepath.Join(stage, "unpublished"), filepath.Join(stage, "node_modules", "unpublished"))
	if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err == nil {
		t.Fatal("published a link whose staging target would be deleted")
	}
	publicationAssertBytes(t, filepath.Join(root, "package.json"), "previous manifest")
	publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "previous dependency")
	publicationAssertBytes(t, filepath.Join(stage, "node_modules", "dep", "index.js"), "prepared dependency")
}

func TestUIPublicationRelocatesLinksWithShellMetacharacters(t *testing.T) {
	root, stage, before := publicationLinkFixtureAt(t, filepath.Join(t.TempDir(), "workspace & %PATH% !"), true)
	if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(stage); err != nil {
		t.Fatal(err)
	}
	publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "prepared dependency")
	publicationAssertBytes(t, filepath.Join(root, "node_modules", "external-chain", "index.js"), "external dependency")
}

func TestUIPublicationRetainsVerifiedLocalSourceDependency(t *testing.T) {
	for _, variant := range []string{"unchanged source", "published source", "unpublished source edit"} {
		t.Run(variant, func(t *testing.T) {
			root, stage, _ := publicationLinkFixture(t, true)
			const source = "packages/shared/index.js"
			writeFixture(t, root, source, "original local dependency")
			writeFixture(t, stage, source, "original local dependency")
			original := publicationFileInfo(t, filepath.Join(root, filepath.FromSlash(source)))
			files := []string{"package.json"}
			want := "original local dependency"
			if variant != "unchanged source" {
				writeFixture(t, stage, source, "prepared local dependency")
				want = "prepared local dependency"
				if variant == "published source" {
					files = append(files, source)
				}
			}
			local := filepath.Join(stage, "node_modules", "local")
			publicationDirectoryLink(t, filepath.Join(stage, "packages", "shared"), local)
			if runtime.GOOS != "windows" {
				if err := os.Symlink(filepath.FromSlash("../packages/shared"), filepath.Join(stage, "node_modules", "local-relative")); err != nil {
					t.Fatal(err)
				}
			}
			before, err := sourceTree(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			err = publish(root, stage, before, files, []string{"node_modules"})
			if variant == "unpublished source edit" {
				if err == nil {
					t.Fatal("published a local dependency without its prepared source changes")
				}
				publicationAssertBytes(t, filepath.Join(root, filepath.FromSlash(source)), "original local dependency")
				publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "previous dependency")
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(stage); err != nil {
				t.Fatal(err)
			}
			publicationAssertBytes(t, filepath.Join(root, "node_modules", "local", "index.js"), want)
			if variant == "unchanged source" && !os.SameFile(original, publicationFileInfo(t, filepath.Join(root, "node_modules", "local", "index.js"))) {
				t.Fatal("publication replaced unchanged app-local dependency source")
			}
			if runtime.GOOS != "windows" {
				if target := publicationReadlink(t, filepath.Join(root, "node_modules", "local-relative")); target != filepath.FromSlash("../packages/shared") {
					t.Fatalf("rewrote valid relative local dependency: %s", target)
				}
				publicationAssertBytes(t, filepath.Join(root, "node_modules", "local-relative", "index.js"), want)
			}
		})
	}
}

func TestUIPublicationRestoresOriginalLinksAfterFailure(t *testing.T) {
	for _, phase := range []string{"link creation", "link replacement", "source publication"} {
		t.Run(phase, func(t *testing.T) {
			root, stage, _ := publicationLinkFixture(t, true)
			writeFixture(t, root, "application.txt", "previous source")
			writeFixture(t, stage, "application.txt", "prepared source")
			before, err := sourceTree(root, nil)
			if err != nil {
				t.Fatal(err)
			}
			oldLinks := publicationLinkSnapshot(t, root)
			stagedLinks := publicationLinkSnapshot(t, stage)
			prepared := publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))
			failure := errors.New("controlled publication failure")
			operations := publicationOperations{rename: os.Rename, link: createPublicationLink, write: writeSource}
			calls := 0
			switch phase {
			case "link creation":
				operations.link = func(target, link string, directory bool) error {
					calls++
					if calls == 2 {
						return failure
					}
					return createPublicationLink(target, link, directory)
				}
			case "link replacement":
				operations.rename = func(from, to string) error {
					if strings.HasSuffix(from, ".next") {
						calls++
						if calls == 2 {
							return failure
						}
					}
					return os.Rename(from, to)
				}
			case "source publication":
				operations.write = func(dir, name string, data []byte, mode fs.FileMode) error {
					if name == "package.json" && string(data) == "prepared manifest" {
						return failure
					}
					return writeSource(dir, name, data, mode)
				}
			}
			err = publishWithOperations(root, stage, before, []string{"application.txt", "package.json"}, []string{"node_modules"}, operations)
			if !errors.Is(err, failure) {
				t.Fatalf("expected controlled publication failure, got %v", err)
			}
			publicationAssertRestored(t, root, stage, oldLinks, stagedLinks, prepared)
			publicationAssertBytes(t, filepath.Join(root, "application.txt"), "previous source")
			publicationAssertBytes(t, filepath.Join(stage, "application.txt"), "prepared source")
		})
	}
}

func publicationLinkFixture(t *testing.T, alias bool) (string, string, map[string]string) {
	t.Helper()
	return publicationLinkFixtureAt(t, t.TempDir(), alias)
}

func publicationLinkFixtureAt(t *testing.T, base string, alias bool) (string, string, map[string]string) {
	t.Helper()
	physical := filepath.Join(base, "physical")
	if err := os.MkdirAll(physical, 0755); err != nil {
		t.Fatal(err)
	}
	ancestor := physical
	if alias {
		ancestor = filepath.Join(base, "alias")
		packageRootDirectoryLink(t, physical, ancestor)
	}
	root, stage := filepath.Join(ancestor, "app"), filepath.Join(ancestor, "stage")
	writeFixture(t, root, "package.json", "previous manifest")
	writeFixture(t, root, "node_modules/.pnpm/previous/node_modules/dep/index.js", "previous dependency")
	publicationDirectoryLink(t, filepath.Join(root, "node_modules", ".pnpm", "previous", "node_modules", "dep"), filepath.Join(root, "node_modules", "dep"))
	writeFixture(t, stage, "package.json", "prepared manifest")
	writeFixture(t, stage, "node_modules/.pnpm/dep/node_modules/dep/index.js", "prepared dependency")
	writeFixture(t, base, "external/index.js", "external dependency")
	dependency := filepath.Join(stage, "node_modules", ".pnpm", "dep", "node_modules", "dep")
	for _, name := range []string{"dep", ".pnpm/consumer/node_modules/dep"} {
		publicationDirectoryLink(t, dependency, filepath.Join(stage, "node_modules", filepath.FromSlash(name)))
	}
	publicationDirectoryLink(t, filepath.Join(stage, "node_modules", "dep"), filepath.Join(stage, "node_modules", "chain"))
	publicationDirectoryLink(t, filepath.Join(base, "external"), filepath.Join(stage, "node_modules", "external"))
	publicationDirectoryLink(t, filepath.Join(stage, "node_modules", "external"), filepath.Join(stage, "node_modules", "external-chain"))
	if runtime.GOOS != "windows" {
		if err := os.Symlink(filepath.FromSlash(".pnpm/dep/node_modules/dep"), filepath.Join(stage, "node_modules", "relative")); err != nil {
			t.Fatal(err)
		}
	}
	before, err := sourceTree(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	return root, stage, before
}

func publicationDirectoryLink(t *testing.T, target, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		packageRootDirectoryLink(t, target, link)
		return
	}
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

type publicationLinkState struct {
	target string
	info   fs.FileInfo
}

func publicationLinkSnapshot(t *testing.T, root string) map[string]publicationLinkState {
	t.Helper()
	result := map[string]publicationLinkState{}
	err := filepath.WalkDir(filepath.Join(root, "node_modules"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if target, linkErr := os.Readlink(path); linkErr == nil {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			if !os.SameFile(info, info) {
				t.Fatalf("cannot capture link identity: %s", path)
			}
			result[name] = publicationLinkState{target, info}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func publicationAssertRestored(t *testing.T, root, stage string, old, staged map[string]publicationLinkState, prepared fs.FileInfo) {
	t.Helper()
	publicationAssertBytes(t, filepath.Join(root, "package.json"), "previous manifest")
	publicationAssertBytes(t, filepath.Join(stage, "package.json"), "prepared manifest")
	publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "previous dependency")
	publicationAssertBytes(t, filepath.Join(stage, "node_modules", "dep", "index.js"), "prepared dependency")
	if !os.SameFile(prepared, publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))) {
		t.Fatal("rollback replaced the prepared dependency file")
	}
	for tree, snapshot := range map[string]map[string]publicationLinkState{root: old, stage: staged} {
		for name, original := range snapshot {
			path := filepath.Join(tree, name)
			info, err := os.Lstat(path)
			if err != nil || !os.SameFile(original.info, info) || publicationReadlink(t, path) != original.target {
				t.Fatalf("rollback did not restore original link %s: %v", path, err)
			}
		}
	}
}

func publicationReadlink(t *testing.T, path string) string {
	t.Helper()
	target, err := os.Readlink(path)
	if err != nil {
		t.Fatal(err)
	}
	return target
}

func publicationFileInfo(t *testing.T, path string) fs.FileInfo {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(info, info) {
		t.Fatalf("cannot capture file identity: %s", path)
	}
	return info
}

func publicationAssertBytes(t *testing.T, path, expected string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || string(raw) != expected {
		t.Fatalf("%s = %q, %v; want %q", path, raw, err, expected)
	}
}
