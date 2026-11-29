package console

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDrainWaitsForTheCurrentUnit(t *testing.T) {
	var d Drain
	stop, work, finish := d.Start()
	finished := make(chan struct{})
	go func() {
		<-stop.Done() // shutdown began: take no new work …
		time.Sleep(20 * time.Millisecond)
		if work.Err() != nil { // … but the current unit keeps its context
			t.Error("work cancelled while draining")
		}
		finish()
		close(finished)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := d.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	<-finished
}

func TestDrainCancelsWorkAtTheDeadline(t *testing.T) {
	var d Drain
	_, work, finish := d.Start()
	defer finish()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := d.Shutdown(ctx); !errors.Is(err, ErrNotDrained) {
		t.Fatalf("Shutdown = %v, want ErrNotDrained", err)
	}
	if work.Err() == nil {
		t.Fatal("work context still live after the deadline")
	}
}

func TestDrainBeforeStartIsANoop(t *testing.T) {
	var d Drain
	if err := d.Shutdown(context.Background()); err != nil {
		t.Fatal(err)
	}
}
