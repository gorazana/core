package packagemanager

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type dependencyLockEdit struct{ before, after []byte }

// Core imports @inertiajs/core directly. npm happens to hoist the dependency
// of @inertiajs/react, while pnpm correctly requires a direct declaration.
// Promote only the already locked selection; do not resolve a new version or
// replace an application's explicit dependency choice.
func prepareCoreImportDependency(root string, manifest []byte) ([]byte, *dependencyLockEdit, error) {
	const dependency = "@inertiajs/core"
	fields, err := objectFields(manifest)
	if err != nil {
		return nil, nil, err
	}
	var dependencies jsonField
	var react string
	for _, field := range fields {
		if field.name != "dependencies" && field.name != "devDependencies" && field.name != "optionalDependencies" {
			continue
		}
		members, err := objectFields(field.value)
		if err != nil {
			return nil, nil, fmt.Errorf("package.json %s: %w", field.name, err)
		}
		for _, item := range members {
			if item.name == dependency {
				return manifest, nil, nil
			}
			if field.name == "dependencies" && item.name == "@inertiajs/react" {
				if err := json.Unmarshal(item.value, &react); err != nil || react == "" {
					return nil, nil, fmt.Errorf("package.json needs a valid @inertiajs/react dependency")
				}
				dependencies = field
			}
		}
	}
	if react == "" {
		return manifest, nil, nil
	}
	failure := func(err error) ([]byte, *dependencyLockEdit, error) {
		return nil, nil, fmt.Errorf("cannot declare the Core import %s from package-lock.json: %w; restore the matching Core template lockfile or declare this dependency explicitly before recording the package manager", dependency, err)
	}
	lockPath := filepath.Join(root, "package-lock.json")
	info, err := os.Lstat(lockPath)
	if err != nil {
		return failure(err)
	}
	if !info.Mode().IsRegular() {
		return failure(fmt.Errorf("lockfile must be a regular file"))
	}
	lock, err := os.ReadFile(lockPath)
	if err != nil {
		return failure(err)
	}
	packages, err := requiredJSONField(lock, "packages")
	if err != nil {
		return failure(err)
	}
	app, err := requiredJSONField(packages.value, "")
	if err != nil {
		return failure(err)
	}
	appDependencies, err := requiredJSONField(app.value, "dependencies")
	if err != nil {
		return failure(err)
	}
	lockedReact, err := requiredJSONField(appDependencies.value, "@inertiajs/react")
	if err != nil {
		return failure(err)
	}
	var rootSpec string
	if err := json.Unmarshal(lockedReact.value, &rootSpec); err != nil || rootSpec != react {
		return failure(fmt.Errorf("the lockfile root does not match package.json's @inertiajs/react declaration"))
	}
	version, err := lockedNPMInertiaCore(packages.value)
	if err != nil {
		return failure(err)
	}
	// Adding a root declaration without reinstalling is safe only when the
	// matching root package is already locked. A nested-only selection needs a
	// normal manager install instead of editing the template's lock metadata.
	resolvedCore, err := requiredJSONField(packages.value, "node_modules/@inertiajs/core")
	if err != nil {
		return failure(err)
	}
	var selected struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(resolvedCore.value, &selected); err != nil {
		return failure(err)
	}
	if selected.Version != version {
		return failure(fmt.Errorf("the root lock selection differs from @inertiajs/react's %s dependency", dependency))
	}
	updatedDependencies, err := insertJSONField(dependencies.value, dependency, version)
	if err != nil {
		return failure(err)
	}
	updatedAppDependencies, err := insertJSONField(appDependencies.value, dependency, version)
	if err != nil {
		return failure(err)
	}
	updatedApp := replaceJSONValue(app.value, appDependencies, updatedAppDependencies)
	updatedPackages := replaceJSONValue(packages.value, app, updatedApp)
	updatedLock := replaceJSONValue(lock, packages, updatedPackages)
	return replaceJSONValue(manifest, dependencies, updatedDependencies), &dependencyLockEdit{lock, updatedLock}, nil
}

func requiredJSONField(raw []byte, name string) (jsonField, error) {
	fields, err := objectFields(raw)
	if err != nil {
		return jsonField{}, err
	}
	for _, field := range fields {
		if field.name == name {
			return field, nil
		}
	}
	return jsonField{}, fmt.Errorf("missing JSON field %q", name)
}

func replaceJSONValue(raw []byte, field jsonField, value []byte) []byte {
	result := make([]byte, 0, len(raw)-len(field.value)+len(value))
	result = append(result, raw[:field.start]...)
	result = append(result, value...)
	return append(result, raw[field.end:]...)
}

func insertJSONField(raw []byte, name, value string) ([]byte, error) {
	fields, err := objectFields(raw)
	if err != nil {
		return nil, err
	}
	for _, field := range fields {
		if field.name == name {
			return nil, fmt.Errorf("lockfile already declares %s but package.json does not", name)
		}
	}
	opening := bytes.IndexByte(raw, '{') + 1
	spaceEnd := opening
	for spaceEnd < len(raw) && strings.ContainsRune(" \t\r\n", rune(raw[spaceEnd])) {
		spaceEnd++
	}
	quotedName, _ := json.Marshal(name)
	quotedValue, _ := json.Marshal(value)
	insert := append(bytes.Clone(raw[opening:spaceEnd]), quotedName...)
	insert = append(insert, ':', ' ')
	insert = append(insert, quotedValue...)
	if len(fields) > 0 {
		insert = append(insert, ',')
	}
	result := append(bytes.Clone(raw[:opening]), insert...)
	return append(result, raw[opening:]...), nil
}
