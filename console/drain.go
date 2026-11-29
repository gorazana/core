package console

import (
	"context"
	"errors"
	"sync"
)

// ErrNotDrained reports that a command's work was still running when the
// shutdown deadline passed, so its context was cancelled.
var ErrNotDrained = errors.New("the command did not finish before the shutdown deadline; its work was cancelled")

// Drain gives a long-running Artisan command a graceful SIGINT/SIGTERM.
// Goravel v1.18.0 cancels the console context on those signals, calls the
// command's Shutdown (console.Shutdownable) with a fresh 30-second context
// and exits as soon as Shutdown returns (framework console/application.go
// commandsToCliCommands), without waiting for Handle. So the command runs
// its work on Drain's contexts instead of the console context, and its
// Shutdown method returns Drain.Shutdown, which stops new work, waits for the
// current unit to finish and cancels it only at the deadline.
type Drain struct {
	mu          sync.Mutex
	stop, abort context.CancelFunc
	done        chan struct{}
}

// Start returns stop (cancelled when shutdown begins: take no new work) and
// work (cancelled only when the deadline passes: abandon the current unit),
// and finish, which the command calls when Handle returns.
func (d *Drain) Start() (stop, work context.Context, finish func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	stop, d.stop = context.WithCancel(context.Background())
	work, d.abort = context.WithCancel(context.Background())
	done := make(chan struct{})
	d.done = done
	var once sync.Once
	return stop, work, func() { once.Do(func() { close(done) }) }
}

// Shutdown stops new work and waits for the running unit until ctx ends;
// then it cancels the work context and returns ErrNotDrained.
func (d *Drain) Shutdown(ctx context.Context) error {
	d.mu.Lock()
	stop, abort, done := d.stop, d.abort, d.done
	d.mu.Unlock()
	if done == nil {
		return nil
	}
	stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		abort()
		return ErrNotDrained
	}
}
