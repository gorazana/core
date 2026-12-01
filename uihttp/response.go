package uihttp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"

	contractshttp "github.com/goravel/framework/contracts/http"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/ui"
)

type preparedResponse struct {
	body    json.RawMessage
	context ui.ResponseContext
	owner   ui.ModuleID
}

// Prepare creates a complete request-local snapshot. Data must be exactly the
// concrete DTO selected by DefinePage[D]; maps and other ad-hoc projections
// cannot bypass the declared contract. Callers project authorized domain data
// and record/field restrictions; the adapter also enforces declared policies.
func (a *Adapter) Prepare(ctx contractshttp.Context, selected Selection, data any, controls ui.Controls, fieldErrors []ui.FieldError) (json.RawMessage, error) {
	response, err := a.prepare(ctx, selected, data, controls, fieldErrors)
	return response.body, err
}

func (a *Adapter) prepare(ctx contractshttp.Context, selected Selection, data any, controls ui.Controls, fieldErrors []ui.FieldError) (preparedResponse, error) {
	snapshot, page, document, err := a.selected(ctx, selected, true)
	if err != nil {
		return preparedResponse{}, err
	}
	if reflect.TypeOf(data) != page.DataType() {
		return preparedResponse{}, fmt.Errorf("%w: response DTO for %s must be %v", ui.ErrInvalid, page.ID(), page.DataType())
	}
	context, err := a.responseContext(ctx)
	if err != nil {
		return preparedResponse{}, err
	}
	controls.Context = context
	controls.Revision = "pending"
	controls = completeControls(controls)
	if fieldErrors == nil {
		fieldErrors = []ui.FieldError{}
	}
	response := ui.Response[any]{SchemaRef: document.Ref(), Data: data, Controls: controls, FieldErrors: fieldErrors}
	encoded, err := json.Marshal(response)
	if err != nil {
		return preparedResponse{}, err
	}
	if err := page.ValidateResponseJSON(selected.Variant, encoded); err != nil {
		return preparedResponse{}, err
	}
	controls, err = a.filterControls(ctx, snapshot, page, controls)
	if err != nil {
		return preparedResponse{}, err
	}
	controls.Revision = ""
	controlBytes, err := json.Marshal(controls)
	if err != nil {
		return preparedResponse{}, err
	}
	digest := sha256.Sum256(controlBytes)
	controls.Revision = hex.EncodeToString(digest[:])
	response.Controls = controls
	encoded, err = json.Marshal(response)
	if err != nil {
		return preparedResponse{}, err
	}
	if err := requestAvailable(ctx); err != nil {
		return preparedResponse{}, err
	}
	return preparedResponse{body: json.RawMessage(encoded), context: context, owner: page.Owner()}, nil
}

// Data serves the same four-field snapshot for a kit's guarded async reader.
// Responses carry no-store and never support schema-style conditional 304.
func (a *Adapter) Data(ctx contractshttp.Context, selected Selection, data any, controls ui.Controls, fieldErrors []ui.FieldError) contractshttp.Response {
	body, err := a.Prepare(ctx, selected, data, controls, fieldErrors)
	if err != nil {
		return failure(ctx, err)
	}
	ctx.Response().Header("Cache-Control", "no-store")
	ctx.Response().Header("X-Content-Type-Options", "nosniff")
	if ctx.Request().Method() == http.MethodHead {
		body = nil
	}
	return availableResponse{ctx: ctx, inner: ctx.Response().Data(http.StatusOK, "application/json; charset=utf-8", body)}
}

