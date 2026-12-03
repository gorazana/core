package i18n

import (
	"io/fs"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// Catalogue contains locale JSON files under one module namespace.
type Catalogue struct {
	Namespace string
	Files     fs.FS
}

// Catalogues declares each module's translation namespace.
var Catalogues = extension.Define("core.lang", extension.Options[Catalogue]{
	Key: func(c Catalogue) string { return c.Namespace }, Keys: extension.SharedKeys,
	Validate: func(owner string, c Catalogue) error {
		if c.Namespace != owner || c.Files == nil {
			return errs.New(errs.Invalid, "core.i18n.invalid_catalogue", "")
		}
		return nil
	},
})
