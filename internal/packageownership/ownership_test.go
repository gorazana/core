package packageownership_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/packageownership"
)

const sourceHash = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
const publishedHash = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

func validState() packageownership.State {
	return packageownership.State{Schema: 1, Packages: map[string]packageownership.Record{
		"alpha": {
			ModulePath: "example.com/alpha", Version: "v1.2.3", Name: "Alpha", Group: "platform",
			Files:       map[string]string{"module.json": publishedHash, "nested/README.md": sourceHash},
			SourceFiles: map[string]string{"module.json": sourceHash},
			TargetFiles: map[string]string{"cmd/native/main.go": sourceHash},
		},
	}}
}

func encodeState(t *testing.T, state packageownership.State) []byte {
	t.Helper()
	raw, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return append(raw, '\n')
}

func writeMetadata(t *testing.T, root string, raw []byte) {
	t.Helper()
	filename := filepath.Join(root, packageownership.Path)
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func TestReadPreservesWireAndIndependentBaselines(t *testing.T) {
	root := t.TempDir()
	want := validState()
	raw := encodeState(t, want)
	writeMetadata(t, root, raw)
	got, err := packageownership.Read(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ownership changed: got %#v, want %#v", got, want)
	}
	if !bytes.Equal(encodeState(t, got), raw) {
		t.Fatal("reading changed wire fields or source/publication baselines")
	}
	after, err := os.ReadFile(filepath.Join(root, packageownership.Path))
	if err != nil || !bytes.Equal(after, raw) {
		t.Fatalf("reading rewrote committed metadata: %v", err)
	}
}

func TestReadMissingMetadataIsEmptyAndDoesNotCreateFiles(t *testing.T) {
	for _, where := range []string{"missing root", "missing directory", "missing file"} {
		t.Run(where, func(t *testing.T) {
			root := t.TempDir()
			switch where {
			case "missing root":
				root = filepath.Join(root, "absent")
			case "missing file":
				if err := os.Mkdir(filepath.Join(root, ".gorazana"), 0755); err != nil {
					t.Fatal(err)
				}
			}
			got, err := packageownership.Read(root)
			if err != nil || got.Schema != 1 || got.Packages == nil || len(got.Packages) != 0 {
				t.Fatalf("missing metadata: got %#v, err %v", got, err)
			}
			if _, err := os.Lstat(filepath.Join(root, packageownership.Path)); !os.IsNotExist(err) {
				t.Fatalf("Read created metadata: %v", err)
			}
		})
	}
}

func TestReadKeepsOptionalTargetFiles(t *testing.T) {
	for _, value := range []string{"omitted", "null", "empty"} {
		t.Run(value, func(t *testing.T) {
			root := t.TempDir()
			state := validState()
			record := state.Packages["alpha"]
			record.TargetFiles = nil
			state.Packages["alpha"] = record
			raw := string(encodeState(t, state))
			if value != "omitted" {
				encoded := "null"
				if value == "empty" {
					encoded = "{}"
				}
				raw = strings.Replace(raw, `"modulePath":`, `"targetFiles":`+encoded+`,"modulePath":`, 1)
			}
			writeMetadata(t, root, []byte(raw))
			got, err := packageownership.Read(root)
			if err != nil || len(got.Packages["alpha"].TargetFiles) != 0 {
				t.Fatalf("optional targetFiles rejected: %#v, %v", got, err)
			}
		})
	}
}

func TestReadRejectsInvalidOwnershipValues(t *testing.T) {
	tests := []struct {
		name   string
		change func(*packageownership.State)
	}{
		{"schema", func(s *packageownership.State) { s.Schema = 2 }},
		{"nil packages", func(s *packageownership.State) { s.Packages = nil }},
		{"invalid key", func(s *packageownership.State) {
			s.Packages["Alpha"] = s.Packages["alpha"]
			delete(s.Packages, "alpha")
		}},
		{"one character key", func(s *packageownership.State) {
			s.Packages["a"] = s.Packages["alpha"]
			delete(s.Packages, "alpha")
		}},
		{"reserved key", func(s *packageownership.State) {
			s.Packages["platform"] = s.Packages["alpha"]
			delete(s.Packages, "alpha")
		}},
		{"repeated module", func(s *packageownership.State) { s.Packages["beta"] = s.Packages["alpha"] }},
	}
	recordTests := []struct {
		name   string
		change func(*packageownership.Record)
	}{
		{"invalid group", func(r *packageownership.Record) { r.Group = "MyTeam" }},
		{"reserved group", func(r *packageownership.Record) { r.Group = "core" }},
		{"key equals group", func(r *packageownership.Record) { r.Group = "alpha" }},
		{"invalid module", func(r *packageownership.Record) { r.ModulePath = "../alpha" }},
		{"empty version", func(r *packageownership.Record) { r.Version = "" }},
		{"empty name", func(r *packageownership.Record) { r.Name = "" }},
		{"invalid name", func(r *packageownership.Record) { r.Name = "Alpha-Type" }},
		{"main name", func(r *packageownership.Record) { r.Name = "main" }},
		{"blank name", func(r *packageownership.Record) { r.Name = "_" }},
		{"nil files", func(r *packageownership.Record) { r.Files = nil }},
		{"nil source files", func(r *packageownership.Record) { r.SourceFiles = nil }},
		{"unowned target destination", func(r *packageownership.Record) {
			r.TargetFiles = map[string]string{"bootstrap/modules.go": sourceHash}
		}},
		{"invalid target hash", func(r *packageownership.Record) { r.TargetFiles["cmd/native/main.go"] = "sha256:bad" }},
		{"target case collision", func(r *packageownership.Record) { r.TargetFiles["cmd/native/Main.go"] = sourceHash }},
		{"target ancestor collision", func(r *packageownership.Record) { r.TargetFiles["cmd/native"] = sourceHash }},
	}
	for _, test := range recordTests {
		tests = append(tests, struct {
			name   string
			change func(*packageownership.State)
		}{test.name, func(s *packageownership.State) {
			record := s.Packages["alpha"]
			test.change(&record)
			s.Packages["alpha"] = record
		}})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			state := validState()
			test.change(&state)
			writeMetadata(t, root, encodeState(t, state))
			if _, err := packageownership.Read(root); err == nil {
				t.Fatal("invalid ownership accepted")
			}
		})
	}
}

