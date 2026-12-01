package http

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"

	mockshttp "github.com/goravel/framework/mocks/http"

	"github.com/gorazana/core/requestmemo"
)

// Correlation installs a fresh request memo on every request, whatever
// its method (PERF-F6): settings and locale values never outlive the request.
func TestCorrelationInstallsFreshRequestMemoPerRequest(t *testing.T) {
	var caches []*requestmemo.Memo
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
		var installed *requestmemo.Memo
		ctx.EXPECT().WithValue(mock.Anything, mock.Anything).Run(func(key, value any) {
			if key == requestmemo.ContextKey() {
				installed, _ = value.(*requestmemo.Memo)
			}
		}).Return()
		Correlation().Handle(ctx)
		if installed == nil {
			t.Fatalf("%s: no request memo installed", method)
		}
		caches = append(caches, installed)
	}
	if caches[0] == caches[1] {
		t.Fatal("two requests share a request memo")
	}
}
