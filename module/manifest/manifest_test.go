package manifest_test

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

const sampleManifest = `{
  "schema": 2,
  "key": "sample",
  "package": "example.test/sample",
  "version": "1.2.3",
  "core": "^0.7",
  "title": "sample.title",
  "summary": "sample.summary",
  "kind": "module",
  "protected": false,
  "provides": [{"capability": "consumer.reader", "version": "1.2"}],
  "requires": [
    {"capability": "security.permissions", "range": "^1"},
    {"capability": "other.lookup", "range": ">=1.1 <2", "optional": true}
  ],
  "conflicts": [{"capability": "other.reader"}],
  "storage": {"scoped": ["sample_rows"], "installation": []},
  "env": [{"name": "SAMPLE_MODE", "default": false, "secret": false}],
  "ui": {"pages": true, "special": {"react": ["react.custom"]}},
  "sync": {"events": ["sample.item.*"]},
  "licences": ["resources/LICENSE"]
}`

func changed(t *testing.T, old, replacement string) string {
	t.Helper()
	if !strings.Contains(sampleManifest, old) {
		t.Fatalf("fixture does not contain %q", old)
	}
	return strings.Replace(sampleManifest, old, replacement, 1)
}

func decode(t *testing.T, input string) manifest.Manifest {
	t.Helper()
	m, err := manifest.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDecodeFinalMetadata(t *testing.T) {
	m := decode(t, sampleManifest)
	if m.Schema != 2 || m.Key != "sample" || m.Package != "example.test/sample" || m.Version != "1.2.3" || m.Core != "^0.7" {
		t.Fatalf("lost identity: %#v", m)
	}
	if !reflect.DeepEqual(m.Provides, []manifest.Capability{{Capability: "consumer.reader", Version: manifest.APIVersion{Major: 1, Minor: 2}}}) {
		t.Fatalf("consumer-owned capability changed: %#v", m.Provides)
	}
	if len(m.Requires) != 2 || m.Requires[0].Optional || !m.Requires[1].Optional {
		t.Fatalf("requirement optionality changed: %#v", m.Requires)
	}
	if m.Protected || !m.UI.Pages || !reflect.DeepEqual(m.UI.Special["react"], []string{"react.custom"}) {
		t.Fatalf("UI or protection changed: %#v", m)
	}
	if err := manifest.Validate(m); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if got := decode(t, string(raw)); !reflect.DeepEqual(got, m) {
		t.Fatalf("round trip changed metadata:\n%#v\n%#v", m, got)
	}
}

func TestScalarEnvironmentDefaults(t *testing.T) {
	for _, literal := range []string{`false`, `0`, `""`, `null`, `9007199254740993`, `1.25`, `"builtin"`} {
		t.Run(literal, func(t *testing.T) {
			m := decode(t, changed(t, `"default": false`, `"default": `+literal))
			if len(m.Env) != 1 || string(m.Env[0].Default) != literal {
				t.Fatalf("default lost precision/presence: %#v", m.Env)
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			again := decode(t, string(raw))
			if string(again.Env[0].Default) != literal {
				t.Fatalf("round-trip default = %s, want %s", again.Env[0].Default, literal)
			}
		})
	}
	m := decode(t, changed(t, `"default": false, `, ""))
	if len(m.Env) != 1 || m.Env[0].Default != nil {
		t.Fatalf("omitted default acquired a value: %#v", m.Env)
	}
	raw, err := json.Marshal(m.Env)
	if err != nil || strings.Contains(string(raw), `"default"`) {
		t.Fatalf("omitted default was emitted: %s (%v)", raw, err)
	}
}

type failedReader struct{ err error }

func (r failedReader) Read([]byte) (int, error) { return 0, r.err }

type finalErrorReader struct {
	data []byte
	err  error
}

func (r *finalErrorReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}

func TestDecodePreservesErrorAlongsideFinalBytes(t *testing.T) {
	want := errors.New("last read failed")
	for name, input := range map[string]string{
		"complete document": sampleManifest,
		"partial document":  `{"schema": 2,`,
	} {
		t.Run(name, func(t *testing.T) {
			m, err := manifest.Decode(&finalErrorReader{data: []byte(input), err: want})
			if !errors.Is(err, want) {
				t.Fatalf("error = %v, want wrapped final-read error", err)
			}
			if !reflect.DeepEqual(m, manifest.Manifest{}) {
				t.Fatalf("failed reader returned partial metadata: %#v", m)
			}
		})
	}
}

func TestDecodePreservesReaderErrors(t *testing.T) {
	want := errors.New("source stopped")
	for name, reader := range map[string]io.Reader{
		"before input":   failedReader{want},
		"partial input":  io.MultiReader(strings.NewReader(`{"schema": 2,`), failedReader{want}),
		"after document": io.MultiReader(strings.NewReader(sampleManifest), failedReader{want}),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := manifest.Decode(reader); !errors.Is(err, want) {
				t.Fatalf("error = %v, want wrapped source error", err)
			}
		})
	}
}

func TestValidateDoesNotMutateOrAccumulate(t *testing.T) {
	m := decode(t, sampleManifest)
	if len(m.Provides) != 1 || len(m.Env) != 1 {
		t.Fatal("fixture declarations were not decoded")
	}
	before := decode(t, sampleManifest)
	for _, value := range []*manifest.Manifest{&m, &before} {
		value.Key = "x"
		value.Provides[0].Version = manifest.APIVersion{Major: -1}
		value.Env[0].Name = "lowercase"
	}
	first := manifest.Validate(m)
	if first == nil {
		t.Fatal("independent invalid values accepted")
	}
	for _, path := range []string{"manifest.key", "manifest.provides[0].version", "manifest.env[0].name"} {
		if !strings.Contains(first.Error(), path) {
			t.Errorf("missing %s from %v", path, first)
		}
	}
	second := manifest.Validate(m)
	if second == nil || second.Error() != first.Error() {
		t.Fatalf("validation changed between calls: %v then %v", first, second)
	}
	if !reflect.DeepEqual(before, m) {
		t.Fatalf("validation mutated input: %#v -> %#v", before, m)
	}
}
