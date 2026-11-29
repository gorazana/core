package repositories

import (
	"context"
	"time"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/workspace/database/entities"
	"github.com/gorazana/core/workspace/database/mappers"
	"github.com/gorazana/core/workspace/domain"
)

// Tenant accounts keep their workspace preferences in the tenant's store
// (member_workspace_*) through core TenantDB; every query is constrained to
// the tenant in scope.

func tenantPins(ctx context.Context, id uint) ([]string, error) {
	t, err := facades.TenantDB(ctx)
	if err != nil {
		return nil, err
	}
	return tenantPinsIn(t, id)
}

func tenantPinsIn(t database.TenantDB, id uint) ([]string, error) {
	var rows []entities.MemberWorkspacePin
	if err := t.Model(&entities.MemberWorkspacePin{}).Where("user_id = ?", id).Order("position asc").Find(&rows); err != nil {
		return nil, err
	}
	result := []string{}
	for _, row := range rows {
		result = append(result, row.AppKey)
	}
	return result, nil
}

// The preference writes are single upserts (PERF-F13, PA-22): the former
// UPDATE-then-CREATE let two first writes of one person (two tabs, a double
// click) collide on the primary key.
func upsertTenantPin(t database.TenantDB, pin entities.MemberWorkspacePin) error {
	_, err := t.Exec("INSERT INTO "+t.Name(pin.TableName())+" (tenant_id, user_id, app_key, position) VALUES (?, ?, ?, ?) "+
		"ON CONFLICT (tenant_id, user_id, app_key) DO UPDATE SET position = excluded.position", t.TenantID, pin.UserID, pin.AppKey, pin.Position)
	return err
}

func tenantRecordVisit(ctx context.Context, id uint, key string, at time.Time) error {
	t, err := facades.TenantDB(ctx)
	if err != nil {
		return err
	}
	return upsertTenantVisit(t, mappers.MemberWorkspaceVisitToEntity(t.TenantID, id, key, at))
}

func upsertTenantVisit(t database.TenantDB, visit entities.MemberWorkspaceVisit) error {
	_, err := t.Exec("INSERT INTO "+t.Name(visit.TableName())+" (tenant_id, user_id, app_key, visited_at) VALUES (?, ?, ?, ?) "+
		"ON CONFLICT (tenant_id, user_id, app_key) DO UPDATE SET visited_at = excluded.visited_at", t.TenantID, visit.UserID, visit.AppKey, visit.VisitedAt)
	return err
}

// tenantVisits lists the most recent visits first; a negative limit lists all.
func tenantVisits(ctx context.Context, id uint, limit int) ([]domain.WorkspaceVisit, error) {
	t, err := facades.TenantDB(ctx)
	if err != nil {
		return nil, err
	}
	query := t.Model(&entities.MemberWorkspaceVisit{}).Where("user_id = ?", id).Order("visited_at desc")
	if limit >= 0 {
		query = query.Limit(limit)
	}
	var rows []entities.MemberWorkspaceVisit
	if err := query.Find(&rows); err != nil {
		return nil, err
	}
	result := []domain.WorkspaceVisit{}
	for _, row := range rows {
		result = append(result, mappers.MemberWorkspaceVisitToDomain(row))
	}
	return result, nil
}

func tenantSettings(ctx context.Context, id uint) (domain.WorkspaceSettings, error) {
	t, err := facades.TenantDB(ctx)
	if err != nil {
		return domain.DefaultWorkspaceSettings(), err
	}
	var rows []entities.MemberWorkspaceSetting
	if err := t.Model(&entities.MemberWorkspaceSetting{}).Where("user_id = ?", id).Limit(1).Find(&rows); err != nil {
		return domain.DefaultWorkspaceSettings(), err
	}
	if len(rows) == 0 {
		return domain.DefaultWorkspaceSettings(), nil
	}
	return decodeSettings(rows[0].Settings), nil
}

// tenantSettingsIn reads several users' settings from the tenant's store,
// one statement per 500 IDs; missing rows give the defaults.
func tenantSettingsIn(t database.TenantDB, ids []uint) (map[uint]domain.WorkspaceSettings, error) {
	out := make(map[uint]domain.WorkspaceSettings, len(ids))
	for start := 0; start < len(ids); start += settingsChunk {
		chunk := ids[start:min(start+settingsChunk, len(ids))]
		var rows []entities.MemberWorkspaceSetting
		if err := t.Model(&entities.MemberWorkspaceSetting{}).WhereIn("user_id", idValues(chunk)).Find(&rows); err != nil {
			return map[uint]domain.WorkspaceSettings{}, err
		}
		for _, row := range rows {
			out[row.UserID] = decodeSettings(row.Settings)
		}
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			out[id] = domain.DefaultWorkspaceSettings()
		}
	}
	return out, nil
}

func upsertTenantSetting(t database.TenantDB, setting entities.MemberWorkspaceSetting) error {
	_, err := t.Exec("INSERT INTO "+t.Name(setting.TableName())+" (tenant_id, user_id, settings, updated_at) VALUES (?, ?, ?, ?) "+
		"ON CONFLICT (tenant_id, user_id) DO UPDATE SET settings = excluded.settings, updated_at = excluded.updated_at", t.TenantID, setting.UserID, setting.Settings, setting.UpdatedAt)
	return err
}
