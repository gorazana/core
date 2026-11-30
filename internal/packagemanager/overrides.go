package packagemanager

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"
)

type pnpmConfiguration struct {
	Overrides map[string]string `json:"overrides" yaml:"overrides"`
}

// planPNPMOverrides validates the entire conversion before Record changes any
// files. pnpm 10 reads package.json#pnpm; 11 and later require workspace YAML.
func planPNPMOverrides(root, declaration string, fields []jsonField) (addition string, workspace []byte, err error) {
	var overrides json.RawMessage
	hasPNPM := false
	for _, field := range fields {
		switch field.name {
		case "overrides":
			overrides = field.value
		case "pnpm":
			hasPNPM = true
		}
	}
	if overrides == nil {
		return "", nil, nil
	}
	entries, err := objectFields(overrides)
	if err != nil {
		return "", nil, overrideConversionError("overrides must be an object: %v", err)
	}
	if len(entries) == 0 {
		return "", nil, nil
	}
	if hasPNPM {
		return "", nil, overrideConversionError("package.json already contains pnpm configuration")
	}
	path := filepath.Join(root, "pnpm-workspace.yaml")
	if _, err := os.Lstat(path); err == nil {
		return "", nil, fmt.Errorf("cannot convert npm overrides without overwriting %s; keep the existing configuration and migrate overrides explicitly, or select npm: %w", path, os.ErrExist)
	} else if !os.IsNotExist(err) {
		return "", nil, fmt.Errorf("inspect pnpm workspace before converting npm overrides: %w", err)
	}
	_, version, _ := strings.Cut(declaration, "@")
	major := semver.Major("v" + version)
	if semver.Compare(major, "v10") < 0 {
		return "", nil, overrideConversionError("automatic conversion requires pnpm 10 or later; selected %s", declaration)
	}
	converted := make(map[string]string, len(entries))
	for _, entry := range entries {
		if entry.name == "" || entry.name == "." || strings.TrimSpace(entry.name) != entry.name || strings.ContainsAny(entry.name, ">\r\n") {
			return "", nil, overrideConversionError("unsupported selector %q", entry.name)
		}
		var spec string
		if err := json.Unmarshal(entry.value, &spec); err == nil && spec != "" {
			converted[entry.name] = spec
			continue
		}
		// npm nested overrides can target descendants at any depth. A pnpm
		// parent>child selector targets a direct dependency, so translating
		// arbitrary nested graphs would silently narrow their constraints.
		// The template's known ESLint peer dependency is a direct mapping.
		children, err := objectFields(entry.value)
		if err != nil || entry.name != "eslint-plugin-jsx-a11y" || len(children) != 1 || children[0].name != "eslint" {
			return "", nil, overrideConversionError("override %q is not a flat string or the template's ESLint peer override", entry.name)
		}
		if err := json.Unmarshal(children[0].value, &spec); err != nil || spec == "" {
			return "", nil, overrideConversionError("override %q needs a nonempty ESLint version specifier", entry.name)
		}
		converted[entry.name+">eslint"] = spec
	}
	for _, spec := range converted {
		if strings.HasPrefix(spec, "$") {
			if err := validateOverrideReference(strings.TrimPrefix(spec, "$"), fields); err != nil {
				return "", nil, err
			}
		}
	}
	config := pnpmConfiguration{Overrides: converted}
	if major == "v10" {
		raw, err := json.Marshal(config)
		return `"pnpm": ` + string(raw), nil, err
	}
	workspace, err = yaml.Marshal(config)
	return "", workspace, err
}

func validateOverrideReference(name string, fields []jsonField) error {
	found := false
	for _, field := range fields {
		if field.name != "dependencies" && field.name != "devDependencies" && field.name != "optionalDependencies" {
			continue
		}
		dependencies, err := objectFields(field.value)
		if err != nil {
			return overrideConversionError("%s must be an object to resolve $%s", field.name, name)
		}
		for _, dependency := range dependencies {
			if dependency.name != name {
				continue
			}
			var spec string
			if err := json.Unmarshal(dependency.value, &spec); err != nil || spec == "" {
				return overrideConversionError("direct dependency %q needs a nonempty version specifier", name)
			}
			found = true
		}
	}
	if !found {
		return overrideConversionError("$%s does not reference a direct dependency", name)
	}
	return nil
}

func overrideConversionError(format string, args ...any) error {
	return fmt.Errorf("cannot safely convert npm overrides to pnpm: %s; select npm or migrate the constraints into pnpm configuration explicitly", fmt.Sprintf(format, args...))
}

func createPNPMWorkspace(path string, raw []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return fmt.Errorf("create pnpm workspace without overwriting existing configuration: %w", err)
	}
	_, writeErr := file.Write(raw)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return errors.Join(fmt.Errorf("write pnpm workspace: %w", err), os.Remove(path))
	}
	return nil
}
