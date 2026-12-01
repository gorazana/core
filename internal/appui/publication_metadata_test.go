package appui

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestUIPublicationRelocatesPnpmMetadataAndShims(t *testing.T) {
	for _, alias := range []bool{false, true} {
		t.Run(map[bool]string{false: "physical paths", true: "aliased ancestor"}[alias], func(t *testing.T) {
			root, stage, before := publicationLinkFixture(t, alias)
			metadata, shims := publicationPnpmFixture(t, stage)
			payload := "prepared package may contain " + stage
			writeFixture(t, stage, "node_modules/.pnpm/dep/node_modules/dep/index.js", payload)
			prepared := publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))
			writeFixture(t, stage, "node_modules/.pnpm/lock.yaml", "lockfile must retain "+stage)
			if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(stage); err != nil {
				t.Fatal(err)
			}
			data := publicationReadFile(t, filepath.Join(root, "node_modules", ".modules.yaml"))
			var manifest struct {
				VirtualStoreDir string `yaml:"virtualStoreDir"`
			}
			if err := yaml.Unmarshal([]byte(data), &manifest); err != nil {
				t.Fatal(err)
			}
			wantStore := ".pnpm"
			if runtime.GOOS == "windows" {
				wantStore = filepath.Join(root, "node_modules", ".pnpm")
			}
			if manifest.VirtualStoreDir != wantStore {
				t.Fatalf("virtual store after publication = %q, want %q", manifest.VirtualStoreDir, wantStore)
			}
			if !strings.HasSuffix(data, strings.SplitN(metadata, "\nstoreDir:", 2)[1]) {
				t.Fatalf("changed unrelated pnpm metadata: %s", data)
			}
			for name, original := range shims {
				path := filepath.Join(root, filepath.FromSlash(name))
				got := publicationReadFile(t, path)
				if strings.Contains(got, stage) || strings.Contains(got, publicationFixtureWSL(stage)) {
					t.Fatalf("%s retains an operative staging path: %s", name, got)
				}
				if !strings.Contains(got, "external-node-path") || !strings.Contains(got, "../dep/cli.js") {
					t.Fatalf("%s changed external paths or its relative executable: %s", name, got)
				}
				if publicationFileInfo(t, path).Mode().Perm() != original.Mode().Perm() {
					t.Fatalf("%s lost its prepared mode", name)
				}
			}
			path := filepath.Join(root, "node_modules", "dep", "index.js")
			publicationAssertBytes(t, path, payload)
			if !os.SameFile(prepared, publicationFileInfo(t, path)) {
				t.Fatal("publication replaced the package payload")
			}
			publicationAssertBytes(t, filepath.Join(root, "node_modules", ".pnpm", "lock.yaml"), "lockfile must retain "+stage)
		})
	}
}

func TestUIPublicationPreservesPortablePnpmMetadata(t *testing.T) {
	for _, value := range []string{".pnpm", "external"} {
		t.Run(value, func(t *testing.T) {
			root, stage, before := publicationLinkFixture(t, false)
			store := value
			if value == "external" {
				store = t.TempDir()
			}
			data := "packageManager: pnpm@10.11.0\nvirtualStoreDir: " + publicationYAMLScalar(t, store) + "\n"
			writeFixture(t, stage, "node_modules/.modules.yaml", data)
			original := publicationFileInfo(t, filepath.Join(stage, "node_modules", ".modules.yaml"))
			if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root, "node_modules", ".modules.yaml")
			publicationAssertBytes(t, path, data)
			if !os.SameFile(original, publicationFileInfo(t, path)) {
				t.Fatal("replaced metadata that already survives publication")
			}
		})
	}
}

func TestUIPublicationRejectsUnrecognizedStagingShim(t *testing.T) {
	root, stage, before := publicationLinkFixture(t, false)
	publicationPnpmFixture(t, stage)
	writeFixture(t, stage, "node_modules/.bin/unrecognized", "#!/bin/sh\nexport NODE_PATH='"+stage+"/node_modules'\n")
	if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err == nil {
		t.Fatal("published a staging-dependent shim with unsupported syntax")
	}
	publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "previous dependency")
	publicationAssertBytes(t, filepath.Join(stage, "node_modules", "dep", "index.js"), "prepared dependency")
}

