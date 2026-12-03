package entitlement

import "github.com/gorazana/core/kernel/extension"

// Feature declares a feature key, label and default availability.
type Feature struct {
	Key     string
	Label   string
	Default bool
}

// Features declares features under their contributing module's name.
var Features = extension.Define("core.features", extension.Options[Feature]{
	Key: func(f Feature) string { return f.Key },
})
