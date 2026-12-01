package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNewUIPublicationRelocatesPreparedDependency(t *testing.T) {
	stagingParent, source, destination := newUIPublicationFixture(t)
	if err := publishNewUIApplication(source, destination); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(stagingParent); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(destination, "node_modules", "@gorazana", "ui-react", "index.js")
	data, err := os.ReadFile(index)
	if err != nil || string(data) != "module.exports = 'prepared kit';\n" {
		t.Fatalf("published app lost its prepared kit after outer staging cleanup: %q, %v", data, err)
	}
	if _, err := os.Lstat(source); !os.IsNotExist(err) {
		t.Fatalf("staged application still exists: %v", err)
	}
	if marker, err := os.ReadFile(filepath.Join(destination, "application.txt")); err != nil || string(marker) != "verified application" {
		t.Fatalf("published app changed prepared source: %q, %v", marker, err)
	}
}

func TestNewUIPublicationPreservesDestinationAndPreparedStage(t *testing.T) {
	for _, kind := range []string{"directory", "file"} {
		t.Run(kind, func(t *testing.T) {
			_, source, destination := newUIPublicationFixture(t)
			marker := destination
			if kind == "directory" {
				if err := os.Mkdir(destination, 0755); err != nil {
					t.Fatal(err)
				}
				marker = filepath.Join(destination, "keep.txt")
			}
			if err := os.WriteFile(marker, []byte("another owner's data"), 0600); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(source, "node_modules", "@gorazana", "ui-react")
			originalTarget, err := os.Readlink(link)
			if err != nil {
				t.Fatal(err)
			}
			original, err := os.Lstat(link)
			if err != nil || !os.SameFile(original, original) {
				t.Fatalf("capture prepared link: %v", err)
			}
			if err := publishNewUIApplication(source, destination); err == nil || !strings.Contains(err.Error(), "destination appeared") {
				t.Fatalf("destination conflict was lost: %v", err)
			}
			if data, err := os.ReadFile(marker); err != nil || string(data) != "another owner's data" {
				t.Fatalf("destination data was changed: %q, %v", data, err)
			}
			target, err := os.Readlink(link)
			if err != nil || target != originalTarget {
				t.Fatalf("failed publication did not restore the staged link: %q, %v", target, err)
			}
			restored, err := os.Lstat(link)
			if err != nil || !os.SameFile(original, restored) {
				t.Fatalf("failed publication replaced the staged link identity: %v", err)
			}
			if data, err := os.ReadFile(filepath.Join(link, "index.js")); err != nil || string(data) != "module.exports = 'prepared kit';\n" {
				t.Fatalf("failed publication damaged staged dependency: %q, %v", data, err)
			}
		})
	}
}

func newUIPublicationFixture(t *testing.T) (stagingParent, source, destination string) {
	t.Helper()
	base := t.TempDir()
	stagingParent = filepath.Join(base, ".gorazana-new-ui-fixture")
	source = filepath.Join(stagingParent, "app with spaces")
	destination = filepath.Join(base, "app with spaces")
	dependency := filepath.Join(source, "node_modules", ".pnpm", "ui-react", "node_modules", "@gorazana", "ui-react")
	for path, content := range map[string]string{
		filepath.Join(source, "application.txt"): "verified application",
		filepath.Join(source, "package.json"):    "{\"name\":\"fixture\",\"private\":true}\n",
		filepath.Join(dependency, "index.js"):    "module.exports = 'prepared kit';\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(source, "node_modules", "@gorazana", "ui-react")
	if err := os.MkdirAll(filepath.Dir(link), 0755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		cmd := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", "New-Item -ItemType Junction -Path $env:GORAZANA_NEW_LINK -Target $env:GORAZANA_NEW_TARGET -ErrorAction Stop | Out-Null")
		cmd.Env = append(os.Environ(), "GORAZANA_NEW_LINK="+link, "GORAZANA_NEW_TARGET="+dependency)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("create fixture junction: %v\n%s", err, output)
		}
	} else if err := os.Symlink(dependency, link); err != nil {
		t.Fatal(err)
	}
	return stagingParent, source, destination
}
