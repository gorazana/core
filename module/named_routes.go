package module

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
)

// Named routes (RS-01). A module names a route with Goravel's own
// Action.Name, using its module key as the first segment:
//
//	r.Get("/numbering/sequences/{key}", c.Show).Name("numbering.sequences.show")
//
// RegisterRoutes collects every named route once all owners have registered,
// validates it and keeps name, owner, method, path pattern and parameters.
// URL builds a path from a name on the server; `artisan routes:generate`
// writes the same table as typed functions for the owner's React code
// (resources/js/routes.generated.ts). Unnamed routes keep working and are
// simply not generated. Route names are keys like permission names: renaming
// one is a breaking change for the module's pages.

// NamedRoute is one route a module named.
type NamedRoute struct {
	Name   string   `json:"name"`
	Owner  string   `json:"owner"`
	Method string   `json:"method"`
	Path   string   `json:"path"`
	Params []string `json:"params"`
}

// Params are the path parameters of URL.
type Params map[string]string

var (
	routeNamePart  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	routePath      = regexp.MustCompile(`^/[A-Za-z0-9._~{}/-]*$`)
	routeParameter = regexp.MustCompile(`\{([^{}/]+)\}`)
	routeParamName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	namedMethods   = map[string]string{
		contractshttp.MethodGet + "|" + contractshttp.MethodHead: "GET",
		contractshttp.MethodGet:                                  "GET",
		contractshttp.MethodPost:                                 "POST",
		contractshttp.MethodPut:                                  "PUT",
		contractshttp.MethodPatch:                                "PATCH",
		contractshttp.MethodDelete:                               "DELETE",
	}
)

// namedRoute validates one framework route record.
func namedRoute(info contractshttp.Info) (NamedRoute, error) {
	parts := strings.Split(info.Name, ".")
	if len(parts) < 2 {
		return NamedRoute{}, fmt.Errorf("route name %q needs <module>.<name>", info.Name)
	}
	for _, part := range parts {
		if !routeNamePart.MatchString(part) {
			return NamedRoute{}, fmt.Errorf("route name %q: segments are lowercase letters, digits and underscores", info.Name)
		}
	}
	method, ok := namedMethods[info.Method]
	if !ok {
		return NamedRoute{}, fmt.Errorf("route %q: method %s cannot be named", info.Name, info.Method)
	}
	out := NamedRoute{Name: info.Name, Owner: parts[0], Method: method, Path: info.Path, Params: []string{}}
	if !routePath.MatchString(info.Path) {
		return NamedRoute{}, fmt.Errorf("route %q: path %q is not a plain pattern", info.Name, info.Path)
	}
	seen := map[string]bool{}
	for _, match := range routeParameter.FindAllStringSubmatch(info.Path, -1) {
		name := match[1]
		if !routeParamName.MatchString(name) || seen[name] {
			return NamedRoute{}, fmt.Errorf("route %q: invalid or repeated parameter {%s}", info.Name, name)
		}
		seen[name] = true
		out.Params = append(out.Params, name)
	}
	return out, nil
}

// collectNamedRoutes reads the router's named routes after every owner has
// registered. A name's first segment must be a registered owner and, when
// the route's owner was recorded, that owner: a module names only its own
// routes.
func (r *Registry) collectNamedRoutes(router route.Route) error {
	r.named = map[string]NamedRoute{}
	if router == nil {
		return nil
	}
	var errs []string
	for _, info := range router.GetRoutes() {
		if info.Name == "" {
			continue
		}
		named, err := namedRoute(info)
		if err != nil {
			errs = append(errs, err.Error())
			continue
		}
		if _, known := r.owners[named.Owner]; !known {
			errs = append(errs, fmt.Sprintf("route %q: unknown owner %q", named.Name, named.Owner))
			continue
		}
		if recorded := r.routeOwners[named.Path]; recorded != "" && recorded != named.Owner {
			errs = append(errs, fmt.Sprintf("route %q is registered by %s", named.Name, recorded))
			continue
		}
		if previous, duplicate := r.named[named.Name]; duplicate && (previous.Method != named.Method || previous.Path != named.Path) {
			errs = append(errs, fmt.Sprintf("duplicate route name %q", named.Name))
			continue
		}
		r.named[named.Name] = named
	}
	if len(errs) > 0 {
		sort.Strings(errs)
		return fmt.Errorf("named routes: %s", strings.Join(errs, "; "))
	}
	return r.resolveUIRoutes()
}

// NamedRoutes lists the named routes by name.
func (r *Registry) NamedRoutes() []NamedRoute {
	out := make([]NamedRoute, 0, len(r.named))
	for _, n := range r.named {
		n.Params = append([]string{}, n.Params...)
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// NamedRoute returns one named route.
func (r *Registry) NamedRoute(name string) (NamedRoute, bool) {
	n, ok := r.named[name]
	return n, ok
}

// Build fills the pattern's parameters (path-escaped) and appends the
// encoded query. Every parameter is required; unknown ones are refused.
func (n NamedRoute) Build(params Params, query url.Values) (string, error) {
	for key := range params {
		if !containsString(n.Params, key) {
			return "", fmt.Errorf("route %q has no parameter %q", n.Name, key)
		}
	}
	var missing error
	path := routeParameter.ReplaceAllStringFunc(n.Path, func(token string) string {
		key := token[1 : len(token)-1]
		value, ok := params[key]
		if !ok || value == "" {
			missing = fmt.Errorf("route %q needs parameter %q", n.Name, key)
			return token
		}
		return url.PathEscape(value)
	})
	if missing != nil {
		return "", missing
	}
	if encoded := query.Encode(); encoded != "" {
		path += "?" + encoded
	}
	return path, nil
}

func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

// URL is the path of a named route. An unknown name or a missing parameter
// is a programming error and panics, like a missing binding.
func URL(name string, params Params) string {
	return URLWithQuery(name, params, nil)
}

// URLWithQuery is URL with a query string.
func URLWithQuery(name string, params Params, query url.Values) string {
	n, ok := Current().NamedRoute(name)
	if !ok {
		panic(fmt.Sprintf("unknown route name %q", name))
	}
	path, err := n.Build(params, query)
	if err != nil {
		panic(err)
	}
	return path
}

// NamedRoutes lists the application's named routes (after RegisterRoutes).
func NamedRoutes() []NamedRoute { return Current().NamedRoutes() }
