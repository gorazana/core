package http

import (
	nethttp "net/http"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/facades"
)

// PublicPagesBinding resolves PublicPages. A content module (CMS) binds it;
// core only asks it from the router fallback.
const PublicPagesBinding = "public.pages"

// PublicPages serves public content for requests no route matched. Serve
// returns false when it has nothing for the request.
type PublicPages interface {
	Serve(ctx contractshttp.Context) (contractshttp.Response, bool)
}

// FallbackResponse answers a request no route matched: public content when a
// content module serves it, otherwise "/" redirects to sign-in and anything
// else is not found.
func FallbackResponse(ctx contractshttp.Context) contractshttp.Response {
	if pages, err := facades.Resolve[PublicPages](PublicPagesBinding); err == nil && pages != nil {
		if response, ok := pages.Serve(ctx); ok {
			return response
		}
	}
	request := ctx.Request()
	if request.Path() == "/" && (request.Method() == nethttp.MethodGet || request.Method() == nethttp.MethodHead) {
		return ctx.Response().Redirect(nethttp.StatusFound, "/login")
	}
	return NotFoundResponse(ctx)
}
