package module

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// The central enablement check. Every registry that runs module code at
// request or job time (routes, Gate abilities, jobs, search providers,
// schedules) asks Enabled with the owner it recorded, so a disabled module
// needs no change of its own. Licensing implements the decision; without it
// every module is enabled.

var featurePart = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

// Features declares the features an owner offers. Keys are
// "<owner>.<feature>"; the catalogue is code, entitlements are data.
func (r *Registry) Features(owner string, features ...corecontracts.Feature) {
	if !checkBatch(r, "feature", owner, features, func(v corecontracts.Feature) string { return v.Key }, true) {
		return
	}
	for _, f := range features {
		module, name, ok := strings.Cut(f.Key, ".")
		valid := ok && featurePart.MatchString(module) && featurePart.MatchString(name) && f.Label != "" && f.WarnPercent >= 0 && f.WarnPercent <= 100
		switch f.Kind {
		case corecontracts.FeatureBoolean:
			valid = valid && f.Measure == nil && f.Unit == ""
		case corecontracts.FeatureQuantity:
			valid = valid && f.Unit != "" && f.Quantity >= corecontracts.QuantityUnlimited
		default:
			valid = false
		}
		if !valid {
			r.errors = append(r.errors, fmt.Errorf("invalid feature %q from %s", f.Key, owner))
			return
		}
		for _, existing := range r.features {
			if existing.value.Key == f.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate feature %q from %s", f.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.features, owner, 0, features)
}

// FeatureList returns declared features in owner order.
func (r *Registry) FeatureList() ([]corecontracts.Feature, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.features), nil
}

// Feature returns one declared feature.
func (r *Registry) Feature(key string) (corecontracts.Feature, bool) {
	for _, f := range r.features {
		if f.value.Key == key {
			return f.value, true
		}
	}
	return corecontracts.Feature{}, false
}

// DescribeModules derives hard and optional module relationships without boot.
// Licensing uses only Requires; optional integrations never protect a module
// or prevent disabling it. Catalogue export uses the same binding projection.
func DescribeModules(modules []Module) []corecontracts.ModuleInfo {
	owners := map[string]string{}
	snapshots := make([]ModuleSnapshot, 0, len(modules))
	for _, m := range modules {
		snapshot, err := descriptorSnapshot(m)
		if err != nil {
			panic(err) // Invalid descriptors are composition errors, like Collect.
		}
		snapshots = append(snapshots, snapshot)
		for _, p := range snapshot.Providers {
			for _, b := range p.Bindings {
				owners[b] = snapshot.Key
			}
		}
	}
	out := make([]corecontracts.ModuleInfo, 0, len(modules))
	for _, snapshot := range snapshots {
		dependencies := DescribeModuleBindings(snapshot, owners)
		out = append(out, corecontracts.ModuleInfo{Key: snapshot.Key, Requires: dependencies.Requires, Enhances: dependencies.Enhances})
	}
	return out
}

// SetModules records the compiled-in modules (bootstrap calls it once).
func (r *Registry) SetModules(infos []corecontracts.ModuleInfo) {
	r.modules = copyModuleInfos(infos)
}

// ModuleList returns the compiled-in modules in bootstrap order.
func (r *Registry) ModuleList() []corecontracts.ModuleInfo {
	return copyModuleInfos(r.modules)
}

func copyModuleInfos(infos []corecontracts.ModuleInfo) []corecontracts.ModuleInfo {
	out := slices.Clone(infos)
	for i := range out {
		out[i].Requires = slices.Clone(out[i].Requires)
		out[i].Enhances = slices.Clone(out[i].Enhances)
	}
	return out
}

// RouteOwner returns the module that registered a route pattern ("" for
// core or unknown routes).
func (r *Registry) RouteOwner(pattern string) string { return r.routeOwners[pattern] }

func routePatterns(router route.Route) map[string]bool {
	out := map[string]bool{}
	if router == nil {
		return out
	}
	for _, info := range router.GetRoutes() {
		out[info.Path] = true
	}
	return out
}

func routerOf(app foundation.Application) (router route.Route) {
	defer func() {
		if recover() != nil {
			router = nil
		}
	}()
	return app.MakeRoute()
}

// recordRoutes runs one owner's route callbacks and remembers the patterns
// they added.
func (r *Registry) recordRoutes(router route.Route, owner string, register func()) {
	before := routePatterns(router)
	beforeRecords := routeRecords(router)
	register()
	if router == nil {
		return
	}
	for key, record := range routeRecords(router) {
		if _, existed := beforeRecords[key]; !existed {
			r.observedRoutes = append(r.observedRoutes, entry[RouteSnapshot]{owner: owner, value: record})
		}
	}
	for path := range routePatterns(router) {
		if !before[path] {
			if _, taken := r.routeOwners[path]; !taken {
				r.routeOwners[path] = owner
			}
		}
	}
}

// EntitlementsService returns Licensing's Entitlements when it is bound.
func EntitlementsService() (corecontracts.Entitlements, bool) {
	if facades.App() == nil {
		return nil, false
	}
	service, err := facades.Resolve[corecontracts.Entitlements](corecontracts.EntitlementsBinding)
	return service, err == nil && service != nil
}

// Enabled reports whether a module is enabled for ctx (installation-wide,
// and for the tenant in scope). Core and unknown owners are always enabled;
// without Licensing every module is.
func Enabled(ctx context.Context, owner string) bool {
	if owner == "" || owner == "core" {
		return true
	}
	service, ok := EntitlementsService()
	return !ok || service.ModuleEnabled(ctx, owner)
}

// Allows evaluates a feature for ctx; without Licensing a declared feature
// has its catalogue default and an undeclared one is refused.
func Allows(ctx context.Context, feature string) bool {
	if service, ok := EntitlementsService(); ok {
		return service.Allows(ctx, feature)
	}
	f, ok := Current().Feature(feature)
	if !ok {
		return false
	}
	return f.Kind == corecontracts.FeatureBoolean && f.Default || f.Kind == corecontracts.FeatureQuantity && f.Quantity != 0
}

// OwnerOf returns the module segment of a "<module>.<name>" key.
func OwnerOf(key string) string {
	owner, _, _ := strings.Cut(key, ".")
	return owner
}

// RouteModule returns the owner of the request's matched route.
func RouteModule(ctx contractshttp.Context) string {
	return Current().RouteOwner(ctx.Request().OriginPath())
}
