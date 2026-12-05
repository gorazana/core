package upgradepkg

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// SetCoreRange validates a historical or current manifest and changes only the
// range's JSON value. Formatting, field order and every other byte stay intact.
// Historical decoding is confined to this upgrade package.
func SetCoreRange(raw []byte, packagePath, expr string) ([]byte, error) {
	root, err := parseManifestJSON(raw)
	if err != nil {
		return nil, err
	}
	schema, err := manifestSchema(root)
	if err != nil {
		return nil, err
	}
	switch schema {
	case "1":
		_, err = decodeHistorical(raw, root, packagePath)
	case "2":
		_, err = decodeCurrentManifest(raw, packagePath)
	default:
		err = fmt.Errorf("manifest.schema %s is unsupported", schema)
	}
	if err != nil {
		return nil, err
	}
	if expr == "" {
		return nil, fmt.Errorf("core range is required")
	}
	if _, err := module.ParseRange(expr); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(expr)
	if err != nil {
		return nil, err
	}
	var updated []byte
	if value := root.at("core"); value != nil {
		updated = bytes.Join([][]byte{raw[:value.start], encoded, raw[value.end:]}, nil)
	} else {
		opening := root.start + 1
		updated = bytes.Join([][]byte{raw[:opening], []byte("\n  \"core\": "), encoded, []byte(","), raw[opening:]}, nil)
	}
	if schema == "2" {
		if _, err := decodeCurrentManifest(updated, packagePath); err != nil {
			return nil, fmt.Errorf("updated manifest: %w", err)
		}
	}
	return updated, nil
}

func decodeCurrentManifest(raw []byte, packagePath string) (manifest.Manifest, error) {
	if err := validatePackageIdentity(packagePath); err != nil {
		return manifest.Manifest{}, err
	}
	m, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return manifest.Manifest{}, err
	}
	if m.Package != packagePath {
		return manifest.Manifest{}, fmt.Errorf("manifest.package %q does not match selected Go module %q", m.Package, packagePath)
	}
	return m, nil
}

// HistoricalIdentity reads a schema-1 manifest for application upgrade planning.
// The application installer must not use the historical declaration as a
// runtime manifest or derive storage, permission or capability metadata from it.
func HistoricalIdentity(raw []byte, packagePath string) (key, version string, err error) {
	root, err := parseManifestJSON(raw)
	if err != nil {
		return "", "", err
	}
	schema, err := manifestSchema(root)
	if err != nil {
		return "", "", err
	}
	if schema != "1" {
		return "", "", fmt.Errorf("historical manifest schema must be 1")
	}
	old, err := decodeHistorical(raw, root, packagePath)
	if err != nil {
		return "", "", err
	}
	return old.Key, old.Version, nil
}
