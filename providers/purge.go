package providers

import (
	"context"
	"regexp"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/workspace/database/repositories"
)

type coreModule struct{ module.Module }

var _ module.Purger = coreModule{}

var purgeModuleKey = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

// Purge reports the workspace rows that refer to the requested module. The
// caller authorizes the operation and holds the requested tenant's store lock.
func (coreModule) Purge(ctx context.Context, req module.PurgeRequest) ([]module.PurgeReport, error) {
	return purgeWorkspace(ctx, req, repositories.PurgePlatformApps, repositories.PurgeMemberApps)
}

func purgeWorkspace(ctx context.Context, req module.PurgeRequest,
	installation, scoped func(context.Context, module.PurgeRequest) (int64, error),
) ([]module.PurgeReport, error) {
	if ctx == nil || !purgeModuleKey.MatchString(req.Module) {
		return nil, errs.New(errs.Invalid, "core.purge.invalid_request", "core.errors.invalid")
	}
	if err := ctx.Err(); err != nil {
		return nil, errs.Wrap(err, errs.Unavailable, "core.purge.unavailable")
	}
	// PurgeRequest names the store explicitly. Preserve cancellation and the
	// actor/correlation while isolating the callback's scope from its caller.
	ctx = scope.WithTenant(ctx, req.Tenant)
	work := installation
	if req.Tenant != 0 {
		work = scoped
	}
	rows, err := work(ctx, req)
	reports := []module.PurgeReport{{Key: "core.workspace_apps", Label: "core.purge_workspace_apps", Rows: rows}}
	if err != nil {
		return reports, errs.Wrap(err, errs.Unavailable, "core.purge.unavailable")
	}
	return reports, nil
}
