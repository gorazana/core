package module

import (
	"strings"
	"testing"
)

func routeOwnershipRegistry(definitions ...Definition) *Registry {
	owners := []string{"core"}
	modules := make([]Module, 0, len(definitions))
	for _, definition := range definitions {
		owners = append(owners, definition.Key)
		modules = append(modules, definition)
	}
	r := New(owners...)
	r.SetDescriptors(modules)
	return r
}

func recordOwnershipRoute(r *Registry, owner, method, path string) {
	r.observedRoutes = append(r.observedRoutes, entry[RouteSnapshot]{
		owner: owner,
		value: RouteSnapshot{Method: method, Path: path},
	})
}

func requireRouteOwnershipError(t *testing.T, r *Registry, details ...string) {
	t.Helper()
	err := r.Validate()
	if err == nil {
		t.Fatal("invalid route ownership was accepted")
	}
	for _, detail := range details {
		if !strings.Contains(err.Error(), detail) {
			t.Errorf("route ownership error %q does not identify %q", err, detail)
		}
	}
}

func TestRouteOwnershipAcceptsOwnedNamespacesAndMethods(t *testing.T) {
	r := routeOwnershipRegistry(Definition{Key: "alpha"})
	for _, path := range []string{
		"/alpha", "/alpha/items",
		"/api/alpha", "/api/alpha/items/{id}",
		"/admin/alpha", "/admin/alpha/items",
		"/api/admin/alpha", "/api/admin/alpha/items/{id}",
	} {
		recordOwnershipRoute(r, "alpha", "GET|HEAD", path)
	}
	recordOwnershipRoute(r, "alpha", "POST", "/alpha/items")
	recordOwnershipRoute(r, "core", "GET|HEAD", "/login")
	if err := r.Validate(); err != nil {
		t.Fatalf("owned routes, unnamed routes and another method from the same owner must remain valid: %v", err)
	}
}

func TestRouteOwnershipRequiresSegmentBoundaries(t *testing.T) {
	for _, path := range []string{
		"/beta/items", "/alphabeta", "/alpha-extra/items",
		"/api/alphabeta/items", "/admin/alphabeta/items", "/api/admin/alphabeta/items",
	} {
		t.Run(path, func(t *testing.T) {
			r := routeOwnershipRegistry(Definition{Key: "alpha"})
			recordOwnershipRoute(r, "alpha", "GET", path)
			requireRouteOwnershipError(t, r, "alpha", path)
		})
	}
}

func TestRouteOwnershipLegacyExceptionsStayExact(t *testing.T) {
	definition := Definition{Key: "api", Catalogue: CatalogueMetadata{LegacyNames: []string{"/account/api-tokens"}}}
	r := routeOwnershipRegistry(definition)
	recordOwnershipRoute(r, "api", "GET", "/account/api-tokens")
	if err := r.Validate(); err != nil {
		t.Fatalf("exact reviewed route exception was rejected: %v", err)
	}
	for _, path := range []string{"/account", "/account/password", "/account/api-tokens/{id}", "/account/api-tokens-extra"} {
		t.Run(path, func(t *testing.T) {
			r := routeOwnershipRegistry(definition)
			recordOwnershipRoute(r, "api", "GET", path)
			requireRouteOwnershipError(t, r, "api", path)
		})
	}
}

func TestRouteOwnershipReservedRoutesNeedExactExceptions(t *testing.T) {
	for _, tc := range []struct{ owner, path string }{
		{"alpha", "/login"},
		{"alpha", "/account"},
		{"api", "/api/me"},
		{"api", "/api/workspace"},
		{"settings", "/api/settings"},
		{"alpha", "/admin/tenants"},
		{"alpha", "/admin/tiers"},
		{"api", "/api/admin/tenants"},
		{"help", "/help/{article}"},
		{"alpha", "/brand/custom"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := routeOwnershipRegistry(Definition{Key: tc.owner})
			recordOwnershipRoute(r, tc.owner, "GET", tc.path)
			requireRouteOwnershipError(t, r, tc.owner, tc.path)

			r = routeOwnershipRegistry(Definition{Key: tc.owner, Catalogue: CatalogueMetadata{LegacyNames: []string{tc.path}}})
			recordOwnershipRoute(r, tc.owner, "GET", tc.path)
			if err := r.Validate(); err != nil {
				t.Fatalf("exact reviewed reserved route exception was rejected: %v", err)
			}
		})
	}
}

