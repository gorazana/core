package http

import (
	"mime"
	"net/http"
	"strconv"
	"strings"

	corecontracts "github.com/gorazana/core/contracts"
	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
)

func WantsJSON(ctx contractshttp.Context) bool {
	request := ctx.Request()
	// Inertia visits are browser navigations even when the body is JSON.
	if request.Header("X-Inertia") != "" {
		return false
	}
	return wantsJSON(request.Path(), request.Header("Accept"), request.Header("Content-Type"))
}

func Respond(ctx contractshttp.Context, status int, jsonBody any, redirect string, options ...ResponseOptions) contractshttp.Response {
	if unavailableRead(ctx, status) {
		return UnavailableResponse(ctx)
	}
	if WantsJSON(ctx) {
		return ctx.Response().Json(status, jsonBody)
	}

	o := responseOptions(options)
	if o.Component != "" {
		form := o.Form
		if form == "" {
			form = o.Namespace
		}
		return Page(ctx, o.Component, o.Props, o.Frame, PageOptions{Status: status, Form: form, OwnerMessageKeys: o.OwnerMessageKeys})
	}

	if redirect != "" {
		return ctx.Response().Redirect(contractshttp.StatusSeeOther, redirect)
	}
	return ctx.Response().Status(status).String("%s", http.StatusText(status))
}

// unavailableRead reports whether a successful read answer must become a
// 503: a GET or HEAD request marked unavailable (a permission lookup failed
// after the page's shell was built) would otherwise show abilities as "not
// allowed" (PERF-F2). Writes keep their answer: they may have committed.
func unavailableRead(ctx contractshttp.Context, status int) bool {
	if status != 0 && (status < 200 || status > 299) {
		return false
	}
	if method := ctx.Request().Method(); method != contractshttp.MethodGet && method != contractshttp.MethodHead {
		return false
	}
	return Unavailable(ctx)
}

func wantsJSON(path, accept, contentType string) bool {
	if path == "/api" || strings.HasPrefix(path, "/api/") {
		return true
	}

	return hasJSONMediaType(accept) || hasJSONMediaType(contentType)
}

func hasJSONMediaType(header string) bool {
	for _, value := range strings.Split(header, ",") {
		mediaType, parameters, err := mime.ParseMediaType(strings.TrimSpace(value))
		if err != nil || (mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json")) {
			continue
		}

		quality, exists := parameters["q"]
		if !exists {
			return true
		}
		if parsed, err := strconv.ParseFloat(quality, 64); err == nil && parsed > 0 {
			return true
		}
	}

	return false
}

// ResponseOptions carries transport mechanics; controllers still select content,
// status, component and destination. Namespace opts browser failures into form flash.
type ResponseOptions struct {
	OwnerMessageKeys []string
	Component        string
	Props            any
	Frame            *Frame
	Redirect         string
	Namespace        string
	Form             string
	Old              map[string]any
	Errors           map[string]string
}

func responseOptions(options []ResponseOptions) ResponseOptions {
	if len(options) > 0 {
		return options[0]
	}
	return ResponseOptions{}
}

func SuccessResponse(ctx contractshttp.Context, body any, options ...ResponseOptions) contractshttp.Response {
	o := responseOptions(options)
	return Respond(ctx, contractshttp.StatusOK, body, o.Redirect, o)
}
func CreatedResponse(ctx contractshttp.Context, body any, options ...ResponseOptions) contractshttp.Response {
	o := responseOptions(options)
	return Respond(ctx, contractshttp.StatusCreated, body, o.Redirect, o)
}
func NoContentResponse(ctx contractshttp.Context) contractshttp.Response {
	return ctx.Response().NoContent()
}
func FailedResponse(ctx contractshttp.Context, status int, message string, options ...ResponseOptions) contractshttp.Response {
	o := responseOptions(options)
	if status < 400 || status > 599 {
		status = contractshttp.StatusBadRequest
	}
	// An unavailable store is never "signed out", "not allowed" or "not
	// found": answer 503 before any redirect or form flash (PERF-F2).
	if failureModeFor(status, ctx.Err() != nil, Unavailable(ctx)) != failureAsIs {
		return UnavailableResponse(ctx)
	}
	invalid := message == validationMessage
	if invalid {
		message = Text(ctx, validationMessage, nil)
	}
	if message == "" {
		message = http.StatusText(status)
	}
	if message == "" {
		message = http.StatusText(contractshttp.StatusBadRequest)
	}
	body := corecontracts.APIErrorResponse{Message: message, Errors: o.Errors}
	if referenceFailure(status) {
		body.ReferenceID = kernelscope.From(ctx).Correlation
	}
	if !WantsJSON(ctx) && o.Namespace != "" {
		notice := message
		if invalid && len(o.Errors) > 0 {
			// Browsers show the field errors in place; the notice says where to look.
			notice = Text(ctx, FieldsNotice, nil)
		}
		FlashForm(ctx, o.Namespace, notice, o.Old, o.Errors)
	}
	if !WantsJSON(ctx) && o.Component == "" && o.Redirect == "" {
		if errorPageStatuses[status] && ctx.Request().Method() != contractshttp.MethodHead {
			return ErrorPage(ctx, status, message)
		}
		return ctx.Response().Status(status).String("%s", message)
	}
	return Respond(ctx, status, body, o.Redirect, o)
}
func UnauthorizedResponse(ctx contractshttp.Context, options ...ResponseOptions) contractshttp.Response {
	return FailedResponse(ctx, contractshttp.StatusUnauthorized, Text(ctx, "core.error_authentication", nil), options...)
}
func ForbiddenResponse(ctx contractshttp.Context, options ...ResponseOptions) contractshttp.Response {
	return FailedResponse(ctx, contractshttp.StatusForbidden, Text(ctx, "core.error_forbidden", nil), options...)
}
func NotFoundResponse(ctx contractshttp.Context, options ...ResponseOptions) contractshttp.Response {
	return FailedResponse(ctx, contractshttp.StatusNotFound, "", options...)
}

// validationMessage marks invalid input; it is translated on output.
// FieldsNotice is what browsers see instead when the fields carry their own
// errors.
const (
	validationMessage = "core.error_invalid"
	FieldsNotice      = "core.fields_notice"
)

func ValidationResponse(ctx contractshttp.Context, options ...ResponseOptions) contractshttp.Response {
	return FailedResponse(ctx, contractshttp.StatusUnprocessableEntity, validationMessage, options...)
}

// ErrorResponse answers 500 and logs err with its stack, except for
// infrastructure outcomes (ReportFailure): an aborted request is silent and
// an unavailable store marks the request, logs one warning and answers 503.
func ErrorResponse(ctx contractshttp.Context, err error, options ...ResponseOptions) contractshttp.Response {
	if err != nil && !ReportFailure(ctx, "Request", err) {
		Log(ctx).Errorf("Request failed: %v", err)
	}
	return FailedResponse(ctx, contractshttp.StatusInternalServerError, Text(ctx, "core.error_request", nil), options...)
}
