package repositories

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"time"

	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsorm "github.com/goravel/framework/contracts/database/orm"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/requestmemo"
	"github.com/gorazana/core/workspace/database/entities"
	"github.com/gorazana/core/workspace/database/mappers"
	"github.com/gorazana/core/workspace/domain"
)

type WorkspacePreferences struct{}

var _ contracts.WorkspacePreferences = (*WorkspacePreferences)(nil)
var _ contracts.WorkspaceSettingsBatch = (*WorkspacePreferences)(nil)
var _ contracts.WorkspacePinsUpdater = (*WorkspacePreferences)(nil)

func NewWorkspacePreferences() *WorkspacePreferences { return &WorkspacePreferences{} }

// personalUser refuses user id 0: personal state belongs to a User account
// (ADR-23 R59.9), and every caller resolves it with http.PersonalAccount.
func personalUser(userID uint) error {
	if userID == 0 {
		return kernelerrs.New(kernelerrs.Invalid, "core.workspace.user_required", "core.errors.invalid")
	}
	return nil
}

func (*WorkspacePreferences) Pins(ctx context.Context, userID uint) ([]string, error) {
	if err := personalUser(userID); err != nil {
		return nil, err
	}
	if kernelscope.From(ctx).Tenant != 0 {
		return tenantPins(ctx, userID)
	}
	var pins []entities.WorkspacePin
	if err := facades.Orm().WithContext(ctx).Query().Where("user_id = ?", userID).Order("position asc").Get(&pins); err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(pins))
	for _, pin := range pins {
		keys = append(keys, pin.AppKey)
	}
	return keys, nil
}

func (p *WorkspacePreferences) Pin(ctx context.Context, userID uint, appKey string) error {
	if err := personalUser(userID); err != nil {
		return err
	}
	tenant := kernelscope.From(ctx).Tenant != 0
	return p.UpdatePins(ctx, userID, func(keys []string, _ bool) ([]string, error) {
		if tenant {
			keys = slices.DeleteFunc(keys, func(key string) bool { return key == appKey })
		} else if slices.Contains(keys, appKey) {
			return keys, nil
		}
		return append(keys, appKey), nil
	})
}

func (p *WorkspacePreferences) Unpin(ctx context.Context, userID uint, appKey string) error {
	if err := personalUser(userID); err != nil {
		return err
	}
	return p.UpdatePins(ctx, userID, func(keys []string, _ bool) ([]string, error) {
		return slices.DeleteFunc(keys, func(key string) bool { return key == appKey }), nil
	})
}

func (*WorkspacePreferences) RecordVisit(ctx context.Context, userID uint, appKey string, at time.Time) error {
	if err := personalUser(userID); err != nil {
		return err
	}
	if kernelscope.From(ctx).Tenant != 0 {
		return tenantRecordVisit(ctx, userID, appKey, at)
	}
	return upsertVisit(facades.Orm().WithContext(ctx).Query(), entities.WorkspaceVisit{UserID: userID, AppKey: appKey, VisitedAt: at})
}

// The landlord preference writes are single upserts too (PERF-F13).
func upsertVisit(query contractsorm.Query, visit entities.WorkspaceVisit) error {
	_, err := query.Exec("INSERT INTO "+visit.TableName()+" (user_id, app_key, visited_at) VALUES (?, ?, ?) ON CONFLICT (user_id, app_key) DO UPDATE SET visited_at = excluded.visited_at",
		visit.UserID, visit.AppKey, visit.VisitedAt)
	return err
}

func upsertSetting(query contractsorm.Query, setting entities.WorkspaceSetting) error {
	_, err := query.Exec("INSERT INTO "+setting.TableName()+" (user_id, settings, updated_at) VALUES (?, ?, ?) ON CONFLICT (user_id) DO UPDATE SET settings = excluded.settings, updated_at = excluded.updated_at",
		setting.UserID, setting.Settings, setting.UpdatedAt)
	return err
}

func (*WorkspacePreferences) RecentVisits(ctx context.Context, userID uint, limit int) ([]domain.WorkspaceVisit, error) {
	if err := personalUser(userID); err != nil {
		return nil, err
	}
	if kernelscope.From(ctx).Tenant != 0 {
		return tenantVisits(ctx, userID, limit)
	}
	var records []entities.WorkspaceVisit
	if err := facades.Orm().WithContext(ctx).Query().Where("user_id = ?", userID).Order("visited_at desc").Limit(limit).Get(&records); err != nil {
		return nil, err
	}
	visits := make([]domain.WorkspaceVisit, 0, len(records))
	for _, record := range records {
		visits = append(visits, mappers.WorkspaceVisitToDomain(record))
	}
	return visits, nil
}

