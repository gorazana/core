package requestcontext

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
	goravelgin "github.com/goravel/gin"
)

type key string

// pooledWrapper stands in for Goravel's pooled gin wrapper. After release
// (the pool handing it to another request) every method panics and records
// the touch, so any reference a detached context kept is caught.
type pooledWrapper struct {
	unimplemented // the rest of contracts/http.Context panics

	mu       sync.Mutex
	request  context.Context
	values   map[any]any
	released atomic.Bool
	touched  atomic.Int32
}

// unimplemented supplies the wrapper methods detaching never calls.
type unimplemented interface {
	Request() contractshttp.ContextRequest
	Response() contractshttp.ContextResponse
	WithContext(ctx context.Context)
}

var _ contractshttp.Context = (*pooledWrapper)(nil)

func newPooledWrapper(request context.Context) *pooledWrapper {
	return &pooledWrapper{request: request, values: map[any]any{}}
}

func (w *pooledWrapper) check() {
	if w.released.Load() {
		w.touched.Add(1)
		panic("released request wrapper touched")
	}
}

func (w *pooledWrapper) WithValue(k, v any) {
	w.check()
	w.mu.Lock()
	defer w.mu.Unlock()
	w.values[k] = v
}

// Context mirrors goravel/gin: the net/http request context with every value
// copied onto it.
func (w *pooledWrapper) Context() context.Context {
	w.check()
	w.mu.Lock()
	defer w.mu.Unlock()
	out := w.request
	for k, v := range w.values {
		out = context.WithValue(out, k, v)
	}
	return out
}

func (w *pooledWrapper) Deadline() (time.Time, bool) { w.check(); return w.request.Deadline() }
func (w *pooledWrapper) Done() <-chan struct{}       { w.check(); return w.request.Done() }
func (w *pooledWrapper) Err() error                  { w.check(); return w.request.Err() }
func (w *pooledWrapper) Value(k any) any {
	w.check()
	w.mu.Lock()
	v, ok := w.values[k]
	w.mu.Unlock()
	if ok {
		return v
	}
	return w.request.Value(k)
}

// exercise uses ctx the way the ORM, database/sql and background work do.
func exercise(ctx context.Context) {
	_ = ctx.Value(key("k"))
	_ = kernelscope.From(ctx)
	_, _ = ctx.Deadline()
	_ = ctx.Err()
	_ = context.Cause(ctx)
	child, cancel := context.WithTimeout(ctx, time.Hour)
	_ = child.Err()
	cancel()
	select {
	case <-ctx.Done():
	default:
	}
}

func TestDetachedWrapperNeverTouchesTheWrapperAgain(t *testing.T) {
	request, cancelRequest := context.WithCancel(context.Background())
	defer cancelRequest()
	wrapper := newPooledWrapper(request)
	wrapper.WithValue(key("k"), "v")
	scope := kernelscope.Scope{Tenant: 7, Unit: "organisations.department:2@7", Actor: kernelscope.Actor{ID: 19, Kind: kernelscope.Support, OnBehalfOf: 31}, Correlation: "request-1234", Causation: "cause-1234", Locale: "fr", TimeZone: "Africa/Lome"}
	wrapper.WithValue(key("locale"), "fr")
	request = kernelscope.With(request, scope)
	wrapper.request = request

	detached := Detach(wrapper)
	if _, ok := detached.(contractshttp.Context); ok {
		t.Fatal("Detach must not return the request wrapper")
	}
	// The pool hands the wrapper to another request.
	wrapper.WithValue(key("k"), "other request")
	wrapper.released.Store(true)

	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); exercise(detached) }()
	}
	exercise(detached)
	wg.Wait()
	if detached.Value(key("k")) != "v" || detached.Value(key("locale")) != "fr" {
		t.Fatal("request values must be copied at Detach time")
	}
	if got := kernelscope.From(detached); (got.Tenant == 0) || got != scope {
		t.Fatalf("tenant scope = %+v", got)
	}
	if detached.Err() != nil {
		t.Fatal("not cancelled yet")
	}
	cancelRequest()
	<-detached.Done()
	if !errors.Is(detached.Err(), context.Canceled) {
		t.Fatal("the snapshot keeps the net/http request's cancellation")
	}
	if wrapper.touched.Load() != 0 {
		t.Fatalf("the released wrapper was touched %d times", wrapper.touched.Load())
	}
}

func TestDetachedDerivedContextsNeverTouchTheWrapper(t *testing.T) {
	wrapper := newPooledWrapper(context.Background())
	wrapper.WithValue(key("k"), "v")
	base := Detach(wrapper)
	derived, cancel := context.WithTimeout(context.WithValue(base, key("extra"), "x"), time.Hour)
	defer cancel()
	wrapper.released.Store(true)

	again := Detach(derived)
	exercise(again)
	if again.Value(key("k")) != "v" || again.Value(key("extra")) != "x" {
		t.Fatal("values preserved through the derived chain")
	}
	if wrapper.touched.Load() != 0 {
		t.Fatal("the released wrapper was touched")
	}
}

