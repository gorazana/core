package catalogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
)

// DefaultUIKit is the kit published by the current application installer.
// Other kit declarations may be carried in metadata but are not installable yet.
const DefaultUIKit = "react"

var (
	uiKitPattern  = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	uiPagePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*(/[A-Za-z][A-Za-z0-9_-]*)*$`)
)

func validateUI(ui map[string][]string) error {
	for _, kit := range slices.Sorted(maps.Keys(ui)) {
		if !uiKitPattern.MatchString(kit) {
			return fmt.Errorf("manifest.ui kit %q must be a lowercase identifier", kit)
		}
		if ui[kit] == nil {
			return fmt.Errorf("manifest.ui[%q] must be an array, not null", kit)
		}
		seen := map[string]bool{}
		for _, page := range ui[kit] {
			if !uiPagePattern.MatchString(page) {
				return fmt.Errorf("manifest.ui[%q] page %q must be a slash-separated logical page name without an extension", kit, page)
			}
			if seen[page] {
				return fmt.Errorf("manifest.ui[%q] repeats %q", kit, page)
			}
			seen[page] = true
		}
	}
	return nil
}

// DecodeManifestUI reads the optional UI declaration from a package manifest.
// It accepts older compact envelopes while enforcing the same UI wire shape as
// DecodeManifest, including duplicate and incorrectly cased UI fields. Other
// fields remain the responsibility of the caller's package metadata reader.
func DecodeManifestUI(reader io.Reader) (map[string][]string, error) {
	decoder := json.NewDecoder(reader)
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	if token != json.Delim('{') {
		return nil, fmt.Errorf("manifest must be an object")
	}
	var ui map[string][]string
	seen := false
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := token.(string)
		if !ok {
			return nil, fmt.Errorf("manifest field must be a string")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return nil, err
		}
		if !strings.EqualFold(name, "ui") {
			continue
		}
		if name != "ui" {
			return nil, fmt.Errorf("manifest.%s must be spelled ui", name)
		}
		if seen {
			return nil, fmt.Errorf("manifest.ui is a repeated field")
		}
		seen = true
		shape := json.NewDecoder(bytes.NewReader(raw))
		if err := validateJSONValue(shape, reflect.TypeFor[map[string][]string](), "manifest.ui", false); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &ui); err != nil {
			return nil, err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("manifest must contain one JSON document")
	}
	if err := validateUI(ui); err != nil {
		return nil, err
	}
	return ui, nil
}

// CheckUIFiles validates a module for the selected kit before installation.
// Omitted legacy metadata remains compatible with React. An explicit kit entry
// with no pages requires no files. React special page names map directly to
// ui/react/<name>.tsx, including nested names; symlinks are never followed.
// Returned paths are module-relative so callers that copy a tracked subset can
// also require these files to be present in that subset.
func CheckUIFiles(root string, ui map[string][]string, kit string) ([]string, error) {
	if kit != DefaultUIKit {
		return nil, fmt.Errorf("unsupported selected UI kit %q", kit)
	}
	if err := validateUI(ui); err != nil {
		return nil, err
	}
	files := []string{}
	if ui == nil {
		return files, nil
	}
	pages, supported := ui[kit]
	if !supported {
		return nil, fmt.Errorf("module does not support selected UI kit %q", kit)
	}
	if len(pages) == 0 {
		return files, nil
	}
	absolute, err := inventoryRoot(root)
	if err != nil {
		return nil, err
	}
	for _, page := range pages {
		file := "ui/" + kit + "/" + page + ".tsx"
		info, err := inventoryPathInfo(absolute, file)
		if err != nil {
			return nil, fmt.Errorf("special page %q for UI kit %q requires %s: %w", page, kit, file, err)
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("special page %q for UI kit %q requires a regular file at %s", page, kit, file)
		}
		files = append(files, file)
	}
	return files, nil
}
