package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
)

type interruptForceKey struct{}

// interruptContext lets the first interrupt cancel the command gracefully.
// A second interrupt ends the supervisor's grace period without exiting the
// CLI before it has stopped and waited for its children.
func interruptContext(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	force := make(chan struct{})
	done := make(chan struct{})
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		select {
		case <-signals:
			cancel()
		case <-parent.Done():
		case <-done:
			return
		}
		select {
		case <-signals:
			close(force)
		case <-done:
		}
	}()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			signal.Stop(signals)
			close(done)
			cancel()
		})
	}
	return context.WithValue(ctx, interruptForceKey{}, (<-chan struct{})(force)), stop
}

func interruptForce(ctx context.Context) <-chan struct{} {
	force, _ := ctx.Value(interruptForceKey{}).(<-chan struct{})
	return force
}
