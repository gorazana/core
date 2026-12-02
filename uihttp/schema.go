package uihttp

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"
	coredatabase "github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/ui"
)

// Selection chooses only a compiled finite variant and implemented schema
// version. Zero Version requests the current version.
type Selection struct {
	Page    ui.PageID
	Variant ui.VariantID
	Version ui.SchemaMajor
}

func requestAvailable(ctx contractshttp.Context) error {
	if cause := ctx.Err(); cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.ui.request_unavailable")
	}
	if cause := coredatabase.FailuresFrom(ctx).Err(); cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.ui.request_unavailable")
	}
	return nil
}

// Unavailable failures take precedence even when another typed classification
// is outside them or appears first in errors.Join.
func unavailableFailure(err error) bool {
	if err == nil {
		return false
	}
	if errs.KindOf(err) == errs.Unavailable {
		return true
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapped.Unwrap() {
			if unavailableFailure(cause) {
				return true
			}
		}
	case interface{ Unwrap() error }:
		return unavailableFailure(wrapped.Unwrap())
	}
	return false
}

func (a *Adapter) authorize(ctx contractshttp.Context, snapshot *compiledApplication, page *ui.CompiledPage, variant ui.VariantID) error {
	if err := requestAvailable(ctx); err != nil {
		return err
	}
	enabled := a.access.enabled(ctx, string(page.Owner()))
	if err := requestAvailable(ctx); err != nil {
		return err
	}
	if !enabled {
		return ui.ErrNotFound
	}
	// The base policy is evaluated before even selecting a restricted variant.
	allowed, err := a.policy(ctx, snapshot, page.ID(), page.Route(), page.Policy())
	if err != nil {
		return err
	}
	if !allowed {
		return errs.New(errs.Forbidden, "core.ui.forbidden", "core.errors.forbidden")
	}
	policies, err := page.Policies(variant)
	if err != nil {
		return err
	}
	for _, policy := range policies[1:] {
		allowed, err = a.policy(ctx, snapshot, page.ID(), page.Route(), policy)
		if err != nil {
			return err
		}
		if !allowed {
			return errs.New(errs.Forbidden, "core.ui.forbidden", "core.errors.forbidden")
		}
	}
	return requestAvailable(ctx)
}

func (a *Adapter) policy(ctx contractshttp.Context, snapshot *compiledApplication, page ui.PageID, route ui.RouteName, policy ui.Policy) (bool, error) {
	if err := requestAvailable(ctx); err != nil {
		return false, err
	}
	var allowed bool
	if policy.Permission != "" && policy.PublicPolicy == "" {
		allowed = a.access.allows(ctx, string(policy.Permission))
	} else if policy.PublicPolicy != "" && policy.Permission == "" {
		bound, ok := a.policies[policy.PublicPolicy]
		named, found := snapshot.routes[route]
		if !ok || !found || bound.Page != page || bound.Route != route || bound.Method != named.Method {
			return false, errs.New(errs.Forbidden, "core.ui.forbidden", "core.errors.forbidden")
		}
		var err error
		allowed, err = bound.Authorize(ctx, PublicEndpoint{Page: page, Route: route, Method: named.Method})
		if err != nil {
			// An evaluator's inability to decide is never an anonymous/public
			// fallback. A deliberate denial is (false, nil).
			return false, errs.Wrap(err, errs.Unavailable, "core.ui.policy_unavailable")
		}
	} else {
		return false, errs.New(errs.Forbidden, "core.ui.forbidden", "core.errors.forbidden")
	}
	if err := requestAvailable(ctx); err != nil {
		return false, err
	}
	return allowed, nil
}

func (a *Adapter) selected(ctx contractshttp.Context, selected Selection, servingPage bool) (*compiledApplication, *ui.CompiledPage, ui.SchemaDocument, error) {
	if err := requestAvailable(ctx); err != nil {
		return nil, nil, ui.SchemaDocument{}, err
	}
	if a == nil {
		return nil, nil, ui.SchemaDocument{}, errs.New(errs.Unavailable, "core.ui.unavailable", "core.errors.unavailable")
	}
	snapshot := a.compiled.Load()
	if snapshot == nil {
		return nil, nil, ui.SchemaDocument{}, errs.New(errs.Unavailable, "core.ui.unavailable", "core.errors.unavailable")
	}
	page, err := snapshot.registry.Page(selected.Page)
	if err != nil {
		return nil, nil, ui.SchemaDocument{}, err
	}
	if servingPage {
		named, exists := snapshot.routes[page.Route()]
		method := ctx.Request().Method()
		if !exists || ctx.Request().Name() != named.Name || (method != named.Method && !(method == http.MethodHead && named.Method == http.MethodGet)) {
			return nil, nil, ui.SchemaDocument{}, errs.New(errs.Forbidden, "core.ui.forbidden", "core.errors.forbidden")
		}
	}
	if err := a.authorize(ctx, snapshot, page, selected.Variant); err != nil {
		return nil, nil, ui.SchemaDocument{}, err
	}
	version := selected.Version
	if version == 0 {
		version = ui.CurrentSchema
	}
	document, err := page.Schema(selected.Variant, version)
	if err != nil {
		return nil, nil, ui.SchemaDocument{}, err
	}
	return snapshot, page, document, requestAvailable(ctx)
}

