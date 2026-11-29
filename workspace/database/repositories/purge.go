package repositories

import (
	"context"

	"github.com/goravel/framework/contracts/database/orm"

	corecontracts "github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/workspace/database/entities"
)

// module:purge removes pins and recent visits of a purged module's launcher
// apps ("<module>" and "<module>-…").

// PurgePlatformApps counts or deletes platform users' pins and visits.
func PurgePlatformApps(ctx context.Context, purge corecontracts.ModulePurge, apply bool) (int64, error) {
	condition, args := coredatabase.OwnedApp("app_key", purge)
	query := func() orm.Query { return facades.Orm().WithContext(ctx).Query() }
	pins, err := coredatabase.CountOrDelete(query().Model(&entities.WorkspacePin{}).Where(condition, args...), &entities.WorkspacePin{}, apply)
	if err != nil {
		return pins, err
	}
	visits, err := coredatabase.CountOrDelete(query().Model(&entities.WorkspaceVisit{}).Where(condition, args...), &entities.WorkspaceVisit{}, apply)
	return pins + visits, err
}

// PurgeMemberApps counts or deletes the pins and visits of the organisation in ctx.
func PurgeMemberApps(ctx context.Context, purge corecontracts.ModulePurge, apply bool) (int64, error) {
	t, err := facades.TenantDB(ctx)
	if err != nil {
		return 0, err
	}
	condition, args := coredatabase.OwnedApp("app_key", purge)
	pins, err := coredatabase.CountOrDelete(t.Model(&entities.MemberWorkspacePin{}).Where(condition, args...), &entities.MemberWorkspacePin{}, apply)
	if err != nil {
		return pins, err
	}
	visits, err := coredatabase.CountOrDelete(t.Model(&entities.MemberWorkspaceVisit{}).Where(condition, args...), &entities.MemberWorkspaceVisit{}, apply)
	return pins + visits, err
}
