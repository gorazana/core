package catalogue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func extendedManifest(t *testing.T, fields map[string]any) string {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal([]byte(declarationFixture), &data); err != nil {
		t.Fatal(err)
	}
	for key, value := range fields {
		data[key] = value
	}
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTargetAndSyncManifestMetadata(t *testing.T) {
	input := extendedManifest(t, map[string]any{
		"kind":   "target",
		"target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "stubs/native.go.stub", "destination": "cmd/native/main.go", "template": true, "executable": true}}},
		"sync":   map[string]any{"events": []string{"payroll.updated"}},
	})
	m, err := manifest.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if err := manifest.Validate(m); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"kind":"target"`, `"destination":"cmd/native/main.go"`, `"template":true`, `"executable":true`, `"events":["payroll.updated"]`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("round trip lost %s: %s", want, raw)
		}
	}
}

func TestTargetManifestRejectsUnsafeOrAmbiguousFiles(t *testing.T) {
	for _, destination := range []string{"../outside", "/tmp/outside", "cmd/../main.go", "cmd\\native.go", ".env", "go.mod", "bootstrap/app.go", ".github/workflows/publish.yml", "core/resources/page.tsx"} {
		t.Run(destination, func(t *testing.T) {
			input := extendedManifest(t, map[string]any{"kind": "target", "target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "stubs/app", "destination": destination}}}})
			if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
				t.Fatal("unsafe target destination accepted")
			}
		})
	}
	for name, fields := range map[string]map[string]any{
		"ordinary module":         {"target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "stubs/app", "destination": "cmd/native/main.go"}}}},
		"duplicate destination":   {"kind": "target", "target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "stubs/a", "destination": "cmd/native/main.go"}, map[string]any{"source": "stubs/b", "destination": "cmd/Native/Main.go"}}}},
		"overlapping destination": {"kind": "target", "target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "stubs/a", "destination": "cmd/native"}, map[string]any{"source": "stubs/b", "destination": "cmd/native/main.go"}}}},
		"escaping source":         {"kind": "target", "target": map[string]any{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}}, "files": []any{map[string]any{"source": "../app", "destination": "cmd/native/main.go"}}}},
		"target auto activation":  {"kind": "target", "autoWith": []string{"access", "tenancy"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := manifest.Decode(strings.NewReader(extendedManifest(t, fields))); err == nil {
				t.Fatal("invalid target metadata accepted")
			}
		})
	}
}

func TestSyncManifestRefusesNativeOwnedEntityPolicies(t *testing.T) {
	for _, policy := range []string{"server_wins", "last_write_wins", "manual"} {
		input := extendedManifest(t, map[string]any{"sync": map[string]any{"entities": []any{map[string]any{"key": "notes", "idField": "id", "revisionField": "revision", "conflictPolicy": policy}}}})
		if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
			t.Fatal("native entity policy was accepted as a Core sync declaration")
		}
	}
	for name, entities := range map[string][]any{
		"unknown policy":        {map[string]any{"key": "notes", "idField": "id", "revisionField": "revision", "conflictPolicy": "client_wins"}},
		"same field":            {map[string]any{"key": "notes", "idField": "id", "revisionField": "id", "conflictPolicy": "manual"}},
		"path instead of field": {map[string]any{"key": "notes", "idField": "meta.id", "revisionField": "revision", "conflictPolicy": "manual"}},
		"duplicate entity":      {map[string]any{"key": "notes", "idField": "id", "revisionField": "revision", "conflictPolicy": "manual"}, map[string]any{"key": "notes", "idField": "key", "revisionField": "rev", "conflictPolicy": "server_wins"}},
	} {
		t.Run(name, func(t *testing.T) {
			input := extendedManifest(t, map[string]any{"sync": map[string]any{"entities": entities}})
			if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
				t.Fatal("invalid sync opt-in accepted")
			}
		})
	}
}

func TestTargetManifestRequiresExplicitModes(t *testing.T) {
	for _, target := range []map[string]any{
		{"files": []any{}},
		{"modes": []any{}},
		{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"invented"}}}},
		{"modes": []any{map[string]any{"name": "client", "capabilities": []string{"device"}}, map[string]any{"name": "client", "capabilities": []string{"device"}}}},
	} {
		if _, err := manifest.Decode(strings.NewReader(extendedManifest(t, map[string]any{"kind": "target", "target": target}))); err == nil {
			t.Fatalf("invalid explicit target mode accepted: %#v", target)
		}
	}
}