func TestRouteOwnershipRejectsCompetingOwnersEvenWithLegacy(t *testing.T) {
	for _, secondMethod := range []string{"GET", "POST"} {
		t.Run(secondMethod, func(t *testing.T) {
			r := routeOwnershipRegistry(
				Definition{Key: "alpha", Catalogue: CatalogueMetadata{LegacyNames: []string{"/shared"}}},
				Definition{Key: "beta", Catalogue: CatalogueMetadata{LegacyNames: []string{"/shared"}}},
			)
			recordOwnershipRoute(r, "alpha", "GET", "/shared")
			recordOwnershipRoute(r, "beta", secondMethod, "/shared")
			requireRouteOwnershipError(t, r, "alpha", "beta", "/shared")
		})
	}
	r := routeOwnershipRegistry(Definition{Key: "alpha"})
	recordOwnershipRoute(r, "core", "GET", "/alpha/items")
	recordOwnershipRoute(r, "alpha", "POST", "/alpha/items")
	requireRouteOwnershipError(t, r, "core", "alpha", "/alpha/items")
}

func routeSecurityDefinition(owner, kind string, paths ...string) Definition {
	d := Definition{Key: owner}
	switch kind {
	case "static":
		d.StaticAssets = paths
	case "signed":
		d.SignedEndpoints = paths
	case "probe":
		d.Probes = paths
	}
	return d
}

func TestRouteOwnershipEndpointDeclarationsRequireOwnerNamespace(t *testing.T) {
	for _, kind := range []string{"static", "signed", "probe"} {
		t.Run(kind, func(t *testing.T) {
			r := routeOwnershipRegistry(routeSecurityDefinition("alpha", kind, "/alpha/public"))
			if err := r.Validate(); err != nil {
				t.Fatalf("owned %s declaration was rejected: %v", kind, err)
			}
			for _, path := range []string{"/beta/public", "/alphabeta/public"} {
				r := routeOwnershipRegistry(routeSecurityDefinition("alpha", kind, path))
				requireRouteOwnershipError(t, r, "alpha", path)
			}
		})
	}
}

func TestRouteOwnershipEndpointExceptionsMatchTheDeclaration(t *testing.T) {
	for _, kind := range []string{"static", "signed", "probe"} {
		t.Run(kind, func(t *testing.T) {
			d := routeSecurityDefinition("alpha", kind, "/site-forms")
			d.Catalogue.LegacyNames = []string{"/site-forms/{id}"}
			requireRouteOwnershipError(t, routeOwnershipRegistry(d), "alpha", "/site-forms")
			d.Catalogue.LegacyNames = []string{"/site-forms"}
			if err := routeOwnershipRegistry(d).Validate(); err != nil {
				t.Fatalf("exact reviewed %s declaration was rejected: %v", kind, err)
			}
		})
	}
}

