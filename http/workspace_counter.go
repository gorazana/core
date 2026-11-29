package http

import (
	"context"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace/usecases"
)

// shellCounter uses the owner's registered ability and source, reusing a
// sidebar result when available. Missing or unavailable optional sources add
// nothing to the shell's combined inbox count.
func shellCounter(ctx context.Context, actorID uint, app string, registry contracts.WorkspaceRegistry, state usecases.Shell, allows usecases.Authorizer) int {
	for _, counter := range registry.Counters() {
		if counter.App != app {
			continue
		}
		if counter.Source == nil || counter.Ability == "" || allows == nil || !allows(counter.Ability) {
			return 0
		}
		if count, read := state.Badge(app); read {
			return max(0, count)
		}
		count, err := counter.Source.Count(ctx, actorID)
		if err != nil {
			return 0
		}
		return max(0, count)
	}
	return 0
}
