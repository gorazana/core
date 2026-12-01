package http

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"

	mockshttp "github.com/goravel/framework/mocks/http"

	"github.com/gorazana/core/authz/permissionset"
)

// Correlation installs a fresh permission cache on every request, whatever
// its method (PERF-F4): sets never outlive the request.
func TestCorrelationInstallsFreshPermissionCachePerRequest(t *testing.T) {
	var caches []*permissionset.Cache
	for _, method := range []string{"GET", "POST"} {
		ctx := mockshttp.NewContext(t)
		request := mockshttp.NewContextRequest(t)
		response := mockshttp.NewContextResponse(t)
		ctx.EXPECT().Request().Return(request)
		ctx.EXPECT().Response().Return(response)
		ctx.EXPECT().Context().Return(context.Background())
		ctx.EXPECT().WithContext(mock.Anything).Return()
		request.EXPECT().Method().Return(method).Maybe()
		request.EXPECT().Header(CorrelationHeader).Return("")
		request.EXPECT().Next().Return()
		response.EXPECT().Header(CorrelationHeader, mock.Anything).Return(response)
		var installed *permissionset.Cache
		ctx.EXPECT().WithValue(mock.Anything, mock.Anything).Run(func(key, value any) {
			if key == permissionset.ContextKey() {
				installed, _ = value.(*permissionset.Cache)
			}
		}).Return()
		Correlation().Handle(ctx)
		if installed == nil {
			t.Fatalf("%s: no permission cache installed", method)
		}
		caches = append(caches, installed)
	}
	if caches[0] == caches[1] {
		t.Fatal("two requests share a permission cache")
	}
}
