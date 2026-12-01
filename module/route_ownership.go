package module

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// These reservations follow catalogue plan section 6.2, with the public/build
// static roots included. The brand reservation covers core's icons and identity
// assets without importing core/http, which depends on this package.
var reservedRoutePrefixes = [...]string{
	"/login", "/account", "/api/me", "/api/workspace", "/api/settings",
	"/admin/tenants", "/admin/tiers", "/api/admin/tenants", "/help", "/brand",
	"/public", "/build",
}

type routeEndpointClaim struct {
	owner, kind, path string
}

// validateRouteOwnership reads recorded routes and descriptor declarations only.
// Route names remain subject to collectNamedRoutes after registration completes.
func (r *Registry) validateRouteOwnership() error {
	owners := map[string]string{}
	var problems []error
	for _, record := range r.observedRoutes {
		owner, routePath := record.owner, record.value.Path
		problems = append(problems, r.validateOwnedRoutePath("route", owner, routePath))
		if previous, exists := owners[routePath]; exists && previous != owner {
			problems = append(problems, fmt.Errorf("route %q is registered by both %s and %s", routePath, previous, owner))
		} else {
			owners[routePath] = owner
		}
	}

	var endpoints []routeEndpointClaim
	for _, owner := range r.descriptorOwners() {
		d := r.descriptors[owner]
		for _, class := range []struct {
			kind  string
			paths []string
		}{
			{"static asset prefix", d.StaticAssets},
			{"signed endpoint prefix", d.SignedEndpoints},
			{"probe path", d.Probes},
		} {
			for _, endpointPath := range class.paths {
				problems = append(problems, r.validateOwnedRoutePath(class.kind, owner, endpointPath))
				if owner != "core" {
					for _, reserved := range reservedRoutePrefixes {
						if routePrefixesOverlap(endpointPath, reserved) {
							problems = append(problems, fmt.Errorf("%s %q declared by %s overlaps reserved core path %q", class.kind, endpointPath, owner, reserved))
						}
					}
				}
				for _, previous := range endpoints {
					if (previous.owner != owner || previous.kind != class.kind) && routePrefixesOverlap(endpointPath, previous.path) {
						problems = append(problems, fmt.Errorf("%s %q declared by %s overlaps %s %q declared by %s", class.kind, endpointPath, owner, previous.kind, previous.path, previous.owner))
					}
				}
				for _, record := range r.observedRoutes {
					if record.owner != owner && routePathWithin(record.value.Path, endpointPath) {
						problems = append(problems, fmt.Errorf("%s %q declared by %s covers route %q registered by %s", class.kind, endpointPath, owner, record.value.Path, record.owner))
					}
				}
				endpoints = append(endpoints, routeEndpointClaim{owner: owner, kind: class.kind, path: endpointPath})
			}
		}
	}
	return errors.Join(problems...)
}

func (r *Registry) validateOwnedRoutePath(kind, owner, routePath string) error {
	if _, known := r.owners[owner]; !known {
		return fmt.Errorf("%s %q has unknown owner %q", kind, routePath, owner)
	}
	return validateOwnedRoutePath(kind, owner, routePath, r.descriptors[owner].Metadata.LegacyNames)
}

// ValidateOwnedRoutePath checks a route pattern against one owner's namespace
// and exact reviewed exceptions. It reads no registry or router; callers check
// the owner's identity and membership separately.
func ValidateOwnedRoutePath(owner, routePath string, legacy []string) error {
	return validateOwnedRoutePath("route", owner, routePath, legacy)
}

func validateOwnedRoutePath(kind, owner, routePath string, legacy []string) error {
	if !strings.HasPrefix(routePath, "/") || path.Clean(routePath) != routePath || strings.ContainsAny(routePath, "\\?#\x00\r\n\t") {
		return fmt.Errorf("%s %q declared by %s must be a clean absolute path", kind, routePath, owner)
	}
	if owner == "core" || slices.Contains(legacy, routePath) {
		return nil
	}
	for _, reserved := range reservedRoutePrefixes {
		if routePathWithin(routePath, reserved) {
			return fmt.Errorf("%s %q declared by %s overlaps reserved core path %q without an exact legacy exception", kind, routePath, owner, reserved)
		}
	}
	for _, prefix := range []string{"/" + owner, "/api/" + owner, "/admin/" + owner, "/api/admin/" + owner} {
		if routePathWithin(routePath, prefix) {
			return nil
		}
	}
	return fmt.Errorf("%s %q declared by %s must use its owner namespace", kind, routePath, owner)
}

func routePathWithin(routePath, prefix string) bool {
	return routePath == prefix || prefix == "/" && strings.HasPrefix(routePath, "/") || strings.HasPrefix(routePath, prefix+"/")
}

func routePrefixesOverlap(first, second string) bool {
	return routePathWithin(first, second) || routePathWithin(second, first)
}
