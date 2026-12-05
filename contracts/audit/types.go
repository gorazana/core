package audit

import "github.com/gorazana/core/kernel/extension"

// Type declares an audit event name and payload version.
type Type struct {
	Name    string
	Version int
}

// Types declares audit types under their contributing module's name.
var Types = extension.Define("core.audit", extension.Options[Type]{
	Key: func(t Type) string { return t.Name },
})
