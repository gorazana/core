package console

import (
	"context"
	"time"

	frameworkconsole "github.com/goravel/framework/contracts/console"

	"github.com/gorazana/core/internal/system"
	"github.com/gorazana/core/kernel/extension"
)

// Commands declares Artisan commands in module dependency order.
var Commands = extension.Define("core.commands", extension.Options[frameworkconsole.Command]{
	Key: func(command frameworkconsole.Command) string { return command.Signature() }, Keys: extension.SharedKeys,
})

// Artisan returns every command of Commands in s, in the same order, each
// wrapped so that Handle (and Shutdown, when the command implements
// Goravel's console.Shutdownable) receives a console.Context whose
// context.Context is system.Context of the original. Signature,
// Description and Extend are the command's own, so WithCommandsFilter,
// GuardArtisan, list and help are unchanged. It is the only value the
// generated bootstrap passes to WithCommands (ADR-23 R59.10).
func Artisan(s extension.Source) []frameworkconsole.Command {
	commands := Commands.All(s)
	wrapped := make([]frameworkconsole.Command, len(commands))
	for i, command := range commands {
		if _, ok := command.(frameworkconsole.Shutdownable); ok {
			wrapped[i] = systemShutdownable{systemCommand{command}}
			continue
		}
		wrapped[i] = systemCommand{command}
	}
	return wrapped
}

// systemCommand runs the command's Handle as System in installation scope.
type systemCommand struct{ frameworkconsole.Command }

func (c systemCommand) Handle(ctx frameworkconsole.Context) error {
	return c.Command.Handle(systemContext{ctx, system.Context(ctx)})
}

// systemShutdownable also runs the command's Shutdown as System. Only a
// command that implements Shutdownable is wrapped with it.
type systemShutdownable struct{ systemCommand }

func (c systemShutdownable) Shutdown(ctx frameworkconsole.Context) error {
	return c.Command.(frameworkconsole.Shutdownable).Shutdown(systemContext{ctx, system.Context(ctx)})
}

// systemContext is Goravel's console context whose context.Context carries
// the System actor. Cancellation and deadline are the original's.
type systemContext struct {
	frameworkconsole.Context
	ctx context.Context
}

func (c systemContext) Deadline() (time.Time, bool) { return c.ctx.Deadline() }
func (c systemContext) Done() <-chan struct{}       { return c.ctx.Done() }
func (c systemContext) Err() error                  { return c.ctx.Err() }
func (c systemContext) Value(key any) any           { return c.ctx.Value(key) }
