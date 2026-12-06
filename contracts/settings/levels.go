package settings

import (
	"context"

	"github.com/gorazana/core/kernel/extension"
)

// Level is one step of the settings chain from installation through tenant to
// user. Providers may insert their own levels between tenant and user.
type Level struct {
	Name    string
	Rank    int                                            // Lower ranks are broader; the narrowest value set wins.
	Current func(ctx context.Context) (id string, ok bool) // The instance applying to the caller.
}

// Levels declares setting levels by their shared names.
var Levels = extension.Define("settings.levels", extension.Options[Level]{
	Key:  func(l Level) string { return l.Name },
	Keys: extension.SharedKeys,
})
