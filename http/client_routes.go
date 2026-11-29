package http

import (
	"github.com/gorazana/core/module"
	"strings"
)

// ClientRouteView is a capability endpoint supplied by its owning module.
type ClientRouteView struct {
	Name   string `json:"name"`
	Method string `json:"method"`
	Path   string `json:"path"`
}

func clientRoutesView() map[string]ClientRouteView {
	out := map[string]ClientRouteView{}
	for key, route := range module.ClientRoutes() {
		out[key] = ClientRouteView{Name: route.Name, Method: strings.ToLower(route.Method), Path: route.Path}
	}
	return out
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
