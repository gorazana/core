package repositories

import (
	"context"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/workspace/domain"
)

// Every read and write of the preferences store refuses user id 0 before
// any query (ADR-23 R59.9): no row is ever kept for an actor without
// personal state.
func TestPreferencesRefuseUserZero(t *testing.T) {
	p := NewWorkspacePreferences()
	for _, tenant := range []kernelscope.TenantID{0, 3} {
		ctx := kernelscope.WithTenant(context.Background(), tenant)
		_, pins := p.Pins(ctx, 0)
		_, visits := p.RecentVisits(ctx, 0, 5)
		settings, read := p.Settings(ctx, 0)
		for name, err := range map[string]error{
			"Pins": pins, "RecentVisits": visits, "Settings": read,
			"Pin":              p.Pin(ctx, 0, "notes"),
			"Unpin":            p.Unpin(ctx, 0, "notes"),
			"RecordVisit":      p.RecordVisit(ctx, 0, "notes", time.Now()),
			"SaveSettings":     p.SaveSettings(ctx, 0, domain.DefaultWorkspaceSettings()),
			"UpdatePins":       p.UpdatePins(ctx, 0, func(keys []string, _ bool) ([]string, error) { return keys, nil }),
			"SetTablePageSize": p.SetTablePageSize(ctx, 0, "notes.index", 50),
			"SetTableColumns":  p.SetTableColumns(ctx, 0, "notes.index", []string{"owner"}),
		} {
			if errs.KindOf(err) != errs.Invalid {
				t.Fatalf("tenant %d %s(0) = %v, want Invalid", tenant, name, err)
			}
		}
		if settings.Theme != domain.DefaultWorkspaceSettings().Theme {
			t.Fatalf("Settings(0) = %+v, want the defaults", settings)
		}
	}
}
