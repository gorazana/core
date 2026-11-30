package apppackages

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/contracts"
	"golang.org/x/mod/module"
)

const (
	corePath         = "github.com/gorazana/core"
	defenderPath     = "github.com/gorazana/defender"
	tenancyPath      = "github.com/gorazana/tenancy"
	frameworkPath    = "github.com/goravel/framework"
	frameworkVersion = "v1.18.0"
	goVersion        = "1.26.11"
)

type packageSpec struct{ Path, Query string }

func (s packageSpec) String() string { return s.Path + "@" + s.Query }

func parseSpec(input string) (packageSpec, error) {
	path, query, versioned := strings.Cut(input, "@")
	if !versioned {
		query = "latest"
	}
	if query == "" || query == "none" || strings.HasPrefix(query, "-") || strings.Contains(query, "@") ||
		strings.IndexFunc(input, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return packageSpec{}, fmt.Errorf("invalid package specification %q", input)
	}
	switch path {
	case "access", "defender", "gorazana/access", "github.com/gorazana/access":
		path = defenderPath
	case "tenancy":
		path = tenancyPath
	case "native":
		path = "github.com/gorazana/native"
	default:
		if strings.HasPrefix(path, "gorazana/") {
			path = "github.com/" + path
		}
	}
	if path == corePath || path == frameworkPath {
		return packageSpec{}, fmt.Errorf("%s is installed by gorazana install, not an application package", path)
	}
	if err := module.CheckPath(path); err != nil {
		return packageSpec{}, fmt.Errorf("invalid package path %q: %w", path, err)
	}
	return packageSpec{Path: path, Query: query}, nil
}

func dependencySpec(key string) (packageSpec, bool) {
	switch key {
	case "access":
		return packageSpec{Path: defenderPath, Query: "latest"}, true
	case "tenancy":
		return packageSpec{Path: tenancyPath, Query: "latest"}, true
	default:
		return packageSpec{}, false
	}
}

// DependencyOrder returns hard dependencies before their consumers. Optional
// enhancements never add prerequisites. The input is not modified.
func DependencyOrder(manifests map[string]catalogue.Manifest) ([]string, error) {
	keys := make([]string, 0, len(manifests))
	for key := range manifests {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	owners := map[string]string{}
	for _, key := range keys {
		for _, name := range manifests[key].Provides.Bindings {
			if previous, exists := owners[name]; exists && previous != key {
				return nil, fmt.Errorf("binding %s is provided by both %s and %s", name, previous, key)
			}
			owners[name] = key
		}
	}
	state := map[string]uint8{}
	order, stack := []string{}, []string{}
	var visit func(string) error
	visit = func(key string) error {
		switch state[key] {
		case 2:
			return nil
		case 1:
			return fmt.Errorf("module dependency cycle: %s", strings.Join(append(slices.Clone(stack), key), " -> "))
		}
		manifest, exists := manifests[key]
		if !exists {
			return fmt.Errorf("missing required module %q", key)
		}
		state[key] = 1
		stack = append(stack, key)
		dependencies := catalogue.SelectedDependencies(manifest, manifests)
		for _, name := range append(slices.Clone(manifest.Requires.Bindings), manifest.RuntimeRequires...) {
			if owners[name] == "" && contracts.IsSecurityBinding(name) {
				return fmt.Errorf("%s requires security contract %s; add an identity provider in the same command", key, name)
			}
		}
		slices.Sort(dependencies)
		dependencies = slices.Compact(dependencies)
		for _, dependency := range dependencies {
			if err := visit(dependency); err != nil {
				return fmt.Errorf("%s requires %s: %w", key, dependency, err)
			}
		}
		stack = stack[:len(stack)-1]
		state[key] = 2
		order = append(order, key)
		return nil
	}
	for _, key := range keys {
		if err := visit(key); err != nil {
			return nil, err
		}
	}
	return order, nil
}
