package ui

import (
	"io/fs"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// RouteKey gives a stable UI capability an explicitly owned named route.
type RouteKey struct {
	Key   string
	Route string
}

// HelpItem declares module help content and its optional application route.
type HelpItem struct {
	Key   string
	Title string
	Body  fs.FS
	Route string
}

var (
	// Pages declares the UI compiler input owned by each module.
	Pages = extension.Define("core.ui.pages", extension.Options[Module]{
		Key: func(m Module) string { return string(m.ID) }, Keys: extension.SharedKeys,
		Validate: func(owner string, m Module) error {
			if string(m.ID) != owner {
				return errs.New(errs.Invalid, "core.ui.invalid_owner", "")
			}
			return nil
		},
	})
	// RouteKeys exposes only explicit semantic route keys to UI consumers.
	RouteKeys = extension.Define("core.ui.route_keys", extension.Options[RouteKey]{
		Key: func(r RouteKey) string { return r.Key }, Keys: extension.SharedKeys,
	})
	// Help declares help content under the contributing module's namespace.
	Help = extension.Define("core.ui.help", extension.Options[HelpItem]{
		Key: func(item HelpItem) string { return item.Key },
	})
)
