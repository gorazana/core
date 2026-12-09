package authz

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// tenantPage is the page size of the tenant walk (ADR-23 R42 step 2).
var tenantPage = 100

// SyncCatalogues adds the declared permissions of every installed module, in
// module order, to security.catalogue (ADR-23 R42). With no tenant in ctx it
// syncs the installation catalogue (declarations not TenantOnly), then every
// tenant tenancy.tenants lists (Tenants.After pages of 100, each entered with
// Tenants.Enter) with the declarations not InstallationOnly. With a tenant in
// ctx it syncs only that tenant's catalogue. It never removes a permission or
// a grant, and it is a no-op when security.catalogue is unbound. A refused
// Sync stops it with the module named; a failed tenant listing stops it. A
// tenant that cannot be entered (suspended, say) is skipped: the walk goes on
// with the other tenants and then fails with
// core.security.catalogue_tenants_skipped naming every skipped tenant, so
// modules:apply exits non-zero rather than succeeding silently (ADR-23 R61,
// the migrate:scoped precedent). A tenant deleted since it was listed
// (NotFound) is ignored.
func SyncCatalogues(ctx context.Context, app foundation.Application) error {
	if ctx == nil || missing(app) {
		return errs.New(errs.Invalid, "core.authz.invalid_permission_registration", "core.errors.invalid")
	}
	catalogue, err := catalogueOf(app)
	if err != nil || catalogue == nil {
		return err
	}
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return errs.Wrap(err, errs.Unavailable, "core.modules.unavailable")
	}
	if kernelscope.From(ctx).Tenant != 0 {
		return syncCatalogue(ctx, catalogue, registry, security.InstallationOnly)
	}
	if err := syncCatalogue(ctx, catalogue, registry, security.TenantOnly); err != nil {
		return err
	}
	tenants, err := tenantsOf(app)
	if err != nil || tenants == nil {
		return err
	}
	var after kernelscope.TenantID
	var skipped []error
	var skippedIDs []string
	for {
		ids, err := tenants.After(ctx, after, tenantPage)
		if err != nil {
			return errs.Wrap(errors.Join(append(skipped, err)...), errs.KindOf(err), "core.security.catalogue_tenants")
		}
		if len(ids) == 0 {
			return skippedTenants(skipped, skippedIDs)
		}
		for _, id := range ids {
			scoped, release, err := enterTenant(ctx, tenants, id)
			if errs.KindOf(err) == errs.NotFound {
				continue // deleted since After, as migrate:scoped ignores it
			}
			if err != nil {
				skipped = append(skipped, err)
				skippedIDs = append(skippedIDs, strconv.FormatUint(uint64(id), 10))
				continue
			}
			err = syncCatalogue(scoped, catalogue, registry, security.InstallationOnly)
			release()
			if err != nil {
				return err
			}
		}
		after = ids[len(ids)-1]
	}
}

// skippedTenants is nil when no tenant was skipped. Otherwise it is one
// Unavailable core.security.catalogue_tenants_skipped naming every skipped
// tenant (Params["tenants"], comma-separated, in walk order); its cause joins
// each tenant's refusal, which names that tenant (Params["tenant"]).
func skippedTenants(skipped []error, ids []string) error {
	if len(skipped) == 0 {
		return nil
	}
	failure := errs.Wrap(errors.Join(skipped...), errs.Unavailable, "core.security.catalogue_tenants_skipped")
	failure.Params = map[string]string{"tenants": strings.Join(ids, ", ")}
	return failure
}

// enterTenant enters tenant id; a refusal is wrapped with the tenant named.
func enterTenant(ctx context.Context, tenants tenancy.Tenants, id kernelscope.TenantID) (context.Context, func(), error) {
	scoped, release, err := tenants.Enter(ctx, id)
	if err != nil {
		code := errs.CodeOf(err)
		if code == "" {
			code = "core.security.catalogue_tenant"
		}
		failure := errs.Wrap(err, errs.KindOf(err), code)
		failure.Params = map[string]string{"tenant": strconv.FormatUint(uint64(id), 10)}
		return nil, nil, failure
	}
	return scoped, release, nil
}

// syncCatalogue syncs the catalogue of the realm in ctx with every installed
// module's declarations whose Available is not excluded.
func syncCatalogue(ctx context.Context, catalogue security.Catalogue, registry *module.Registry, excluded security.Availability) error {
	for _, installed := range registry.Modules() {
		owner := installed.Manifest().Key
		declared := slices.DeleteFunc(security.Declarations.ByOwner(registry, owner), func(p security.Permission) bool { return p.Available == excluded })
		if len(declared) == 0 {
			continue
		}
		if _, err := catalogue.Sync(ctx, owner, declared); err != nil {
			code := errs.CodeOf(err)
			if code == "" {
				code = "core.security.catalogue_sync"
			}
			failure := errs.Wrap(err, errs.KindOf(err), code)
			failure.Params = map[string]string{"module": owner}
			return failure
		}
	}
	return nil
}

// tenantsOf resolves tenancy.tenants; nil when it is unbound.
func tenantsOf(app foundation.Application) (tenancy.Tenants, error) {
	value, err := app.Make(tenancy.TenantsBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) && unbound.Key == tenancy.TenantsBinding {
			return nil, nil
		}
		return nil, errs.Wrap(err, errs.Unavailable, "core.tenancy.unavailable")
	}
	tenants, ok := value.(tenancy.Tenants)
	if !ok || missing(tenants) {
		return nil, errs.New(errs.Unavailable, "core.tenancy.unavailable", "core.errors.unavailable")
	}
	return tenants, nil
}

// catalogueOf resolves security.catalogue; nil when it is unbound.
func catalogueOf(app foundation.Application) (security.Catalogue, error) {
	value, err := app.Make(security.CatalogueBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) && unbound.Key == security.CatalogueBinding {
			return nil, nil
		}
		return nil, errs.Wrap(err, errs.Unavailable, "core.security.unavailable")
	}
	catalogue, ok := value.(security.Catalogue)
	if !ok || missing(catalogue) {
		return nil, errs.New(errs.Unavailable, "core.security.unavailable", "core.errors.unavailable")
	}
	return catalogue, nil
}