func TestDetachSnapshotsGoravelsWrapper(t *testing.T) {
	request := goravelgin.Background()
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	scope := kernelscope.Scope{Tenant: 3, Actor: kernelscope.Actor{ID: 5, Kind: kernelscope.User}, Correlation: "request-5678", Locale: "en", TimeZone: "UTC"}
	request.WithContext(kernelscope.With(parent, scope))
	request.WithValue(key("k"), "v")

	detached := Detach(request)
	if _, ok := detached.(contractshttp.Context); ok {
		t.Fatal("Detach must not return the request wrapper")
	}
	request.WithValue(key("k"), "changed")
	if detached.Value(key("k")) != "v" {
		t.Fatal("values are a copy taken at Detach time")
	}
	if got := kernelscope.From(detached); (got.Tenant == 0) || got != scope {
		t.Fatal("tenant scope must be carried")
	}
	cancel()
	<-detached.Done()
}

// counting records every call that reaches the source after Detach returned.
type counting struct {
	context.Context
	after atomic.Bool
	calls atomic.Int32
}

func (c *counting) note() {
	if c.after.Load() {
		c.calls.Add(1)
	}
}
func (c *counting) Done() <-chan struct{}       { c.note(); return c.Context.Done() }
func (c *counting) Err() error                  { c.note(); return c.Context.Err() }
func (c *counting) Deadline() (time.Time, bool) { c.note(); return c.Context.Deadline() }

func TestDetachWatchesOnlyTheCapturedChannel(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	source := &counting{Context: parent}
	detached := Detach(source)
	source.after.Store(true)
	child, stop := context.WithCancel(detached)
	defer stop()
	exercise(detached)
	cancel()
	<-detached.Done()
	<-child.Done()
	if !errors.Is(detached.Err(), context.Canceled) || !errors.Is(context.Cause(detached), context.Canceled) {
		t.Fatal("cancelled with context.Canceled")
	}
	if source.calls.Load() != 0 {
		t.Fatalf("Done/Err/Deadline of the source called %d times after Detach", source.calls.Load())
	}
}

func TestDetachCancellationMatrix(t *testing.T) {
	t.Run("nil", func(t *testing.T) {
		//lint:ignore SA1012 Verify the documented nil-preserving behavior of Detach.
		if Detach(nil) != nil {
			t.Fatal("nil stays nil")
		}
	})
	t.Run("background unchanged", func(t *testing.T) {
		ctx := context.WithValue(context.Background(), key("k"), "v")
		if Detach(ctx) != ctx {
			t.Fatal("an uncancellable context is returned unchanged")
		}
	})
	t.Run("WithoutCancel stays uncancelled", func(t *testing.T) {
		request, cancel := context.WithCancel(context.WithValue(context.Background(), key("k"), "v"))
		ctx := context.WithoutCancel(request)
		detached := Detach(ctx)
		cancel()
		if detached.Done() != nil || detached.Err() != nil || detached.Value(key("k")) != "v" {
			t.Fatal("a WithoutCancel chain stays uncancelled with its values")
		}
	})
	t.Run("WithTimeout over WithoutCancel ignores the request", func(t *testing.T) {
		request, cancel := context.WithCancel(context.Background())
		bounded, stop := context.WithTimeout(context.WithoutCancel(request), 50*time.Millisecond)
		defer stop()
		detached := Detach(bounded)
		cancel()
		if detached.Err() != nil {
			t.Fatal("the request's cancellation must not reach a WithoutCancel chain")
		}
		want, _ := bounded.Deadline()
		if got, ok := detached.Deadline(); !ok || !got.Equal(want) {
			t.Fatal("the caller's deadline is kept")
		}
		<-detached.Done()
		if !errors.Is(detached.Err(), context.DeadlineExceeded) {
			t.Fatalf("err = %v", detached.Err())
		}
	})
	t.Run("request-derived keeps the request cancellation", func(t *testing.T) {
		request, cancel := context.WithCancel(context.Background())
		bounded, stop := context.WithTimeout(context.WithValue(request, key("k"), "v"), time.Hour)
		defer stop()
		detached := Detach(bounded)
		if detached.Value(key("k")) != "v" {
			t.Fatal("values preserved")
		}
		cancel()
		<-detached.Done()
		if !errors.Is(detached.Err(), context.Canceled) {
			t.Fatalf("err = %v", detached.Err())
		}
	})
	t.Run("already cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		detached := Detach(ctx)
		<-detached.Done()
		if detached.Err() == nil {
			t.Fatal("already cancelled")
		}
	})
	t.Run("idempotent and scope carried", func(t *testing.T) {
		scope := kernelscope.Scope{Tenant: kernelscope.TenantID(9)}
		ctx, cancel := context.WithCancel(kernelscope.With(context.Background(), scope))
		defer cancel()
		once := Detach(ctx)
		if Detach(once) != once {
			t.Fatal("Detach is idempotent")
		}
		if got := kernelscope.From(once); (got.Tenant == 0) || got != scope {
			t.Fatal("tenant scope carried")
		}
	})
}
