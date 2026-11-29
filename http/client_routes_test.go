package http

import (
	"testing"

	"github.com/gorazana/core/module"
)

func clientSearchRouteFixture() map[string]module.NamedRoute {
	return map[string]module.NamedRoute{
		"search.page": {
			Name: "search.search.index", Owner: "search", Method: "GET", Path: "/find",
		},
		"search.palette": {
			Name: "search.search.palette", Owner: "search", Method: "GET", Path: "/api/find",
		},
	}
}

func TestClientSearchRoutesUseRenamedPaths(t *testing.T) {
	got := clientSearchRoutes(clientSearchRouteFixture())
	if got == nil || got.URL != "/find" || got.API != "/api/find" {
		t.Fatalf("search destinations = %+v", got)
	}
}

func TestClientSearchRoutesRequireBothRoles(t *testing.T) {
	for _, test := range []struct {
		name   string
		routes map[string]module.NamedRoute
	}{
		{name: "nil roles"},
		{name: "empty roles", routes: map[string]module.NamedRoute{}},
		{name: "core fallback page only", routes: map[string]module.NamedRoute{
			"search.page": {Name: "core.workspace.search.index", Owner: "core", Method: "GET", Path: "/find"},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := clientSearchRoutes(test.routes); got != nil {
				t.Fatalf("unavailable search exposed destinations: %+v", got)
			}
		})
	}
	for _, missing := range []string{"search.page", "search.palette"} {
		t.Run("missing "+missing, func(t *testing.T) {
			routes := clientSearchRouteFixture()
			delete(routes, missing)
			if got := clientSearchRoutes(routes); got != nil {
				t.Fatalf("missing role exposed destinations: %+v", got)
			}
		})
	}
}

func TestClientSearchRoutesRequireGETMethods(t *testing.T) {
	for _, role := range []string{"search.page", "search.palette"} {
		for _, method := range []string{"", "POST", "get"} {
			t.Run(role+"/method="+method, func(t *testing.T) {
				routes := clientSearchRouteFixture()
				named := routes[role]
				named.Method = method
				routes[role] = named
				if got := clientSearchRoutes(routes); got != nil {
					t.Fatalf("unsupported method exposed destinations: %+v", got)
				}
			})
		}
	}
}

func TestClientSearchRoutesRejectRequiredParameters(t *testing.T) {
	for _, role := range []string{"search.page", "search.palette"} {
		t.Run(role, func(t *testing.T) {
			routes := clientSearchRouteFixture()
			named := routes[role]
			named.Path += "/{tenant}"
			named.Params = []string{"tenant"}
			routes[role] = named
			if got := clientSearchRoutes(routes); got != nil {
				t.Fatalf("parameterized route exposed destinations: %+v", got)
			}
		})
	}
}
