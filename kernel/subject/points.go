package subject

import "github.com/gorazana/core/kernel/extension"

var (
	// Types lets owners declare the record kinds that other modules may link to.
	Types = extension.Define[Type]("core.subjects", extension.Options[Type]{
		Key: func(typ Type) string { return typ.Kind },
	})
	// References lets owners declare the links they hold to other records.
	References = extension.Define[Reference]("core.references", extension.Options[Reference]{
		Key: func(reference Reference) string { return reference.Name },
	})
)
