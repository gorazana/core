package http

import (
	"testing"

	"github.com/gorazana/core/authz/permissionset"
)

// Correlation installs a fresh permission cache on every request, whatever
// its method (PERF-F4): sets never outlive the request.
func TestCorrelationInstallsFreshPermissionCachePerRequest(t *testing.T) {
	var caches []*permissionset.Cache
	for _, method := range []string{"GET", "POST"} {
		ctx := scopeRequest(t)
		ctx.Request().Origin().Method = method
		Correlation().Handle(ctx)
		installed := permissionset.From(ctx)
		if installed == nil {
			t.Fatalf("%s: no permission cache installed", method)
		}
		caches = append(caches, installed)
	}
	if caches[0] == caches[1] {
		t.Fatal("two requests share a permission cache")
	}
}
