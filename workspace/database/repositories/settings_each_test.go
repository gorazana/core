package repositories

import (
	"reflect"
	"testing"
	"time"

	contractsorm "github.com/goravel/framework/contracts/database/orm"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/workspace/database/entities"
	"github.com/gorazana/core/workspace/domain"
)

// PERF-F15a: SettingsEach equals Settings for every user: stored rows are
// decoded over the defaults, missing rows give the defaults, and another
// tenant's rows with the same user IDs never mix in.
func TestSettingsEachEqualsSettings(t *testing.T) {
	_, landlord, tenant := preferencesDB(t)
	at := time.Date(2026, 11, 15, 9, 0, 0, 0, time.UTC)
	other := database.NewTenantDB(4, "", landlord, func(fn func(contractsorm.Query) error) error { return fn(landlord) })
	stored := map[uint]string{
		1: `{"language":"fr","time_zone":"Europe/Paris","order":["a","b"]}`,
		2: `{"time_zone":"America/New_York"}`,
	}
	for id, value := range stored {
		if err := upsertTenantSetting(tenant, entities.MemberWorkspaceSetting{TenantColumn: database.TenantColumn{TenantID: 3}, UserID: id, Settings: value, UpdatedAt: at.UnixMilli()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := upsertTenantSetting(other, entities.MemberWorkspaceSetting{TenantColumn: database.TenantColumn{TenantID: 4}, UserID: 3, Settings: `{"language":"de"}`, UpdatedAt: at.UnixMilli()}); err != nil {
		t.Fatal(err)
	}
	if err := upsertSetting(landlord, entities.WorkspaceSetting{UserID: 3, Settings: `{"language":"es"}`, UpdatedAt: at}); err != nil {
		t.Fatal(err)
	}
	ids := []uint{1, 2, 3, 0, 1}
	got, err := tenantSettingsIn(tenant, distinctIDs(ids))
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint]domain.WorkspaceSettings{1: decodeSettings(stored[1]), 2: decodeSettings(stored[2]), 3: domain.DefaultWorkspaceSettings()}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("tenant settings = %+v, want %+v", got, want)
	}
	if got[1].Language != "fr" || len(got[1].Order) != 2 {
		t.Fatalf("stored settings not decoded: %+v", got[1])
	}
	got, err = landlordSettingsIn(landlord, distinctIDs(ids))
	if err != nil {
		t.Fatal(err)
	}
	want = map[uint]domain.WorkspaceSettings{1: domain.DefaultWorkspaceSettings(), 2: domain.DefaultWorkspaceSettings(), 3: decodeSettings(`{"language":"es"}`)}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("landlord settings = %+v, want %+v", got, want)
	}
	// More than one chunk.
	many := make([]uint, 0, 700)
	for id := uint(1); id <= 700; id++ {
		many = append(many, id)
	}
	got, err = tenantSettingsIn(tenant, many)
	if err != nil || len(got) != 700 || got[1].Language != "fr" || !reflect.DeepEqual(got[600], domain.DefaultWorkspaceSettings()) {
		t.Fatalf("chunked = %d %v", len(got), err)
	}
}
