package target

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/foundation"
)

// Run serves the application's selected non-HTTP runners until ctx is canceled
// or Goravel stops the application. It requires SetupFor followed by Create and
// must be called only once, instead of Application.Start. The HTTP handler is
// available independently through server.Handler. The goravel:http listener is
// disabled; other providers retain their own runner behavior.
//
// A context canceled before Run is called returns its error without starting
// workers. Normal cancellation drains the framework runners and returns nil.
// Goravel 1.18 reports Run failures by panicking; those become returned errors.
// Its Shutdown errors (including drain timeouts) are returned as well. Individual
// worker Shutdown failures remain logged by Goravel rather than returned.
//
// Goravel 1.18 has no startup readiness barrier. Arbitrary provider runners must
// tolerate Shutdown racing their startup; the framework can skip Shutdown for a
// runner whose goroutine has not started when the application is canceled.
func Run(ctx context.Context, app foundation.Application) error {
	if ctx == nil {
		return errors.New("target runner requires a context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if app == nil {
		return errors.New("target runner requires an application")
	}
	cfg := app.MakeConfig()
	if cfg == nil || cfg.GetString("target.name") == "" || cfg.GetString("target.mode") == string(Client) ||
		!slices.Contains(cfg.GetStringSlice("app.disabled_runners"), HTTPRunner) {
		return errors.New("target runner requires an embedded backend configured before Create")
	}
	appContext := app.Context()
	if appContext == nil {
		return errors.New("target runner requires a created application")
	}
	if err := appContext.Err(); err != nil {
		return fmt.Errorf("application already stopped: %w", err)
	}

	finished := make(chan error, 1)
	go func() { finished <- start(app) }()

	var startErr error
	startFinished := false
	select {
	case startErr = <-finished:
		startFinished = true
		if startErr == nil {
			// Applications with no background runners still serve the in-process
			// HTTP handler until their host shuts down.
			select {
			case <-ctx.Done():
			case <-appContext.Done():
			}
		}
	case <-ctx.Done():
	case <-appContext.Done():
	}
	shutdownErr := app.Shutdown()
	if !startFinished {
		if shutdownErr == nil {
			startErr = <-finished
		} else {
			// A timed-out runner must not make the host's own shutdown wait
			// forever for Application.Start.
			select {
			case startErr = <-finished:
			default:
			}
		}
	}
	return errors.Join(startErr, shutdownErr)
}

func start(app foundation.Application) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if cause, ok := recovered.(error); ok {
				err = fmt.Errorf("start target application: %w", cause)
			} else {
				err = fmt.Errorf("start target application: %v", recovered)
			}
		}
	}()
	app.Start()
	return nil
}