func (a *Adapter) SchemaHandler(ctx contractshttp.Context) contractshttp.Response {
	selected := Selection{Page: ui.PageID(ctx.Request().Route("page")), Variant: ui.VariantID(ctx.Request().Query("variant"))}
	if len(selected.Page) > 160 || len(selected.Variant) > 80 {
		return failure(ctx, errs.New(errs.Invalid, "core.ui.invalid_request", "core.errors.invalid"))
	}
	if raw := ctx.Request().Query("version"); raw != "" {
		version, err := strconv.ParseUint(raw, 10, 16)
		if err != nil {
			return failure(ctx, errs.Wrap(err, errs.Invalid, "core.ui.invalid_version"))
		}
		if version == 0 {
			return failure(ctx, errs.New(errs.Invalid, "core.ui.invalid_request", "core.errors.invalid"))
		}
		selected.Version = ui.SchemaMajor(version)
	}
	return a.Schema(ctx, selected)
}

// Schema authorizes every request, including matching conditional requests.
// Only immutable schema bytes are privately revalidated; data and controls
// never enter this endpoint or its ETag.
func (a *Adapter) Schema(ctx contractshttp.Context, selected Selection) contractshttp.Response {
	method := ctx.Request().Method()
	if method != http.MethodGet && method != http.MethodHead {
		return failure(ctx, errs.New(errs.Invalid, "core.ui.invalid_request", "core.errors.invalid"))
	}
	_, _, document, err := a.selected(ctx, selected, false)
	if err != nil {
		return failure(ctx, err)
	}
	if err := requestAvailable(ctx); err != nil {
		return failure(ctx, err)
	}
	ctx.Response().Header("Cache-Control", "private, no-cache")
	ctx.Response().Header("Vary", "Cookie, Authorization")
	ctx.Response().Header("ETag", document.ETag())
	ctx.Response().Header("X-Content-Type-Options", "nosniff")
	if matchesETag(ctx.Request().Header("If-None-Match"), document.ETag()) {
		return availableResponse{ctx: ctx, inner: ctx.Response().NoContent(http.StatusNotModified)}
	}
	body := document.Bytes()
	if method == http.MethodHead {
		body = nil
	}
	return availableResponse{ctx: ctx, inner: ctx.Response().Data(http.StatusOK, "application/json; charset=utf-8", body)}
}

// Goravel responses render after the controller returns. A failure discovered
// in that interval must invalidate even an already prepared conditional 304.
type availableResponse struct {
	ctx   contractshttp.Context
	inner contractshttp.Response
}

func (r availableResponse) Render() error {
	if err := requestAvailable(r.ctx); err != nil {
		r.ctx.Response().Header("ETag", "")
		return failure(r.ctx, err).Render()
	}
	return r.inner.Render()
}

func matchesETag(header, expected string) bool {
	// Conditional requests must remain bounded independently of the server's
	// general header limit. Schemas use weak comparison for GET/HEAD.
	if len(header) > 8192 {
		return false
	}
	for _, candidate := range strings.Split(header, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == expected {
			return true
		}
	}
	return false
}

func failure(ctx contractshttp.Context, err error) contractshttp.Response {
	status := http.StatusInternalServerError
	message := "Invalid UI response."
	switch {
	case requestAvailable(ctx) != nil || unavailableFailure(err):
		status, message = http.StatusServiceUnavailable, "The UI is temporarily unavailable."
		ctx.Response().Header("Retry-After", strconv.Itoa(corehttp.RetryAfterSeconds))
	case errs.KindOf(err) == errs.Forbidden:
		status, message = http.StatusForbidden, "Access denied."
	case errors.Is(err, ui.ErrNotFound):
		status, message = http.StatusNotFound, "UI page not found."
	case errs.KindOf(err) == errs.Invalid:
		status, message = http.StatusUnprocessableEntity, "Invalid UI request."
	case errors.Is(err, ui.ErrUnsupportedVersion), errors.Is(err, ui.ErrUnrepresentable):
		status, message = http.StatusNotAcceptable, "Unsupported UI schema version."
	}
	ctx.Response().Header("Cache-Control", "no-store")
	ctx.Response().Header("X-Content-Type-Options", "nosniff")
	body := []byte(fmt.Sprintf(`{"message":%q}`, message))
	if ctx.Err() != nil || ctx.Request().Method() == http.MethodHead {
		body = nil
	}
	return ctx.Response().Data(status, "application/json; charset=utf-8", body)
}
