package http

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/usecases"
)

type shellCounterSource func(context.Context, uint) (int, error)

func (s shellCounterSource) Count(ctx context.Context, actorID uint) (int, error) {
	return s(ctx, actorID)
}

type shellCounterPreferences struct{ contracts.WorkspacePreferences }

func (shellCounterPreferences) Pins(context.Context, uint) ([]string, error) { return nil, nil }

func TestShellCounterUsesOwnerAbilityAndReusesReadResults(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		registered, allowed, cached bool
		count                       int
		err                         error
		want, reads                 int
	}{
		{name: "uninstalled"},
		{name: "denied", registered: true, count: 9},
		{name: "owner ability", registered: true, allowed: true, count: 9, want: 9, reads: 1},
		{name: "cached", registered: true, allowed: true, cached: true, count: 9, want: 9, reads: 1},
		{name: "cached zero", registered: true, allowed: true, cached: true, reads: 1},
		{name: "negative", registered: true, allowed: true, count: -1, reads: 1},
		{name: "unavailable", registered: true, allowed: true, err: errors.New("unavailable"), reads: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry := workspace.NewRegistry()
			reads := 0
			if tc.registered {
				registry.AddCounter("example", "owner.counter.read", shellCounterSource(func(_ context.Context, actorID uint) (int, error) {
					reads++
					if actorID != 42 {
						t.Fatalf("wrong actor %d", actorID)
					}
					return tc.count, tc.err
				}))
			}
			allows := func(ability string) bool {
				if ability != "owner.counter.read" {
					t.Fatalf("used undeclared ability %q", ability)
				}
				return tc.allowed
			}
			var state usecases.Shell
			if tc.cached {
				if err := registry.Register(contracts.WorkspaceApp{Key: "example", Name: "Example", Icon: "inbox", Group: "work", Tone: "blue", Href: "/example", Ability: "owner.counter.read", Primary: true}); err != nil {
					t.Fatal(err)
				}
				var err error
				state, err = usecases.NewWorkspace(registry, shellCounterPreferences{}, nil).Shell(context.Background(), 42, allows)
				if err != nil {
					t.Fatal(err)
				}
			}
			if count := shellCounter(context.Background(), 42, "example", registry, state, allows); count != tc.want {
				t.Fatalf("count = %d, want %d", count, tc.want)
			}
			if reads != tc.reads {
				t.Fatalf("read source %d times, want %d", reads, tc.reads)
			}
		})
	}
}
