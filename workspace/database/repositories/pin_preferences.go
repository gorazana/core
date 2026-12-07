package repositories

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/requestmemo"
	"github.com/gorazana/core/workspace/database/entities"
	"github.com/gorazana/core/workspace/database/mappers"
	"github.com/gorazana/core/workspace/domain"
)

// UpdatePins commits one ordered selection and its customization marker.
// The settings row serializes this operation with display saves and resets.
func (*WorkspacePreferences) UpdatePins(ctx context.Context, id uint, update func([]string, bool) ([]string, error)) error {
	if err := personalUser(id); err != nil {
		return err
	}
	defer requestmemo.Forget(ctx)
	if kernelscope.From(ctx).Tenant != 0 {
		tenant, err := facades.TenantDB(ctx)
		if err != nil {
			return err
		}
		return tenant.Transaction(func(tx database.TenantDB) error { return updateTenantPins(tx, id, update) })
	}
	return facades.Orm().WithContext(ctx).Transaction(func(tx contractsorm.Query) error {
		return updatePins(tx, id, update)
	})
}

func lockedSettings(tx contractsorm.Query, id uint) (domain.WorkspaceSettings, error) {
	// An upsert also locks an existing row until commit on PostgreSQL and
	// acquires SQLite's writer lock before any state is read. It covers the
	// first mutation too, when no settings row exists yet.
	_, err := tx.Exec("INSERT INTO "+(entities.WorkspaceSetting{}).TableName()+" (user_id, settings, updated_at) VALUES (?, ?, ?) ON CONFLICT (user_id) DO UPDATE SET user_id = excluded.user_id", id, "{}", time.Now())
	if err != nil {
		return domain.WorkspaceSettings{}, err
	}
	var stored entities.WorkspaceSetting
	if err := tx.Model(&stored).Where("user_id = ?", id).First(&stored); err != nil {
		return domain.WorkspaceSettings{}, err
	}
	return decodeSettings(stored.Settings), nil
}

func lockedTenantSettings(tx database.TenantDB, id uint) (domain.WorkspaceSettings, error) {
	_, err := tx.Exec("INSERT INTO "+tx.Name((entities.MemberWorkspaceSetting{}).TableName())+" (tenant_id, user_id, settings, updated_at) VALUES (?, ?, ?, ?) ON CONFLICT (tenant_id, user_id) DO UPDATE SET user_id = excluded.user_id", tx.TenantID, id, "{}", time.Now().UnixNano())
	if err != nil {
		return domain.WorkspaceSettings{}, err
	}
	var stored entities.MemberWorkspaceSetting
	if err := tx.Model(&stored).Where("user_id = ?", id).First(&stored); err != nil {
		return domain.WorkspaceSettings{}, err
	}
	return decodeSettings(stored.Settings), nil
}

func storeSettings(tx contractsorm.Query, id uint, settings domain.WorkspaceSettings) error {
	encoded, err := json.Marshal(settings.Normalize())
	if err != nil {
		return err
	}
	return upsertSetting(tx, entities.WorkspaceSetting{UserID: id, Settings: string(encoded), UpdatedAt: time.Now()})
}

func storeTenantSettings(tx database.TenantDB, id uint, settings domain.WorkspaceSettings) error {
	encoded, err := json.Marshal(settings.Normalize())
	if err != nil {
		return err
	}
	return upsertTenantSetting(tx, mappers.MemberWorkspaceSettingToEntity(tx.TenantID, id, string(encoded), time.Now()))
}

func saveDisplaySettings(tx contractsorm.Query, id uint, settings domain.WorkspaceSettings) error {
	stored, err := lockedSettings(tx, id)
	if err != nil {
		return err
	}
	settings.PinsCustomized = stored.PinsCustomized
	settings.TablePageSizes = stored.TablePageSizes
	settings.TableColumns = stored.TableColumns
	return storeSettings(tx, id, settings)
}

func saveTenantDisplaySettings(tx database.TenantDB, id uint, settings domain.WorkspaceSettings) error {
	stored, err := lockedTenantSettings(tx, id)
	if err != nil {
		return err
	}
	settings.PinsCustomized = stored.PinsCustomized
	settings.TablePageSizes = stored.TablePageSizes
	settings.TableColumns = stored.TableColumns
	return storeTenantSettings(tx, id, settings)
}

