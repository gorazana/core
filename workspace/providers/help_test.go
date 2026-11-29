package providers

import (
	"context"
	c "github.com/gorazana/core/contracts"
	"testing"
)

func TestHelpChecksRejectWrongActorScopeAndCancellation(t *testing.T) {
	for _, task := range helpDefinitions().Tasks {
		t.Run(task.Key, func(t *testing.T) {
			for _, test := range []struct {
				ctx   context.Context
				actor c.HelpActor
			}{
				{context.Background(), c.NewHelpActor(0, 0, task.Audience, []string{task.Ability}, []string{"core"})},
				{context.Background(), c.NewHelpActor(1, 99, task.Audience, []string{task.Ability}, []string{"core"})},
				{c.WithTenantScope(context.Background(), c.TenantScope{TenantID: 2, Connection: "synthetic"}), c.NewHelpActor(1, 1, task.Audience, []string{task.Ability}, []string{"core"})},
				{context.Background(), c.NewHelpActor(1, 0, task.Audience, []string{task.Ability}, nil)},
			} {
				done, err := task.Done(test.ctx, test.actor)
				if done || err == nil {
					t.Fatal("accepted foreign/missing scope or actor", done, err)
				}
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if done, err := task.Done(ctx, c.NewHelpActor(1, 0, task.Audience, []string{task.Ability}, []string{"core"})); done || err != context.Canceled {
				t.Fatal(done, err)
			}
			if task.Ability != "" {
				tenant := uint(1)
				ctx := c.WithTenantScope(context.Background(), c.TenantScope{TenantID: tenant, Connection: "synthetic"})
				if task.Audience == c.HelpPlatformOperator {
					tenant = 0
					ctx = context.Background()
				}
				if done, err := task.Done(ctx, c.NewHelpActor(1, tenant, task.Audience, nil, []string{"core"})); done || err == nil {
					t.Fatal("accepted revoked ability")
				}
			}
		})
	}
}
func TestHelpCheckPreservesContextAndFailure(t *testing.T) {
	ctx := c.WithTenantScope(context.Background(), c.TenantScope{TenantID: 7, Connection: "synthetic"})
	actor := c.NewHelpActor(3, 7, c.HelpMember, nil, []string{"core"})
	calls := 0
	check := helpCheck(c.HelpMember, "", func(got context.Context, a c.HelpActor) (bool, error) {
		calls++
		if got != ctx || a.UserID() != 3 {
			t.Fatal("lost context or actor")
		}
		return true, nil
	})
	if done, err := check(ctx, actor); !done || err != nil || calls != 1 {
		t.Fatal(done, err, calls)
	}
}
