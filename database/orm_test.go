package database

import (
	"context"
	"sync"
	"testing"

	"github.com/goravel/framework/contracts/database/orm"
	contractshttp "github.com/goravel/framework/contracts/http"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/requestcontext"
)

// recordingOrm is the framework ORM's surface SafeOrm overrides; any other
// method would panic on the nil embedded interface.
type recordingOrm struct {
	orm.Orm
	mu       sync.Mutex
	contexts []context.Context
	cache    map[string]int // stands in for Goravel's unguarded connection map
}

func (r *recordingOrm) WithContext(ctx context.Context) orm.Orm {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.contexts = append(r.contexts, ctx)
	return r
}

func (r *recordingOrm) Connection(name string) orm.Orm {
	r.cache[name]++ // deliberately unsynchronized, like the framework
	return r
}

func TestSafeOrmDetachesRequestContexts(t *testing.T) {
	type contextKey struct{}
	inner := &recordingOrm{cache: map[string]int{}}
	safe := SafeOrm(inner)
	if SafeOrm(safe) != safe {
		t.Fatal("SafeOrm is idempotent")
	}
	if SafeOrm(nil) != nil {
		t.Fatal("nil stays nil")
	}

	request := goravelgin.Background()
	request.WithValue(contextKey{}, "v")
	plain := context.Background()
	cancellable, cancel := context.WithCancel(context.WithValue(plain, contextKey{}, "c"))
	defer cancel()
	for _, ctx := range []context.Context{request, cancellable, plain} {
		if _, ok := safe.WithContext(ctx).(safeOrm); !ok {
			t.Fatal("WithContext must keep the adapter")
		}
	}
	if _, wrapper := inner.contexts[0].(contractshttp.Context); wrapper || inner.contexts[0].Value(contextKey{}) != "v" {
		t.Fatal("a request wrapper reaches the ORM as a snapshot carrying its values")
	}
	if got := inner.contexts[1]; got == cancellable || got.Value(contextKey{}) != "c" || got.Done() != cancellable.Done() {
		t.Fatal("a cancellable context reaches the ORM detached, with its values and cancellation")
	}
	if inner.contexts[2] != plain {
		t.Fatal("uncancellable contexts reach the ORM unchanged")
	}
	if requestcontext.Detach(inner.contexts[1]) != inner.contexts[1] {
		t.Fatal("detached contexts are not wrapped again")
	}
}

// TestSafeOrmSerializesConnections fails under -race if Connection calls
// could reach the framework's connection cache concurrently.
func TestSafeOrmSerializesConnections(t *testing.T) {
	inner := &recordingOrm{cache: map[string]int{}}
	safe := SafeOrm(inner)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			name := []string{"a", "b"}[i%2]
			if _, ok := safe.Connection(name).(safeOrm); !ok {
				t.Error("Connection must keep the adapter")
			}
			unlock := LockConnections()
			inner.cache[name]++ // a schema.Connection-style caller
			unlock()
		}()
	}
	wg.Wait()
	if inner.cache["a"]+inner.cache["b"] != 16 {
		t.Fatalf("cache = %v", inner.cache)
	}
}