// decodeSettings layers stored JSON over the defaults, so preferences added
// later start from their default values.
func decodeSettings(stored string) domain.WorkspaceSettings {
	settings := domain.DefaultWorkspaceSettings()
	if stored != "" {
		_ = json.Unmarshal([]byte(stored), &settings)
	}
	return settings.Normalize()
}

// Settings is read once per request or job attempt and user (PERF-F6): the
// locale resolver reads it for every translated string. Each caller gets its
// own copy; SaveSettings drops the memo.
func (p *WorkspacePreferences) Settings(ctx context.Context, userID uint) (domain.WorkspaceSettings, error) {
	if err := personalUser(userID); err != nil {
		return domain.DefaultWorkspaceSettings(), err
	}
	settings, err := requestmemo.Load(ctx, requestmemo.KeyFor(ctx, "workspace.settings", userID, ""), func(ctx context.Context) (domain.WorkspaceSettings, error) {
		return p.settings(ctx, userID)
	})
	settings.Order = slices.Clone(settings.Order)
	settings.TablePageSizes = maps.Clone(settings.TablePageSizes)
	settings.TableColumns = maps.Clone(settings.TableColumns)
	for key, hidden := range settings.TableColumns {
		settings.TableColumns[key] = slices.Clone(hidden)
	}
	return settings, err
}

func (*WorkspacePreferences) settings(ctx context.Context, userID uint) (domain.WorkspaceSettings, error) {
	if kernelscope.From(ctx).Tenant != 0 {
		return tenantSettings(ctx, userID)
	}
	var records []entities.WorkspaceSetting
	if err := facades.Orm().WithContext(ctx).Query().Where("user_id = ?", userID).Limit(1).Get(&records); err != nil {
		return domain.DefaultWorkspaceSettings(), err
	}
	if len(records) == 0 {
		return domain.DefaultWorkspaceSettings(), nil
	}
	return decodeSettings(records[0].Settings), nil
}

// settingsChunk bounds the IDs of one batch settings statement.
const settingsChunk = 500

// SettingsEach is Settings for several users in ctx's realm (PERF-F15a):
// one statement per 500 IDs. Users without a stored row get the defaults.
// The request memo is neither read nor filled, so a partial batch never
// answers a later Settings call.
func (*WorkspacePreferences) SettingsEach(ctx context.Context, ids []uint) (map[uint]domain.WorkspaceSettings, error) {
	distinct := distinctIDs(ids)
	if len(distinct) == 0 {
		return map[uint]domain.WorkspaceSettings{}, nil
	}
	if kernelscope.From(ctx).Tenant != 0 {
		t, err := facades.TenantDB(ctx)
		if err != nil {
			return map[uint]domain.WorkspaceSettings{}, err
		}
		return tenantSettingsIn(t, distinct)
	}
	return landlordSettingsIn(facades.Orm().WithContext(ctx).Query(), distinct)
}

func distinctIDs(ids []uint) []uint {
	seen := make(map[uint]bool, len(ids))
	out := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func idValues(ids []uint) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

func landlordSettingsIn(query contractsorm.Query, ids []uint) (map[uint]domain.WorkspaceSettings, error) {
	out := make(map[uint]domain.WorkspaceSettings, len(ids))
	for start := 0; start < len(ids); start += settingsChunk {
		chunk := ids[start:min(start+settingsChunk, len(ids))]
		var records []entities.WorkspaceSetting
		if err := query.Model(&entities.WorkspaceSetting{}).WhereIn("user_id", idValues(chunk)).Get(&records); err != nil {
			return map[uint]domain.WorkspaceSettings{}, err
		}
		for _, record := range records {
			out[record.UserID] = decodeSettings(record.Settings)
		}
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			out[id] = domain.DefaultWorkspaceSettings()
		}
	}
	return out, nil
}

func (*WorkspacePreferences) SaveSettings(ctx context.Context, userID uint, settings domain.WorkspaceSettings) error {
	if err := personalUser(userID); err != nil {
		return err
	}
	defer requestmemo.Forget(ctx)
	if kernelscope.From(ctx).Tenant != 0 {
		tenant, err := facades.TenantDB(ctx)
		if err != nil {
			return err
		}
		return tenant.Transaction(func(tx database.TenantDB) error { return saveTenantDisplaySettings(tx, userID, settings) })
	}
	return facades.Orm().WithContext(ctx).Transaction(func(tx contractsorm.Query) error {
		return saveDisplaySettings(tx, userID, settings)
	})
}
