package security

import (
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// Availability says in which catalogue a permission can be granted.
type Availability uint8

const (
	TenantOnly       Availability = iota // Default: inside a tenant.
	InstallationOnly                     // Outside any tenant.
	Everywhere                           // Both catalogues.
)

// Permission declares an action that a module allows roles to grant.
type Permission struct {
	Name      string // "<module>.<resource>.<action>".
	Label     string // Translation key.
	Available Availability
}

// Declarations declares permissions under their contributing module's name.
var Declarations = extension.Define("core.permissions", extension.Options[Permission]{
	Key: func(p Permission) string { return p.Name },
	Validate: func(_ string, p Permission) error {
		if p.Available > Everywhere {
			return errs.New(errs.Invalid, "core.permissions.invalid_availability", "")
		}
		return nil
	},
})
