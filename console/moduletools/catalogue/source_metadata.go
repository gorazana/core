package catalogue

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"reflect"
	"strconv"

	"golang.org/x/mod/semver"
)

// ReadCoreBindings reads the target product's reviewed declarations. A
// bootstrap test compares these with its configured providers; no arbitrary
// framework-prefixed binding is accepted as available.
func ReadCoreBindings(root string) (map[string]bool, error) {
	raw, err := readInventoryFile(root, "core/console/moduletools/catalogue/core-bindings.json")
	if err != nil {
		return nil, err
	}
	type declaration struct {
		Schema   int      `json:"schema"`
		Bindings []string `json:"bindings"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := validateJSONValue(decoder, reflect.TypeFor[declaration](), "coreBindings", false); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, fmt.Errorf("core binding metadata must contain one JSON document")
	}
	var data declaration
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if data.Schema != 1 {
		return nil, fmt.Errorf("core binding metadata schema must be 1")
	}
	result := map[string]bool{}
	for _, binding := range data.Bindings {
		if result[binding] {
			return nil, fmt.Errorf("core binding metadata repeats %q", binding)
		}
		result[binding] = true
	}
	return result, nil
}

// ReadStarterVersion reads a literal compatibility constant from the target
// source. An older precompiled checker must not substitute its own version.
func ReadStarterVersion(root string) (string, error) {
	raw, err := readInventoryFile(root, "core/module/version.go")
	if err != nil {
		return "", err
	}
	file, err := parser.ParseFile(token.NewFileSet(), "core/module/version.go", raw, 0)
	if err != nil {
		return "", fmt.Errorf("parse starter compatibility version: %w", err)
	}
	var found string
	for _, declaration := range file.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for index, name := range value.Names {
				if name.Name != "StarterVersion" {
					continue
				}
				if found != "" || index >= len(value.Values) {
					return "", fmt.Errorf("StarterVersion must be one explicit string constant")
				}
				literal, ok := value.Values[index].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return "", fmt.Errorf("StarterVersion must be an explicit string constant")
				}
				found, err = strconv.Unquote(literal.Value)
				if err != nil || !semver.IsValid("v"+found) || !versionPattern.MatchString(found) {
					return "", fmt.Errorf("StarterVersion must be a full semantic version")
				}
			}
		}
	}
	if found == "" {
		return "", fmt.Errorf("core/module/version.go does not declare StarterVersion")
	}
	return found, nil
}
