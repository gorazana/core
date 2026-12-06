package manifest_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

const targetDeclaration = `{
  "files": [
    {"source": ".stubs/main.go.stub", "destination": "cmd/native/main.go", "template": true},
    {"source": "scripts/run", "destination": "build/native/run", "executable": true}
  ],
  "modes": [
    {"name": "local", "capabilities": ["store.local", "app.embedded", "background", "device"]},
    {"name": "client", "capabilities": ["device"]},
    {"name": "remote-db", "capabilities": ["store.remote", "app.embedded", "background", "device"]},
    {"name": "synced", "capabilities": ["store.local", "app.embedded", "background", "sync", "device"]}
  ]
}`

func targetDocument(t *testing.T, kind, declaration string) string {
	t.Helper()
	encodedKind, err := json.Marshal(kind)
	if err != nil {
		t.Fatal(err)
	}
	input := changed(t, `"kind": "module"`, `"kind": `+string(encodedKind))
	if declaration != "" {
		input = strings.Replace(input, `"schema": 2,`, `"schema": 2, "target": `+declaration+`,`, 1)
	}
	return input
}

func TestTargetDeclarationsRoundTripWithoutDeploymentState(t *testing.T) {
	t.Setenv("CORE_TARGET", "different")
	t.Setenv("CORE_MODE", "different")
	input := targetDocument(t, "target", targetDeclaration)
	assertSchemaAndDecode(t, compileSchema(t), input, true)
	m := decode(t, input)
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var original, encoded map[string]any
	if err := json.Unmarshal([]byte(input), &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(encoded["target"], original["target"]) {
		t.Fatalf("file options or mode capabilities changed: %#v", encoded["target"])
	}
	if again := decode(t, string(raw)); !reflect.DeepEqual(m, again) {
		t.Fatalf("target round trip changed metadata: %#v -> %#v", m, again)
	}
}

func TestTargetPresenceModesAndCapabilities(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		name, kind, declaration string
		valid                   bool
	}{
		{"no file publications", "target", `{"modes":[{"name":"client","capabilities":["device"]}]}`, true},
		{"explicit empty files", "target", `{"files":[],"modes":[{"name":"client","capabilities":["device"]}]}`, true},
		{"empty capability set", "target", `{"modes":[{"name":"minimal","capabilities":[]}]}`, true},
		{"no combination policy", "target", `{"modes":[{"name":"mixed","capabilities":["store.local","store.remote"]}]}`, true},
		{"ordinary module", "module", "", true},
		{"target missing declaration", "target", "", false},
		{"wrong kind", "module", targetDeclaration, false},
		{"empty wrong kind", "module", `{}`, false},
		{"null section", "target", `null`, false},
		{"empty section", "target", `{}`, false},
		{"no modes", "target", `{"files":[]}`, false},
		{"empty modes", "target", `{"modes":[]}`, false},
		{"null modes", "target", `{"modes":null}`, false},
		{"bad mode name", "target", `{"modes":[{"name":"Remote","capabilities":[]}]}`, false},
		{"missing capabilities", "target", `{"modes":[{"name":"client"}]}`, false},
		{"null capabilities", "target", `{"modes":[{"name":"client","capabilities":null}]}`, false},
		{"unknown capability", "target", `{"modes":[{"name":"client","capabilities":["database"]}]}`, false},
		{"capability case", "target", `{"modes":[{"name":"client","capabilities":["Device"]}]}`, false},
		{"duplicate capability", "target", `{"modes":[{"name":"client","capabilities":["device","device"]}]}`, false},
		{"string capability list", "target", `{"modes":[{"name":"client","capabilities":"device"}]}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertSchemaAndDecode(t, schema, targetDocument(t, tc.kind, tc.declaration), tc.valid)
		})
	}
}

func targetWithFiles(files string) string {
	return `{"files":` + files + `,"modes":[{"name":"client","capabilities":["device"]}]}`
}

func TestTargetFilePathsKeepPublicationBoundaries(t *testing.T) {
	schema := compileSchema(t)
	for _, tc := range []struct {
		name, source, destination string
		valid                     bool
	}{
		{"command", "nonexistent/main.go.stub", "cmd/native/main.go", true},
		{"config", "config.go.stub", "config/native.go", true},
		{"internal", ".templates/native.go", "internal/native/init.go", true},
		{"build", "run", "build/native/run", true},
		{"docs", "guide.md", "docs/native/guide.md", true},
		{"native guide", "guide.md", "NATIVE.md", true},
		{"wails", "wails.json", "wails.json", true},
		{"taskfile", "task.yml", "Taskfile.yml", true},
		{"named taskfile", "task.yml", "Taskfile.native.yml", true},
		{"hidden source", ".stub", "cmd/native/main.go", true},
		{"space source filename", " ", "cmd/native/main.go", true},
		{"separator source filename", "\u2028", "cmd/native/main.go", true},
		{"line separator filename", "stubs/main.go", "cmd/native\u2028/main.go", true},
		{"paragraph separator filename", "stubs/main.go", "cmd/native\u2029/main.go", true},
		{"parent after unicode separator", "stubs\u2028/../main.go", "cmd/native/main.go", false},
		{"hidden after unicode separator", "stubs/main.go", "cmd/native\u2028/.hidden/main.go", false},
		{"parent source", "../main.go", "cmd/native/main.go", false},
		{"absolute source", "/main.go", "cmd/native/main.go", false},
		{"drive source", "C:/main.go", "cmd/native/main.go", false},
		{"backslash source", `stubs\main.go`, "cmd/native/main.go", false},
		{"source dot", ".", "cmd/native/main.go", false},
		{"source normalization", "stubs/../main.go", "cmd/native/main.go", false},
		{"dependency destination", "main.go", "go.mod", false},
		{"environment destination", "main.go", ".env", false},
		{"bootstrap destination", "main.go", "bootstrap/app.go", false},
		{"runtime data destination", "main.go", "storage/native.db", false},
		{"destination parent", "main.go", "cmd/../main.go", false},
		{"destination absolute", "main.go", "/cmd/native.go", false},
		{"destination hidden component", "main.go", "cmd/.private/main.go", false},
		{"destination directory", "main.go", "cmd", false},
		{"nested taskfile", "task.yml", "Taskfile.native/task.yml", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := json.Marshal([]map[string]any{{"source": tc.source, "destination": tc.destination}})
			if err != nil {
				t.Fatal(err)
			}
			assertSchemaAndDecode(t, schema, targetDocument(t, "target", targetWithFiles(string(files))), tc.valid)
		})
	}
}

func TestTargetFilesKeepThePublicationLimit(t *testing.T) {
	schema := compileSchema(t)
	for _, count := range []int{512, 513} {
		files := make([]map[string]any, count)
		for i := range files {
			files[i] = map[string]any{"source": "shared.stub", "destination": fmt.Sprintf("cmd/native/file%d.go", i)}
		}
		raw, err := json.Marshal(files)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			assertSchemaAndDecode(t, schema, targetDocument(t, "target", targetWithFiles(string(raw))), count == 512)
		})
	}
}

func TestTargetRejectsOverlappingDestinationsAndRepeatedModeNames(t *testing.T) {
	for _, declaration := range []string{
		targetWithFiles(`[{"source":"a","destination":"cmd/native/main.go"},{"source":"b","destination":"cmd/native/main.go"}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native/Main.go"},{"source":"b","destination":"cmd/native/main.go"}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native"},{"source":"b","destination":"cmd/native/main.go"}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native/main.go"},{"source":"b","destination":"cmd/NATIVE"}]`),
		`{"modes":[{"name":"client","capabilities":["device"]},{"name":"client","capabilities":[]}]}`,
	} {
		m, err := manifest.Decode(strings.NewReader(targetDocument(t, "target", declaration)))
		if err == nil || !reflect.DeepEqual(m, manifest.Manifest{}) {
			t.Fatalf("invalid target returned metadata: %#v, %v", m, err)
		}
	}
}

func TestTargetWireIsStrict(t *testing.T) {
	for _, declaration := range []string{
		`{"modes":[{"name":"client","capabilities":[],"extra":false}]}`,
		`{"modes":[{"name":"client","Name":"other","capabilities":[]}]}`,
		`{"modes":[{"name":"client","na\u006de":"other","capabilities":[]}]}`,
		`{"modes":[{"name":"client","capabilities":[]}],"modes":[]}`,
		targetWithFiles(`[{"source":"a","destination":"cmd/native.go","template":"true"}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native.go","executable":null}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native.go","source":"b"}]`),
		targetWithFiles(`[{"source":"a","destination":"cmd/native.go","exec":true}]`),
	} {
		if _, err := manifest.Decode(strings.NewReader(targetDocument(t, "target", declaration))); err == nil {
			t.Fatalf("malformed target accepted: %s", declaration)
		}
	}
}

func TestTargetValuesValidateWithoutMutationOrRuntimeState(t *testing.T) {
	m := decode(t, targetDocument(t, "target", targetDeclaration))
	if m.Target == nil || len(m.Target.Files) != 2 || len(m.Target.Modes) != 4 ||
		m.Target.Files[0].Source != ".stubs/main.go.stub" || !m.Target.Files[0].Template ||
		!m.Target.Files[1].Executable || m.Target.Modes[1].Name != "client" ||
		!reflect.DeepEqual(m.Target.Modes[1].Capabilities, []string{"device"}) {
		t.Fatalf("static target fields were lost: %#v", m.Target)
	}
	m.Kind = "module"
	m.Target.Files[0].Source = "../escape"
	m.Target.Files[1].Destination = m.Target.Files[0].Destination
	m.Target.Modes[0].Name = "Bad"
	m.Target.Modes[1].Capabilities[0] = "unknown"
	before, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	first := manifest.Validate(m)
	if first == nil {
		t.Fatal("independent target errors accepted")
	}
	for _, path := range []string{"manifest.target requires kind target", "target.files[0].source", "target.files[1].destination", "target.modes[0].name", "target.modes[1].capabilities[0]"} {
		if !strings.Contains(first.Error(), path) {
			t.Errorf("missing %s: %v", path, first)
		}
	}
	second := manifest.Validate(m)
	if second == nil || first.Error() != second.Error() {
		t.Fatalf("validation changed between calls: %v then %v", first, second)
	}
	after, err := json.Marshal(m)
	if err != nil || string(before) != string(after) {
		t.Fatalf("target validation mutated input: %s -> %s (%v)", before, after, err)
	}
}
