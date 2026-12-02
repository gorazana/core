package http

import (
	"strconv"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
)

// ErrorComponent is the core error page. Page renders it for every non-200
// status; it chooses the workspace shell or the public frame itself.
const ErrorComponent = "core/workspace/Status"

// errorPageStatuses are the browser failures shown as the core error page
// when the controller gave neither a component nor a redirect (UX-W1-01).
var errorPageStatuses = map[int]bool{
	408:                                     true,
	504:                                     true,
	contractshttp.StatusForbidden:           true,
	contractshttp.StatusNotFound:            true,
	contractshttp.StatusMethodNotAllowed:    true,
	contractshttp.StatusTokenMismatch:       true,
	contractshttp.StatusTooManyRequests:     true,
	contractshttp.StatusInternalServerError: true,
	contractshttp.StatusServiceUnavailable:  true,
}

// ErrorPage renders a browser failure inside the right layout: the workspace
// shell (with its navigation) for a person signed in to this realm,
// otherwise the public frame. detail is the controller's message.
func ErrorPage(ctx contractshttp.Context, status int, detail string) contractshttp.Response {
	props := map[string]any{"code": status, "detail": detail}
	if referenceFailure(status) {
		props["reference_id"] = kernelscope.From(ctx).Correlation
		props["retry"] = errorRetryPath(ctx)
	}
	return Page(ctx, ErrorComponent, props, errorFrame(ctx, status), PageOptions{Status: status})
}

// Only retry with a GET. A failed write might already have committed.
func errorRetryPath(ctx contractshttp.Context) string {
	if ctx.Request().Method() == contractshttp.MethodGet {
		return LocalPath(ctx.Request().Origin().URL.RequestURI(), "/")
	}
	return backPath(ctx)
}

func referenceFailure(status int) bool {
	switch status {
	case 408, 419, 500, 503, 504:
		return true
	default:
		return false
	}
}

func errorFrame(ctx contractshttp.Context, status int) *Frame {
	title := Text(ctx, "core.error_title_"+strconv.Itoa(status), nil)
	if title == "core.error_title_"+strconv.Itoa(status) || title == "" {
		title = Text(ctx, "core.error_title", nil)
	}
	// The shell queries the store; an unavailable request shows the page
	// without it (PERF-F2).
	if status == contractshttp.StatusServiceUnavailable || Unavailable(ctx) {
		return &Frame{Title: title}
	}
	frame, err := WorkspacePage(ctx, WorkspacePageOptions{Title: title, Active: "error"})
	if err != nil || frame == nil {
		return &Frame{Title: title}
	}
	frame.Crumbs = append(frame.Crumbs, Crumb{Label: title})
	return frame
}
