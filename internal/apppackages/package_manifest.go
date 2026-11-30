package apppackages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/corecompat"
)

// decodePackageManifest accepts the optional Go package identity carried by
// companion repositories without extending the portable catalogue schema.
// Every other field and its raw value reaches the strict catalogue decoder;
// duplicates are never collapsed through a map. Canonical bytes are returned
// only when publication needs to remove the verified identity envelope.
func decodePackageManifest(raw []byte, modulePath string) (catalogue.Manifest, []byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	opening, err := decoder.Token()
	if err != nil {
		return catalogue.Manifest{}, nil, fmt.Errorf("decode package manifest: %w", err)
	}
	if opening != json.Delim('{') {
		return catalogue.Manifest{}, nil, fmt.Errorf("package manifest must be an object")
	}
	var metadata bytes.Buffer
	metadata.WriteByte('{')
	seen := map[string]bool{}
	hasIdentity, fields := false, 0
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return catalogue.Manifest{}, nil, fmt.Errorf("decode package manifest: %w", err)
		}
		name, ok := token.(string)
		if !ok {
			return catalogue.Manifest{}, nil, fmt.Errorf("package manifest field name must be a string")
		}
		if seen[name] {
			return catalogue.Manifest{}, nil, fmt.Errorf("manifest.%s is a repeated field", name)
		}
		seen[name] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return catalogue.Manifest{}, nil, fmt.Errorf("manifest.%s: %w", name, err)
		}
		if name == "package" {
			trimmed := bytes.TrimSpace(value)
			if len(trimmed) == 0 || trimmed[0] != '"' {
				return catalogue.Manifest{}, nil, fmt.Errorf("manifest.package must be a Go module path string")
			}
			var identity string
			if err := json.Unmarshal(value, &identity); err != nil {
				return catalogue.Manifest{}, nil, fmt.Errorf("manifest.package: %w", err)
			}
			if identity != modulePath {
				return catalogue.Manifest{}, nil, fmt.Errorf("manifest.package %q does not match selected Go module %q", identity, modulePath)
			}
			hasIdentity = true
			continue
		}
		if fields != 0 {
			metadata.WriteByte(',')
		}
		encodedName, _ := json.Marshal(name)
		metadata.Write(encodedName)
		metadata.WriteByte(':')
		metadata.Write(value)
		fields++
	}
	closing, err := decoder.Token()
	if err != nil {
		return catalogue.Manifest{}, nil, fmt.Errorf("decode package manifest: %w", err)
	}
	if closing != json.Delim('}') {
		return catalogue.Manifest{}, nil, fmt.Errorf("package manifest must end with an object")
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return catalogue.Manifest{}, nil, fmt.Errorf("after package manifest: %w", err)
		}
		return catalogue.Manifest{}, nil, fmt.Errorf("package manifest must contain one JSON document")
	}
	metadata.WriteByte('}')
	portable := raw
	if hasIdentity {
		portable = metadata.Bytes()
	}
	manifest, err := catalogue.DecodeManifest(bytes.NewReader(portable))
	if err != nil {
		return catalogue.Manifest{}, nil, err
	}
	if !hasIdentity {
		return manifest, nil, nil
	}
	var canonical bytes.Buffer
	if err := json.Indent(&canonical, portable, "", "  "); err != nil {
		return catalogue.Manifest{}, nil, err
	}
	canonical.WriteByte('\n')
	return manifest, canonical.Bytes(), nil
}

// The app copy is consumed by existing strict catalogue commands. Leave the
// upstream source and ordinary catalogue-only manifests byte-for-byte intact.
// Call this only after recording the copied upstream SourceFiles baseline.
func canonicalizePublishedManifest(root, modulePath string) error {
	path := filepath.Join(root, "module.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, canonical, err := decodePackageManifest(raw, modulePath)
	if err != nil {
		return err
	}
	if canonical == nil {
		return nil
	}
	return os.WriteFile(path, canonical, 0644)
}

// SetCoreRange edits only the range's JSON value, preserving the author's
// formatting, field order and optional package identity envelope.
func SetCoreRange(raw []byte, modulePath, expr string) ([]byte, error) {
	if _, _, err := decodePackageManifest(raw, modulePath); err != nil {
		return nil, err
	}
	if expr == "" {
		return nil, fmt.Errorf("core range is required")
	}
	if err := corecompat.Validate(expr); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(expr)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	if _, err := d.Token(); err != nil {
		return nil, err
	}
	opening := d.InputOffset()
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return nil, err
		}
		if key == "core" {
			end := int(d.InputOffset())
			return bytes.Join([][]byte{raw[:end-len(value)], encoded, raw[end:]}, nil), nil
		}
	}
	return bytes.Join([][]byte{raw[:opening], []byte("\n  \"core\": "), encoded, []byte(","), raw[opening:]}, nil), nil
}