func TestRouteOwnershipRejectsEndpointOverlap(t *testing.T) {
	for _, tc := range []struct {
		name        string
		definitions []Definition
		paths       []string
	}{
		{
			name: "static across owners",
			definitions: []Definition{
				{Key: "alpha", StaticAssets: []string{"/alpha/public"}},
				{Key: "beta", StaticAssets: []string{"/alpha/public/images"}, Catalogue: CatalogueMetadata{LegacyNames: []string{"/alpha/public/images"}}},
			},
			paths: []string{"/alpha/public", "/alpha/public/images"},
		},
		{
			name: "reverse containment across owners",
			definitions: []Definition{
				{Key: "alpha", StaticAssets: []string{"/shared/images"}, Catalogue: CatalogueMetadata{LegacyNames: []string{"/shared/images"}}},
				{Key: "beta", StaticAssets: []string{"/shared"}, Catalogue: CatalogueMetadata{LegacyNames: []string{"/shared"}}},
			},
			paths: []string{"/shared/images", "/shared"},
		},
		{
			name: "signed across owners",
			definitions: []Definition{
				{Key: "alpha", SignedEndpoints: []string{"/alpha/hooks"}},
				{Key: "beta", SignedEndpoints: []string{"/alpha/hooks/incoming"}, Catalogue: CatalogueMetadata{LegacyNames: []string{"/alpha/hooks/incoming"}}},
			},
			paths: []string{"/alpha/hooks", "/alpha/hooks/incoming"},
		},
		{
			name: "probe across owners",
			definitions: []Definition{
				{Key: "alpha", Probes: []string{"/alpha/live"}},
				{Key: "beta", Probes: []string{"/alpha/live"}, Catalogue: CatalogueMetadata{LegacyNames: []string{"/alpha/live"}}},
			},
			paths: []string{"/alpha/live"},
		},
		{
			name:        "static and signed same owner",
			definitions: []Definition{{Key: "alpha", StaticAssets: []string{"/alpha/public"}, SignedEndpoints: []string{"/alpha/public/hooks"}}},
			paths:       []string{"/alpha/public", "/alpha/public/hooks"},
		},
		{
			name:        "static and probe same owner",
			definitions: []Definition{{Key: "alpha", StaticAssets: []string{"/alpha/public"}, Probes: []string{"/alpha/public/live"}}},
			paths:       []string{"/alpha/public", "/alpha/public/live"},
		},
		{
			name:        "signed and probe same owner",
			definitions: []Definition{{Key: "alpha", SignedEndpoints: []string{"/alpha/hooks"}, Probes: []string{"/alpha/hooks/live"}}},
			paths:       []string{"/alpha/hooks", "/alpha/hooks/live"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requireRouteOwnershipError(t, routeOwnershipRegistry(tc.definitions...), tc.paths...)
		})
	}
}

func TestRouteOwnershipEndpointOverlapUsesSegmentBoundaries(t *testing.T) {
	r := routeOwnershipRegistry(
		Definition{Key: "alpha", StaticAssets: []string{"/alpha/assets", "/alpha/assets/fonts"}, SignedEndpoints: []string{"/alpha/hooks"}, Probes: []string{"/alpha/live"}},
		Definition{Key: "beta", StaticAssets: []string{"/alpha/assets-extra", "/brandish"}, SignedEndpoints: []string{"/alpha/hooks-extra"},
			Catalogue: CatalogueMetadata{LegacyNames: []string{"/alpha/assets-extra", "/alpha/hooks-extra", "/brandish"}}},
	)
	if err := r.Validate(); err != nil {
		t.Fatalf("distinct segments and nested declarations of the same owner's security class must remain valid: %v", err)
	}
}

func TestRouteOwnershipRejectsEndpointCoverageAcrossOwners(t *testing.T) {
	for _, kind := range []string{"static", "signed", "probe"} {
		t.Run(kind, func(t *testing.T) {
			for _, tc := range []struct {
				name, owner, path string
				wantError         bool
			}{
				{"same owner", "alpha", "/shared/private", false},
				{"neighboring segment", "beta", "/shared-neighbor", false},
				{"another owner", "beta", "/shared/private", true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					d := routeSecurityDefinition("alpha", kind, "/shared")
					d.Catalogue.LegacyNames = []string{"/shared", "/shared/private"}
					r := routeOwnershipRegistry(d,
						Definition{Key: "beta", Catalogue: CatalogueMetadata{LegacyNames: []string{"/shared/private", "/shared-neighbor"}}},
					)
					recordOwnershipRoute(r, tc.owner, "GET", tc.path)
					if tc.wantError {
						requireRouteOwnershipError(t, r, "alpha", "beta", "/shared", tc.path)
					} else if err := r.Validate(); err != nil {
						t.Fatalf("non-conflicting endpoint and route pairing was rejected: %v", err)
					}
				})
			}
		})
	}
}

func TestRouteOwnershipProtectsCoreEndpointPrefixes(t *testing.T) {
	for _, kind := range []string{"static", "signed", "probe"} {
		for _, path := range []string{
			"/login", "/account/extra", "/api/me", "/api/workspace/extra", "/api/settings",
			"/admin/tenants", "/admin/tiers/extra", "/api/admin/tenants", "/help/extra", "/brand/icons/custom",
			"/public/custom", "/build/assets",
		} {
			t.Run(kind+path, func(t *testing.T) {
				d := routeSecurityDefinition("alpha", kind, path)
				d.Catalogue.LegacyNames = []string{path}
				requireRouteOwnershipError(t, routeOwnershipRegistry(d), "alpha", path)
			})
		}
	}
}
