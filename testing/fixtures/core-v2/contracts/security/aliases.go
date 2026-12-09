// Package security models the current declaration API at a simulated major path.
package security

import core "github.com/gorazana/core/contracts/security"

type Availability = core.Availability
type Permission = core.Permission

const (
	IdentityBinding    = core.IdentityBinding
	PermissionsBinding = core.PermissionsBinding
	TenantOnly         = core.TenantOnly
	InstallationOnly   = core.InstallationOnly
	Everywhere         = core.Everywhere
)

var Declarations = core.Declarations