func updatePins(tx contractsorm.Query, id uint, update func([]string, bool) ([]string, error)) error {
	settings, err := lockedSettings(tx, id)
	if err != nil {
		return err
	}
	var stored []entities.WorkspacePin
	if err := tx.Model(&entities.WorkspacePin{}).Where("user_id = ?", id).Order("position asc").Get(&stored); err != nil {
		return err
	}
	keys := make([]string, len(stored))
	for index, pin := range stored {
		keys[index] = pin.AppKey
	}
	keys, err = update(keys, settings.PinsCustomized)
	if err != nil {
		return err
	}
	remove := tx.Model(&entities.WorkspacePin{}).Where("user_id = ?", id)
	if len(keys) > 0 {
		remove = remove.Where("app_key NOT IN ?", keys)
	}
	if _, err := remove.Delete(&entities.WorkspacePin{}); err != nil {
		return err
	}
	for index, key := range keys {
		_, err := tx.Exec("INSERT INTO "+(entities.WorkspacePin{}).TableName()+" (user_id, app_key, position, created_at) VALUES (?, ?, ?, ?) ON CONFLICT (user_id, app_key) DO UPDATE SET position = excluded.position", id, key, index+1, time.Now())
		if err != nil {
			return err
		}
	}
	settings.PinsCustomized = true
	return storeSettings(tx, id, settings)
}

func updateTenantPins(tx database.TenantDB, id uint, update func([]string, bool) ([]string, error)) error {
	settings, err := lockedTenantSettings(tx, id)
	if err != nil {
		return err
	}
	keys, err := tenantPinsIn(tx, id)
	if err != nil {
		return err
	}
	keys, err = update(keys, settings.PinsCustomized)
	if err != nil {
		return err
	}
	remove := tx.Model(&entities.MemberWorkspacePin{}).Where("user_id = ?", id)
	if len(keys) > 0 {
		remove = remove.Where("app_key NOT IN ?", keys)
	}
	if _, err := remove.Delete(&entities.MemberWorkspacePin{}); err != nil {
		return err
	}
	for index, key := range keys {
		if err := upsertTenantPin(tx, entities.MemberWorkspacePin{UserID: id, AppKey: key, Position: int64(index + 1)}); err != nil {
			return err
		}
	}
	settings.PinsCustomized = true
	return storeTenantSettings(tx, id, settings)
}

// SetTablePageSize serializes a single preference update with existing display
// and pin updates, preserving the other fields in the stored JSON.
func (*WorkspacePreferences) SetTablePageSize(ctx context.Context, id uint, key string, size int) error {
	if err := personalUser(id); err != nil {
		return err
	}
	if !domain.ValidTablePageSize(key, size) {
		return fmt.Errorf("invalid table preference")
	}
	change := func(s domain.WorkspaceSettings) (domain.WorkspaceSettings, error) {
		s = s.Normalize()
		if s.TablePageSizes == nil {
			s.TablePageSizes = make(map[string]int)
		}
		if _, ok := s.TablePageSizes[key]; !ok && len(s.TablePageSizes) >= 200 {
			return s, fmt.Errorf("table preference limit reached")
		}
		s.TablePageSizes[key] = size
		return s, nil
	}
	return updateTableSettings(ctx, id, change)
}

func (*WorkspacePreferences) SetTableColumns(ctx context.Context, id uint, key string, hidden []string) error {
	if err := personalUser(id); err != nil {
		return err
	}
	if !domain.ValidTableColumns(key, hidden) {
		return fmt.Errorf("invalid table preference")
	}
	return updateTableSettings(ctx, id, func(s domain.WorkspaceSettings) (domain.WorkspaceSettings, error) {
		s = s.Normalize()
		if s.TableColumns == nil {
			s.TableColumns = map[string][]string{}
		}
		if _, ok := s.TableColumns[key]; !ok && len(s.TableColumns) >= 200 {
			return s, fmt.Errorf("table preference limit reached")
		}
		s.TableColumns[key] = append([]string{}, hidden...)
		return s, nil
	})
}

func updateTableSettings(ctx context.Context, id uint, change func(domain.WorkspaceSettings) (domain.WorkspaceSettings, error)) error {
	defer requestmemo.Forget(ctx)
	if kernelscope.From(ctx).Tenant != 0 {
		tenant, err := facades.TenantDB(ctx)
		if err != nil {
			return err
		}
		return tenant.Transaction(func(tx database.TenantDB) error {
			s, err := lockedTenantSettings(tx, id)
			if err != nil {
				return err
			}
			s, err = change(s)
			if err != nil {
				return err
			}
			return storeTenantSettings(tx, id, s)
		})
	}
	return facades.Orm().WithContext(ctx).Transaction(func(tx contractsorm.Query) error {
		s, err := lockedSettings(tx, id)
		if err != nil {
			return err
		}
		s, err = change(s)
		if err != nil {
			return err
		}
		return storeSettings(tx, id, s)
	})
}
