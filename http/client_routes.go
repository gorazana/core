package http

import (
	"fmt"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
	"regexp"
	"strings"
)

var clientRouteKey = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$`)

// ClientRoutes resolves explicit semantic route keys from one finalized
// application. The owner that exposes a route must be its actual registrant.
func ClientRoutes(app foundation.Application) (map[string]module.NamedRoute, error) {
	r, err := module.Of(app)
	if err != nil {
		return nil, err
	}
	named, err := r.NamedRoutes()
	if err != nil {
		return nil, err
	}
	routes := make(map[string]module.NamedRoute, len(named))
	for _, route := range named {
		routes[route.Name] = route
	}
	out := map[string]module.NamedRoute{}
	for _, contribution := range r.Contributions(ui.RouteKeys.Name()) {
		key, ok := contribution.Item.(ui.RouteKey)
		if !ok || !clientRouteKey.MatchString(key.Key) {
			return nil, errs.Wrap(fmt.Errorf("invalid UI route key from %s", contribution.Owner), errs.Invalid, "core.ui.invalid_route_key")
		}
		route, found := routes[key.Route]
		if !found || route.Owner != contribution.Owner {
			return nil, errs.Wrap(fmt.Errorf("UI route key %s from %s does not reference its owned route %s", key.Key, contribution.Owner, key.Route), errs.Invalid, "core.ui.invalid_route_key")
		}
		out[key.Key] = route
	}
	return out, nil
}

// ClientRouteView is a capability endpoint supplied by its owning module.
type ClientRouteView struct {
	Name   string `json:"name"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

func clientRoutesView(app foundation.Application) (map[string]ClientRouteView, error) {
	out := map[string]ClientRouteView{}
	routes, err := ClientRoutes(app)
	if err != nil {
		return nil, err
	}
	for key, route := range routes {
		out[key] = ClientRouteView{Name: route.Name, Method: strings.ToLower(route.Method), Path: route.Path}
	}
	return out, nil
}

// clientSearchRoutes keeps the shell's search capability in step with the
// installed owner's named routes, including a changed path or omitted module.
func clientSearchRoutes(routes map[string]module.NamedRoute) *ShellSearch {
	page, pageOK := routes["search.page"]
	palette, paletteOK := routes["search.palette"]
	if !pageOK || !paletteOK || page.Method != "GET" || palette.Method != "GET" {
		return nil
	}
	pageURL, err := page.Build(nil, nil)
	if err != nil {
		return nil
	}
	paletteURL, err := palette.Build(nil, nil)
	if err != nil {
		return nil
	}
	return &ShellSearch{URL: pageURL, API: paletteURL}
}
