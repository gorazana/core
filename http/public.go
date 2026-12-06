package http

import (
	"slices"

	"github.com/gorazana/core/contracts/security"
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
// content module serves it. Without public content, "/" redirects to sign-in
// when an identity package is installed and welcomes a bare application
// otherwise. Other requests remain not found.
func FallbackResponse(ctx contractshttp.Context) contractshttp.Response {
	if pages, err := facades.Resolve[PublicPages](PublicPagesBinding); err == nil && pages != nil {
		if response, ok := pages.Serve(ctx); ok {
			return response
		}
	}
	request := ctx.Request()
	if request.Path() == "/" && (request.Method() == nethttp.MethodGet || request.Method() == nethttp.MethodHead) {
		if identityInstalled() {
			location, err := loginLocation(facades.App())
			if err != nil {
				ReportFailure(ctx, "Sign-in route", err)
				return UnavailableResponse(ctx)
			}
			return ctx.Response().Redirect(nethttp.StatusFound, location)
		}
		var body []byte
		if request.Method() == nethttp.MethodGet {
			body = []byte(bareHomePage)
		}
		return ctx.Response().Data(nethttp.StatusOK, "text/html; charset=utf-8", body)
	}
	return NotFoundResponse(ctx)
}

const bareHomePage = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Your application is ready</title>
</head>
<body>
<main>
<h1>Your application is ready</h1>
<p>Gorazana core is running. Add packages to provide sign-in and the features your application needs.</p>
<p><a href="https://github.com/gorazana/core#cli-commands">Explore the package commands</a></p>
</main>
</body>
</html>
`

// identityInstalled reports a bound security.identity.
func identityInstalled() bool {
	return slices.Contains(facades.App().Bindings(), any(security.IdentityBinding))
}
