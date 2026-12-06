package module

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/kernel/errs"
)

// NamedRoute is one named route and its actual contributing owner.
type NamedRoute struct {
	Name   string   `json:"name"`
	Owner  string   `json:"owner"`
	Method string   `json:"method"`
	Path   string   `json:"path"`
	Params []string `json:"params"`
}

// Params supplies path parameter values for a named route.
type Params map[string]string

var (
	routeNamePart  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	routePath      = regexp.MustCompile(`^/[A-Za-z0-9._~{}/-]*$`)
	routeParameter = regexp.MustCompile(`\{([^{}/]+)\}`)
)

func (r *Registry) collectNamedRoutes(infos []contractshttp.Info) {
	for _, info := range infos {
		if info.Name == "" {
			continue
		}
		method := strings.ToUpper(info.Method)
		if method == "GET|HEAD" {
			method = "GET"
		}
		key := routeKey(method, info.Path)
		owned, known := r.boot.routes[key]
		parts := strings.Split(info.Name, ".")
		if !known || len(parts) < 2 || parts[0] != owned.owner {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.foreign_name", fmt.Sprintf("route %q has no matching registered owner", info.Name), nil))
			continue
		}
		valid := true
		for _, part := range parts {
			valid = valid && routeNamePart.MatchString(part)
		}
		switch method {
		case "GET", "POST", "PUT", "PATCH", "DELETE":
		default:
			valid = false
		}
		pattern := canonicalRoutePath(info.Path)
		valid = valid && routePath.MatchString(pattern) && !strings.ContainsAny(routeParameter.ReplaceAllString(pattern, ""), "{}")
		named := NamedRoute{Name: info.Name, Owner: owned.owner, Method: method, Path: pattern, Params: []string{}}
		for _, match := range routeParameter.FindAllStringSubmatch(pattern, -1) {
			if !routeNamePart.MatchString(match[1]) || slices.Contains(named.Params, match[1]) {
				valid = false
			}
			named.Params = append(named.Params, match[1])
		}
		if !valid {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.invalid_name", fmt.Sprintf("route %q has invalid name, method or parameters", info.Name), nil))
			continue
		}
		if previous, exists := r.boot.named[info.Name]; exists && (previous.Method != named.Method || previous.Path != named.Path || previous.Owner != named.Owner) {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.duplicate_name", fmt.Sprintf("duplicate route name %q", info.Name), nil))
			continue
		}
		r.boot.named[info.Name] = named
	}
}

// NamedRoutes returns independent route metadata sorted by name. Callers that
// publish client routes select only the names declared through ui.RouteKeys.
func (r *Registry) NamedRoutes() ([]NamedRoute, error) {
	if r == nil {
		return nil, unavailable()
	}
	s := r.frozen.Load()
	if s == nil || r.Err() != nil {
		return nil, unavailable()
	}
	named := make([]NamedRoute, 0, len(s.named))
	for _, route := range s.named {
		route.Params = slices.Clone(route.Params)
		named = append(named, route)
	}
	sort.Slice(named, func(i, j int) bool { return named[i].Name < named[j].Name })
	return named, nil
}

// NamedRoute resolves one named route without exposing the registry's slices.
func (r *Registry) NamedRoute(name string) (NamedRoute, error) {
	if r == nil {
		return NamedRoute{}, unavailable()
	}
	s := r.frozen.Load()
	if s == nil || r.Err() != nil {
		return NamedRoute{}, unavailable()
	}
	named, ok := s.named[name]
	if !ok {
		return NamedRoute{}, errs.New(errs.NotFound, "core.routes.unknown_name", "core.routes.unknown_name")
	}
	named.Params = slices.Clone(named.Params)
	return named, nil
}

// Build substitutes every required path parameter with its escaped value and
// appends an encoded query. Missing or unknown parameters return Invalid.
func (n NamedRoute) Build(params Params, query url.Values) (string, error) {
	for key := range params {
		if !slices.Contains(n.Params, key) {
			return "", errs.New(errs.Invalid, "core.routes.invalid_parameters", "core.routes.invalid_parameters")
		}
	}
	missing := false
	pattern := routeParameter.ReplaceAllStringFunc(n.Path, func(token string) string {
		value, ok := params[token[1:len(token)-1]]
		if !ok || value == "" {
			missing = true
			return token
		}
		return url.PathEscape(value)
	})
	if missing {
		return "", errs.New(errs.Invalid, "core.routes.invalid_parameters", "core.routes.invalid_parameters")
	}
	if encoded := query.Encode(); encoded != "" {
		pattern += "?" + encoded
	}
	return pattern, nil
}
