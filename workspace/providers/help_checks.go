package providers

import (
	"context"
	c "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

func helpPins(ctx context.Context, a c.HelpActor) (bool, error) {
	p, err := facades.Resolve[c.WorkspacePreferences](c.WorkspacePreferencesBinding)
	if err != nil {
		return false, err
	}
	pins, err := p.Pins(ctx, a.UserID())
	return len(pins) > 0, err
}