// Page sends a complete immutable response as one Inertia Always prop. A
// partial request cannot keep old controls/errors or merge old confidential
// values with a new data snapshot. The callback performs no policy or I/O work.
func (a *Adapter) Page(ctx contractshttp.Context, selected Selection, data any, controls ui.Controls, fieldErrors []ui.FieldError, frame *corehttp.Frame, options ...corehttp.PageOptions) contractshttp.Response {
	prepared, err := a.prepare(ctx, selected, data, controls, fieldErrors)
	if err != nil {
		return failure(ctx, err)
	}
	if a.config.Component == "" {
		return failure(ctx, fmt.Errorf("selected UI kit has no Inertia component"))
	}
	for _, option := range options {
		if option.Status != 0 && option.Status != http.StatusOK {
			return failure(ctx, fmt.Errorf("described UI page cannot replace an error component"))
		}
	}
	ctx.Response().Header("Cache-Control", "no-store")
	// Core prepares shell/CSRF/history first. If that discovers unavailable
	// storage, do not attach a successful UI snapshot to its error page.
	var pageOptions corehttp.PageOptions
	if len(options) > 0 {
		pageOptions = options[0]
	}
	// The owner comes from the same authorized compilation as the response,
	// never from the shared kit component, request input, or caller options.
	pageOptions.MessageOwner = string(prepared.owner)
	response := a.page(ctx, a.config.Component, map[string]any{}, frame, pageOptions)
	if err := requestAvailable(ctx); err != nil {
		return failure(ctx, err)
	}
	inertia := a.inertia()
	inertia.EncryptHistory(ctx)
	// Only the requesting browsing context can acknowledge its own history.
	// A server render (even a successful one) does not prove client adoption.
	// Missing, malformed and different hints all rotate the history key.
	if !historyScopeMatches(ctx.Request().Header(HeaderHistoryScope), prepared.context.Scope) {
		inertia.ClearHistory(ctx)
	}
	inertia.Always(ctx, InertiaProp, func() any { return prepared.body })
	return availableResponse{ctx: ctx, inner: atomicInertiaResponse{ctx: ctx, inner: response}}
}

type atomicInertiaResponse struct {
	ctx   contractshttp.Context
	inner contractshttp.Response
}

func (r atomicInertiaResponse) Render() error {
	// The pinned Inertia engine applies Partial-Except even to Always props.
	// The UI envelope is a reserved atomic snapshot, so excluding it would
	// retain obsolete permissions/errors/data on the client. Preserve every
	// other exclusion and restore the original request after rendering.
	const header = "X-Inertia-Partial-Except"
	request := r.ctx.Request().Origin()
	original := append([]string(nil), request.Header.Values(header)...)
	parts := strings.Split(request.Header.Get(header), ",")
	kept := make([]string, 0, len(parts))
	removed := false
	for _, part := range parts {
		if strings.TrimSpace(part) == InertiaProp {
			removed = true
			continue
		}
		kept = append(kept, part)
	}
	if removed {
		request.Header.Set(header, strings.Join(kept, ","))
		defer func() {
			if original == nil {
				request.Header.Del(header)
			} else {
				request.Header[header] = original
			}
		}()
	}
	return r.inner.Render()
}

func completeControls(controls ui.Controls) ui.Controls {
	controls.Page = append([]ui.ActionControl{}, controls.Page...)
	controls.Records = append([]ui.RecordControls{}, controls.Records...)
	for i := range controls.Records {
		controls.Records[i].Actions = append([]ui.ActionControl{}, controls.Records[i].Actions...)
	}
	controls.Bulk = append([]ui.ActionControl{}, controls.Bulk...)
	controls.Fields = append([]ui.FieldAccess{}, controls.Fields...)
	controls.Named = append([]ui.NamedActionControl{}, controls.Named...)
	return controls
}

func (a *Adapter) filterControls(ctx contractshttp.Context, snapshot *compiledApplication, page *ui.CompiledPage, controls ui.Controls) (ui.Controls, error) {
	actions := map[ui.ActionID]ui.ActionSpec{}
	for _, action := range page.Actions() {
		spec := action.Spec()
		actions[spec.ID] = spec
	}
	filter := func(items []ui.ActionControl) ([]ui.ActionControl, error) {
		out := make([]ui.ActionControl, 0, len(items))
		for _, control := range items {
			spec, ok := actions[control.ID]
			if !ok {
				return nil, fmt.Errorf("%w: undeclared action %s", ui.ErrInvalid, control.ID)
			}
			allowed, err := a.policy(ctx, snapshot, page.ID(), spec.Route, spec.Policy)
			if err != nil {
				return nil, err
			}
			if allowed {
				out = append(out, control)
			}
		}
		return out, nil
	}
	var err error
	controls.Page, err = filter(controls.Page)
	if err != nil {
		return ui.Controls{}, err
	}
	controls.Bulk, err = filter(controls.Bulk)
	if err != nil {
		return ui.Controls{}, err
	}
	for i := range controls.Records {
		controls.Records[i].Actions, err = filter(controls.Records[i].Actions)
		if err != nil {
			return ui.Controls{}, err
		}
	}
	named := make([]ui.NamedActionControl, 0, len(controls.Named))
	for _, item := range controls.Named {
		allowed, err := filter([]ui.ActionControl{item.Action})
		if err != nil {
			return ui.Controls{}, err
		}
		if len(allowed) == 1 {
			named = append(named, item)
		}
	}
	controls.Named = named
	return controls, nil
}
