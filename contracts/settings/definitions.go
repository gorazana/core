package settings

import (
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// Type is the value type declared by a setting. Its zero value is invalid.
type Type uint8

const (
	TypeString Type = iota + 1
	TypeInt
	TypeBool
	TypeDuration // A Go duration string, such as "90s".
	TypeEnum
	TypeJSON
)

// Definition declares a setting and the levels and permissions for editing it.
type Definition struct {
	Key      string
	Type     Type
	Default  any
	Options  []string
	Levels   []string
	Personal bool
	Secret   bool
	Edit     string
	Validate func(value any) error
}

// Definitions declares settings under their contributing module's keys.
var Definitions = extension.Define("core.settings", extension.Options[Definition]{
	Key: func(d Definition) string { return d.Key },
	Validate: func(_ string, d Definition) error {
		if d.Type < TypeString || d.Type > TypeJSON {
			return errs.New(errs.Invalid, "core.settings.invalid_type", "")
		}
		return nil
	},
})
