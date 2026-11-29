package session

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

func sessionID(n int) string { return fmt.Sprintf("%040d", n) }

// stripeOf mirrors File.lock's stripe choice.
func stripeOf(id string) uint32 {
	hash := uint32(2166136261)
	for i := 0; i < len(id); i++ {
		hash ^= uint32(id[i])
		hash *= 16777619
	}
	return hash % fileLockStripes
}

// PERF-F13 (PA-17): a session held by one request no longer blocks another
// session's read or write; the same session (and only its stripe) still
// waits.
func TestFileSessionLockIsPerStripe(t *testing.T) {
	f, err := NewFile(t.TempDir(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	busy := sessionID(1)
	other, sibling := "", ""
	for n := 2; other == "" || sibling == ""; n++ {
		id := sessionID(n)
		if stripeOf(id) == stripeOf(busy) {
			if sibling == "" {
				sibling = id
			}
		} else if other == "" {
			other = id
		}
	}
	unlock := f.lock(busy)
	done := make(chan error, 1)
	go func() {
		if err := f.Write(other, "other"); err != nil {
			done <- err
			return
		}
		_, err := f.Read(other)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("another session waited for a held session's lock")
	}
	waiting := make(chan error, 1)
	go func() { waiting <- f.Write(sibling, "sibling") }()
	select {
	case <-waiting:
		t.Fatal("a session on the held stripe did not wait")
	case <-time.After(50 * time.Millisecond):
	}
	unlock()
	if err := <-waiting; err != nil {
		t.Fatal(err)
	}
}

// Concurrent reads, writes and destroys of many sessions (several per
// stripe) under -race: every read returns a complete value written for that
// session, never a torn or foreign one.
func TestFileSessionsConcurrentAccess(t *testing.T) {
	f, err := NewFile(t.TempDir(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for g := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 40 {
				id := sessionID((g + i) % 100)
				value := strings.Repeat(id[30:], 50)
				switch i % 4 {
				case 0, 1:
					if err := f.Write(id, value); err != nil {
						errs <- err
						return
					}
				case 2:
					got, err := f.Read(id)
					if err != nil || (got != "" && got != value) {
						errs <- fmt.Errorf("read %s = %q, %v", id, got, err)
						return
					}
				default:
					if err := f.Destroy(id); err != nil {
						errs <- err
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}
