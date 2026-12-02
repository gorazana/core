package notify

import "github.com/gorazana/core/kernel/extension"

// Type declares a notification name and label.
type Type struct {
	Name  string
	Label string
}

// Types declares notification types under their contributing module's name.
var Types = extension.Define("core.notifications", extension.Options[Type]{
	Key: func(t Type) string { return t.Name },
})
