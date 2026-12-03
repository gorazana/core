package security

import "github.com/gorazana/core/kernel/extension"

// Permission declares an action that a module allows roles to grant.
type Permission struct {
	Name         string // "<module>.<resource>.<action>".
	Label        string // Translation key.
	Installation bool   // Granted outside any tenant when true.
}

// Declarations declares permissions under their contributing module's name.
var Declarations = extension.Define("core.permissions", extension.Options[Permission]{
	Key: func(p Permission) string { return p.Name },
})
