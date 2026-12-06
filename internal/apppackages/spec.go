package apppackages

import (
	"fmt"
	"strings"
	"unicode"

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
