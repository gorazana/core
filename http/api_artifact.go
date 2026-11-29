package http

import (
	contractshttp "github.com/goravel/framework/contracts/http"
	"path"
)

// IsOpenAPIArtifact closes the public/static alias for the generated file.
// Its authenticated route is /api/openapi.json, including for session users.
func IsOpenAPIArtifact(requestPath string) bool {
	return path.Clean(requestPath) == "/public/openapi.json"
}

func ProtectAPIArtifact() contractshttp.Middleware { return &protectAPIArtifact{} }

type protectAPIArtifact struct{}

func (*protectAPIArtifact) Signature() string { return "core:protect-api-artifact" }
func (*protectAPIArtifact) Handle(ctx contractshttp.Context) {
	if IsOpenAPIArtifact(ctx.Request().Origin().URL.Path) {
		ctx.Request().Abort(contractshttp.StatusNotFound)
		return
	}
	ctx.Request().Next()
}
