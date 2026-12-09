package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

// refusingPreferences fails the test on any store call.
type refusingPreferences struct {
	contracts.WorkspacePreferences
	t *testing.T
}

func (p refusingPreferences) fail(name string) {
	p.t.Helper()
	p.t.Fatalf("%s reached the store for actor 0", name)
}
func (p refusingPreferences) Pins(context.Context, uint) ([]string, error) {
	p.fail("Pins")
	return nil, nil
}
func (p refusingPreferences) Pin(context.Context, uint, string) error   { p.fail("Pin"); return nil }
func (p refusingPreferences) Unpin(context.Context, uint, string) error { p.fail("Unpin"); return nil }
func (p refusingPreferences) RecordVisit(context.Context, uint, string, time.Time) error {
	p.fail("RecordVisit")
	return nil
}
func (p refusingPreferences) RecentVisits(context.Context, uint, int) ([]domain.WorkspaceVisit, error) {
	p.fail("RecentVisits")
	return nil, nil
}
func (p refusingPreferences) Settings(context.Context, uint) (domain.WorkspaceSettings, error) {
	p.fail("Settings")
	return domain.WorkspaceSettings{}, nil
}
func (p refusingPreferences) SaveSettings(context.Context, uint, domain.WorkspaceSettings) error {
	p.fail("SaveSettings")
	return nil
}
func (p refusingPreferences) UpdatePins(context.Context, uint, func([]string, bool) ([]string, error)) error {
	p.fail("UpdatePins")
	return nil
}

type refusingCounter struct{ t *testing.T }

func (c refusingCounter) Count(context.Context, uint) (int, error) {
	c.t.Fatal("a badge counter ran for actor 0")
	return 0, nil
}

// actorID 0 means "no personal state" (ADR-23 R59.9): reads give the
// defaults, a visit is skipped and writes are Forbidden, all without a store
// call.
func TestNoPersonalStateForActorZero(t *testing.T) {
	reg := workspace.NewRegistry()
	if err := reg.Register(
		contracts.WorkspaceApp{Key: "notes", Name: "Notes", Icon: "dashboard", Href: "/notes", Ability: "notes.view", Order: 10},
		contracts.WorkspaceApp{Key: "tasks", Name: "Tasks", Icon: "dashboard", Href: "/tasks", Ability: "notes.view", Order: 20},
	); err != nil {
		t.Fatal(err)
	}
	reg.AddCounter("notes", "notes.view", refusingCounter{t})
	ws := usecases.NewWorkspace(reg, refusingPreferences{t: t}, nil)
	allows := func(string) bool { return true }
	ctx := context.Background()
	shell, err := ws.Shell(ctx, 0, allows)
	if err != nil || len(shell.Pinned) != 2 || shell.Pinned[0].Key != "notes" || len(shell.Badges) != 0 {
		t.Fatalf("shell = %+v, %v", shell, err)
	}
	if settings, err := ws.Settings(ctx, 0); err != nil || settings.Theme != domain.DefaultWorkspaceSettings().Theme {
		t.Fatalf("settings = %+v, %v", settings, err)
	}
	if home := ws.Home(ctx, 0, shell.Apps, allows); len(home.Visits) != 0 || len(home.Warnings) != 0 {
		t.Fatalf("home = %+v", home)
	}
	if err := ws.Visit(ctx, 0, "notes"); err != nil {
		t.Fatalf("visit = %v", err)
	}
	for name, write := range map[string]func() error{
		"SaveSettings":   func() error { return ws.SaveSettings(ctx, 0, domain.DefaultWorkspaceSettings(), false) },
		"SetHomeVisible": func() error { return ws.SetHomeVisible(ctx, 0, "notes", false, allows) },
		"Arrange":        func() error { return ws.Arrange(ctx, 0, []string{"notes"}, allows) },
		"Move":           func() error { return ws.Move(ctx, 0, "notes", true, allows) },
		"Pin":            func() error { return ws.Pin(ctx, 0, "notes", allows) },
		"Unpin":          func() error { return ws.Unpin(ctx, 0, "notes", allows) },
	} {
		if err := write(); errs.KindOf(err) != errs.Forbidden || errs.CodeOf(err) != "core.workspace.personal_state_unavailable" {
			t.Fatalf("%s(0) = %v, want Forbidden core.workspace.personal_state_unavailable", name, err)
		}
	}
}
