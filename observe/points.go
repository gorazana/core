package observe

import (
	"reflect"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// SensitiveKeys excludes every value of each named context key type from logs.
var SensitiveKeys = extension.Define("core.sensitive_keys", extension.Options[any]{
	Keys: extension.Unkeyed,
	Validate: func(_ string, key any) error {
		typ := reflect.TypeOf(key)
		if typ == nil || typ.Name() == "" || typ.PkgPath() == "" || !typ.Comparable() {
			return errs.New(errs.Invalid, "core.observe.invalid_context_key", "")
		}
		return nil
	},
})
