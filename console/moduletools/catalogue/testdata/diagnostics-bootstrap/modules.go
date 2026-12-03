package bootstrap

import "github.com/gorazana/core/module"

var selectedModules []module.Module
var compositionCalls int

func Modules() []module.Module {
	compositionCalls++
	return selectedModules
}
