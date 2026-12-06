package security

import (
	"regexp"
	"strings"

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

// permissionName is <module>.<resource>.<action> (PERM-01).
var (
	permissionName = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	ownerName      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
)

// Declarations declares permissions under their contributing module's name.
// A name is "<module>.<resource>.<action>" of at most 100 characters whose
// first segment is the contributing module (core.permissions.invalid_name).
var Declarations = extension.Define("core.permissions", extension.Options[Permission]{
	Key: func(p Permission) string { return p.Name },
	Validate: func(owner string, p Permission) error {
		first, _, _ := strings.Cut(p.Name, ".")
		if len(p.Name) > 100 || len(owner) > 100 || !permissionName.MatchString(p.Name) || !ownerName.MatchString(owner) || first != owner {
			return errs.New(errs.Invalid, "core.permissions.invalid_name", "")
		}
		if p.Available > Everywhere {
			return errs.New(errs.Invalid, "core.permissions.invalid_availability", "")
		}
		return nil
	},
})
