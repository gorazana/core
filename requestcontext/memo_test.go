package requestcontext

import (
	"context"
	"testing"

	"github.com/gorazana/core/requestmemo"
)

// PERF-F6: the request memo installed by core/http.Correlation reaches
// detached snapshots and the background goroutines derived from them, so
// they share the request's settings and locale values instead of reading
// them again.
func TestDetachCarriesTheRequestMemo(t *testing.T) {
	wrapper := newPooledWrapper(context.Background())
	memo := requestmemo.New()
	wrapper.WithValue(requestmemo.ContextKey(), memo)
	detached := Detach(wrapper)
	background := context.WithoutCancel(Detach(wrapper))
	for name, ctx := range map[string]context.Context{"detached": detached, "background": background} {
		if requestmemo.From(ctx) != memo {
			t.Fatalf("%s context lost the request memo", name)
		}
	}
	loads := 0
	key := requestmemo.KeyFor(detached, "x", 1, "")
	for _, ctx := range []context.Context{detached, background, wrapper} {
		requestmemo.Load(ctx, key, func(context.Context) (int, error) { loads++; return loads, nil })
	}
	if loads != 1 {
		t.Fatalf("%d loads across the request's contexts, want 1", loads)
	}
}
