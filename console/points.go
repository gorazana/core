package console

import (
	frameworkconsole "github.com/goravel/framework/contracts/console"
	"github.com/gorazana/core/kernel/extension"
)

// Commands declares Artisan commands in module dependency order.
var Commands = extension.Define("core.commands", extension.Options[frameworkconsole.Command]{
	Key: func(command frameworkconsole.Command) string { return command.Signature() }, Keys: extension.SharedKeys,
})
