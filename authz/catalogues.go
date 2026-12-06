package authz

import (
	"context"
	"errors"
	"slices"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// SyncCatalogues adds the declared permissions of every installed module, in
// module order, to security.catalogue. With no tenant in ctx it syncs the
// installation catalogue (declarations not TenantOnly); with a tenant in ctx
// it syncs only that tenant's catalogue (declarations not InstallationOnly).
// It never removes a permission or a grant, and it is a no-op when
// security.catalogue is unbound. A refused Sync stops it with the module named.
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
	excluded := security.TenantOnly
	if kernelscope.From(ctx).Tenant != 0 {
		excluded = security.InstallationOnly
	}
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