func TestUIPublicationRejectsUnsupportedPnpmMetadataBeforeMutation(t *testing.T) {
	for _, syntax := range []string{"flow", "multiline", "anchor"} {
		t.Run(syntax, func(t *testing.T) {
			root, stage, before := publicationLinkFixture(t, false)
			store := filepath.Join(stage, "node_modules", ".pnpm")
			encoded, err := json.Marshal(store)
			if err != nil {
				t.Fatal(err)
			}
			data := ""
			switch syntax {
			case "flow":
				data = "{\"packageManager\":\"pnpm@10.11.0\",\"virtualStoreDir\":" + string(encoded) + ",\"layoutVersion\":5}\n"
			case "multiline":
				// A YAML escaped newline does not add characters to the path.
				data = "packageManager: pnpm@10.11.0\nvirtualStoreDir: \"\\\n  " + string(encoded[1:]) + "\n"
			case "anchor":
				data = "packageManager: pnpm@10.11.0\nvirtualStoreDir: &store " + publicationYAMLScalar(t, store) + "\nother: *store\n"
			}
			writeFixture(t, stage, "node_modules/.modules.yaml", data)
			info := publicationFileInfo(t, filepath.Join(stage, "node_modules", ".modules.yaml"))
			if err := publish(root, stage, before, []string{"package.json"}, []string{"node_modules"}); err == nil {
				t.Fatal("published unsupported metadata syntax")
			}
			publicationAssertBytes(t, filepath.Join(root, "node_modules", "dep", "index.js"), "previous dependency")
			path := filepath.Join(stage, "node_modules", ".modules.yaml")
			publicationAssertBytes(t, path, data)
			if !os.SameFile(info, publicationFileInfo(t, path)) {
				t.Fatal("preflight changed the original metadata file")
			}
		})
	}
}

func TestUIPublicationRestoresPnpmMetadataAfterFailure(t *testing.T) {
	for _, phase := range []string{"preparation", "replacement", "source publication"} {
		t.Run(phase, func(t *testing.T) {
			root, stage, before := publicationLinkFixture(t, true)
			metadata, shims := publicationPnpmFixture(t, stage)
			metadataInfo := publicationFileInfo(t, filepath.Join(stage, "node_modules", ".modules.yaml"))
			prepared := publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))
			oldLinks, stageLinks := publicationLinkSnapshot(t, root), publicationLinkSnapshot(t, stage)
			failure := errors.New("controlled pnpm relocation failure")
			operations := publicationOperations{rename: os.Rename, link: createPublicationLink, write: writeSource}
			operations.write = func(dir, name string, data []byte, mode fs.FileMode) error {
				if phase == "preparation" && strings.HasSuffix(name, ".next") || phase == "source publication" && name == "package.json" && string(data) == "prepared manifest" {
					return failure
				}
				return writeSource(dir, name, data, mode)
			}
			operations.rename = func(from, to string) error {
				if phase == "replacement" && strings.HasSuffix(from, ".next") && filepath.Base(to) == ".modules.yaml" {
					return failure
				}
				return os.Rename(from, to)
			}
			if err := publishWithOperations(root, stage, before, []string{"package.json"}, []string{"node_modules"}, operations); !errors.Is(err, failure) {
				t.Fatalf("expected controlled relocation failure, got %v", err)
			}
			publicationAssertRestored(t, root, stage, oldLinks, stageLinks, prepared)
			path := filepath.Join(stage, "node_modules", ".modules.yaml")
			publicationAssertBytes(t, path, metadata)
			if !os.SameFile(metadataInfo, publicationFileInfo(t, path)) {
				t.Fatal("rollback did not restore the original metadata file")
			}
			for name, info := range shims {
				if !os.SameFile(info, publicationFileInfo(t, filepath.Join(stage, filepath.FromSlash(name)))) {
					t.Fatalf("rollback did not restore original shim %s", name)
				}
			}
		})
	}
}

