package http

import (
	"testing"

	"github.com/gorazana/core/requestmemo"
)

// Correlation installs a fresh request memo on every request, whatever
// its method (PERF-F6): settings and locale values never outlive the request.
func TestCorrelationInstallsFreshRequestMemoPerRequest(t *testing.T) {
	var caches []*requestmemo.Memo
	for _, method := range []string{"GET", "POST"} {
		ctx := scopeRequest(t)
		ctx.Request().Origin().Method = method
		Correlation().Handle(ctx)
		installed := requestmemo.From(ctx)
		if installed == nil {
			t.Fatalf("%s: no request memo installed", method)
		}
		caches = append(caches, installed)
	}
	if caches[0] == caches[1] {
		t.Fatal("two requests share a request memo")
	}
}