func TestReadRejectsInvalidFileBaselines(t *testing.T) {
	for _, baseline := range []string{"files", "sourceFiles"} {
		for _, name := range []string{"", ".", "/absolute", "C:relative", "C:/absolute", "//server/share", "../outside", "..", "a/../module.go", "./module.go", "a//b", "a/", "a\nb", `a\b`} {
			t.Run(baseline+"/path/"+name, func(t *testing.T) {
				root := t.TempDir()
				state := validState()
				record := state.Packages["alpha"]
				if baseline == "files" {
					record.Files = map[string]string{name: sourceHash}
				} else {
					record.SourceFiles = map[string]string{name: sourceHash}
				}
				state.Packages["alpha"] = record
				writeMetadata(t, root, encodeState(t, state))
				if _, err := packageownership.Read(root); err == nil {
					t.Fatal("invalid file path accepted")
				}
			})
		}
		for _, hash := range []string{"", "sha256:bad", strings.TrimPrefix(sourceHash, "sha256:"), strings.ToUpper(sourceHash), "sha256:" + strings.Repeat("a", 63), "sha256:" + strings.Repeat("g", 64)} {
			t.Run(baseline+"/hash/"+hash, func(t *testing.T) {
				root := t.TempDir()
				state := validState()
				record := state.Packages["alpha"]
				if baseline == "files" {
					record.Files["module.json"] = hash
				} else {
					record.SourceFiles["module.json"] = hash
				}
				state.Packages["alpha"] = record
				writeMetadata(t, root, encodeState(t, state))
				if _, err := packageownership.Read(root); err == nil {
					t.Fatal("invalid baseline digest accepted")
				}
			})
		}
	}
}

func TestReadRejectsTargetsSharedAcrossPackages(t *testing.T) {
	state := validState()
	second := validState().Packages["alpha"]
	second.ModulePath, second.Name = "example.com/beta", "Beta"
	state.Packages["beta"] = second
	root := t.TempDir()
	writeMetadata(t, root, encodeState(t, state))
	if _, err := packageownership.Read(root); err == nil || !strings.Contains(err.Error(), "overlapping target ownership") {
		t.Fatalf("shared target ownership accepted: %v", err)
	}
}

func TestValidHash(t *testing.T) {
	for _, hash := range []string{sourceHash, publishedHash} {
		if !packageownership.ValidHash(hash) {
			t.Fatalf("canonical digest rejected: %q", hash)
		}
	}
	for _, hash := range []string{"", sourceHash + "\n", sourceHash + " ", " " + sourceHash, strings.ToUpper(sourceHash), "sha512:" + strings.Repeat("a", 64)} {
		if packageownership.ValidHash(hash) {
			t.Fatalf("noncanonical digest accepted: %q", hash)
		}
	}
}

func TestReadFlatPlacementPreservesSourceAndPublicationOwnership(t *testing.T) {
	root := t.TempDir()
	want := validState()
	record := want.Packages["alpha"]
	record.Group = ""
	want.Packages["alpha"] = record
	raw := encodeState(t, want)
	writeMetadata(t, root, raw)
	got, err := packageownership.Read(root)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("flat ownership was not preserved: %#v, %v", got, err)
	}
	after, err := os.ReadFile(filepath.Join(root, packageownership.Path))
	if err != nil || !bytes.Equal(after, raw) {
		t.Fatalf("reading flat ownership changed metadata: %v", err)
	}
}

func TestReadRejectsGroupThatIsAnotherInstalledKey(t *testing.T) {
	root := t.TempDir()
	state := validState()
	alpha := state.Packages["alpha"]
	alpha.Group = "beta"
	state.Packages["alpha"] = alpha
	state.Packages["beta"] = packageownership.Record{
		ModulePath: "example.com/beta", Version: "v1.0.0", Name: "Beta", Group: "",
		Files: map[string]string{}, SourceFiles: map[string]string{},
	}
	writeMetadata(t, root, encodeState(t, state))
	if _, err := packageownership.Read(root); err == nil || !strings.Contains(err.Error(), "installed module key") {
		t.Fatalf("a group that is another installed key was accepted: %v", err)
	}
}

func TestReadRejectsForbiddenTargetDestinations(t *testing.T) {
	for _, name := range []string{"", ".", "../outside", "/tmp/outside", "cmd/../main.go", `cmd\native.go`, "cmd/native:main.go", "cmd/native\x00.go", "cmd/native\n.go", "cmd/.native/main.go", "cmd/.env", "cmd", "cmd/", "cmd//main.go", ".env", "go.mod", "go.sum", "bootstrap/app.go", ".github/workflows/publish.yml", "core/resources/page.tsx", "Taskfile.native.yaml", "wails.JSON"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			state := validState()
			record := state.Packages["alpha"]
			record.TargetFiles = map[string]string{name: sourceHash}
			state.Packages["alpha"] = record
			writeMetadata(t, root, encodeState(t, state))
			if _, err := packageownership.Read(root); err == nil {
				t.Fatalf("persisted unsafe target destination accepted: %q", name)
			}
		})
	}
}