func TestUIPublicationMovesWholePreparedApplication(t *testing.T) {
	for _, failMove := range []bool{false, true} {
		t.Run(map[bool]string{false: "published", true: "failed move"}[failMove], func(t *testing.T) {
			root, stage, _ := publicationLinkFixture(t, true)
			metadata, _ := publicationPnpmFixture(t, stage)
			originalMetadata := publicationFileInfo(t, filepath.Join(stage, "node_modules", ".modules.yaml"))
			prepared := publicationFileInfo(t, filepath.Join(stage, "node_modules", "dep", "index.js"))
			links := publicationLinkSnapshot(t, stage)
			destination := filepath.Join(filepath.Dir(root), "new app $price `tick %PATH% ! &")
			failure := errors.New("controlled whole-application move failure")
			called := false
			err := PublishPreparedApplication(stage, destination, func() error {
				called = true
				if failMove {
					return failure
				}
				return os.Rename(stage, destination)
			})
			if !called {
				t.Fatalf("publication did not reach the prepared move: %v", err)
			}
			if failMove {
				if !errors.Is(err, failure) {
					t.Fatalf("lost the publication failure: %v", err)
				}
				for name, saved := range links {
					path := filepath.Join(stage, filepath.FromSlash(name))
					info, err := os.Lstat(path)
					if err != nil || publicationReadlink(t, path) != saved.target || !os.SameFile(saved.info, info) {
						t.Fatalf("whole-application rollback did not restore %s", name)
					}
				}
				path := filepath.Join(stage, "node_modules", ".modules.yaml")
				publicationAssertBytes(t, path, metadata)
				if !os.SameFile(originalMetadata, publicationFileInfo(t, path)) {
					t.Fatal("whole-application rollback replaced original metadata")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(stage); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("prepared application was not moved: %v", err)
			}
			path := filepath.Join(destination, "node_modules", "dep", "index.js")
			publicationAssertBytes(t, path, "prepared dependency")
			if !os.SameFile(prepared, publicationFileInfo(t, path)) {
				t.Fatal("whole-application publication replaced the prepared payload")
			}
		})
	}
}

func publicationPnpmFixture(t *testing.T, stage string) (string, map[string]fs.FileInfo) {
	t.Helper()
	metadata := "# pnpm-owned metadata\npackageManager: pnpm@10.11.0\nvirtualStoreDir: " + publicationYAMLScalar(t, filepath.Join(stage, "node_modules", ".pnpm")) + "\nstoreDir: " + publicationYAMLScalar(t, filepath.Join(filepath.Dir(stage), "external-store")) + "\nlayoutVersion: 5\n"
	writeFixture(t, stage, "node_modules/.modules.yaml", metadata)
	paths := filepath.Join(stage, "node_modules", ".pnpm", "dep", "node_modules")
	external := filepath.Join(filepath.Dir(stage), "external-node-path")
	shPaths := publicationFixtureWSL(paths) + ":" + publicationFixtureWSL(external)
	nativePaths := paths + string(os.PathListSeparator) + external
	sources := map[string]string{
		"dep-proof":     "#!/bin/sh\nbasedir=$(dirname \"$(echo \"$0\" | sed -e 's,\\\\,/,g')\")\n  export NODE_PATH=\"" + shPaths + ":$NODE_PATH\"\nexec node \"$basedir/../dep/cli.js\" \"$@\"\n",
		"dep-proof.CMD": "@SETLOCAL\r\n  @SET \"NODE_PATH=" + paths + ";" + external + ";%NODE_PATH%\"\r\nnode \"%~dp0/../dep/cli.js\" %*\r\n",
		"dep-proof.ps1": "#!/usr/bin/env pwsh\n$basedir=Split-Path $MyInvocation.MyCommand.Definition -Parent\n$new_node_path=\"" + nativePaths + "\"\n  $new_node_path=\"" + shPaths + "\"\n& node \"$basedir/../dep/cli.js\" $args\n",
	}
	files := map[string]fs.FileInfo{}
	for _, directory := range []string{"node_modules/.bin", "node_modules/.pnpm/consumer/node_modules/.bin"} {
		for file, data := range sources {
			name := directory + "/" + file
			writeFixture(t, stage, name, data)
			path := filepath.Join(stage, filepath.FromSlash(name))
			if err := os.Chmod(path, 0755); err != nil {
				t.Fatal(err)
			}
			files[name] = publicationFileInfo(t, path)
		}
	}
	return metadata, files
}

func publicationFixtureWSL(path string) string {
	if runtime.GOOS != "windows" {
		return path
	}
	path = filepath.ToSlash(path)
	return "/mnt/" + strings.ToLower(path[:1]) + path[2:]
}

func publicationYAMLScalar(t *testing.T, value string) string {
	t.Helper()
	data, err := yaml.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(string(data), "\n")
}

func publicationReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
