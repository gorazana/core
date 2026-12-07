// Package mappers convert core entities to domain values and back.
package mappers

import (
	"time"

	"github.com/gorazana/core/database"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/workspace/database/entities"
	"github.com/gorazana/core/workspace/domain"
)

func WorkspaceVisitToDomain(e entities.WorkspaceVisit) domain.WorkspaceVisit {
	return domain.WorkspaceVisit{AppKey: e.AppKey, VisitedAt: e.VisitedAt}
}

func MemberWorkspaceVisitToDomain(e entities.MemberWorkspaceVisit) domain.WorkspaceVisit {
	return domain.WorkspaceVisit{AppKey: e.AppKey, VisitedAt: time.Unix(0, e.VisitedAt)}
}

func MemberWorkspaceVisitToEntity(tenant, userID uint, appKey string, at time.Time) entities.MemberWorkspaceVisit {
	return entities.MemberWorkspaceVisit{Owned: database.Owned{TenantID: kernelscope.TenantID(tenant)}, UserID: userID, AppKey: appKey, VisitedAt: at.UnixNano()}
}

func MemberWorkspacePinToEntity(tenant, userID uint, appKey string, at time.Time) entities.MemberWorkspacePin {
	return entities.MemberWorkspacePin{Owned: database.Owned{TenantID: kernelscope.TenantID(tenant)}, UserID: userID, AppKey: appKey, Position: at.UnixNano()}
}

func MemberWorkspaceSettingToEntity(tenant, userID uint, encoded string, at time.Time) entities.MemberWorkspaceSetting {
	return entities.MemberWorkspaceSetting{Owned: database.Owned{TenantID: kernelscope.TenantID(tenant)}, UserID: userID, Settings: encoded, UpdatedAt: at.UnixNano()}
}
