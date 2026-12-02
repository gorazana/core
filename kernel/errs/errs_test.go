package errs_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
)

func TestKindDecisions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		kind      errs.Kind
		status    int
		exit      int
		retryable bool
	}{
		{errs.Internal, 500, 1, false},
		{errs.Invalid, 422, 2, false},
		{errs.Unauthenticated, 401, 3, false},
		{errs.Forbidden, 403, 3, false},
		{errs.NotFound, 404, 4, false},
		{errs.Conflict, 409, 5, false},
		{errs.RateLimited, 429, 6, true},
		{errs.Unavailable, 503, 7, true},
		{errs.Timeout, 504, 7, true},
		{errs.Unsupported, 501, 8, false},
	}
	for i, tt := range tests {
		if tt.kind != errs.Kind(i) {
			t.Errorf("kind %d has value %d", i, tt.kind)
		}
		if got := tt.kind.HTTPStatus(); got != tt.status {
			t.Errorf("kind %d HTTPStatus() = %d, want %d", tt.kind, got, tt.status)
		}
		if got := tt.kind.ExitCode(); got != tt.exit {
			t.Errorf("kind %d ExitCode() = %d, want %d", tt.kind, got, tt.exit)
		}
		if got := tt.kind.Retryable(); got != tt.retryable {
			t.Errorf("kind %d Retryable() = %t, want %t", tt.kind, got, tt.retryable)
		}
	}
	unknown := errs.Kind(255)
	if unknown.HTTPStatus() != 500 || unknown.ExitCode() != 1 || unknown.Retryable() {
		t.Fatal("unknown kinds must use the internal failure decisions")
	}
}

func TestNewAndWith(t *testing.T) {
	t.Parallel()
	e := errs.New(errs.Invalid, "records.invalid", "records.errors.invalid")
	if e.Kind != errs.Invalid || e.Code != "records.invalid" || e.Message != "records.errors.invalid" {
		t.Fatalf("New() = %#v", e)
	}
	fields := []errs.Field{{Path: "rows[2].value", Code: "required", Message: "records.errors.required"}}
	if got := e.With(fields...); got != e {
		t.Fatal("With must return the error for chaining")
	}
	fields[0].Code = "changed"
	e.With(errs.Field{Path: "name", Code: "max", Message: "records.errors.max"})
	if len(e.Fields) != 2 || e.Fields[0].Code != "required" || e.Fields[1].Code != "max" {
		t.Fatalf("With must append independently owned fields: %#v", e.Fields)
	}
}

func TestWrapKeepsPrivateCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("private connection details")
	e := errs.Wrap(cause, errs.Unavailable, "records.store_unavailable")
	if e.Kind != errs.Unavailable || e.Code != "records.store_unavailable" {
		t.Fatalf("Wrap() = %#v", e)
	}
	if e.Unwrap() != cause || !errors.Is(e, cause) {
		t.Fatal("Wrap must retain error identity through Unwrap")
	}
	if strings.Contains(e.Error(), cause.Error()) || strings.Contains(fmt.Sprint(e), cause.Error()) {
		t.Fatalf("cause leaked into public error text: %q", e.Error())
	}
	if !strings.Contains(e.Error(), e.Code) {
		t.Fatalf("public error text omits its safe code: %q", e.Error())
	}
	if got := errs.Wrap(nil, errs.Conflict, "records.conflict"); got != nil {
		t.Fatalf("wrapping nil must preserve success: %#v", got)
	}
}

func TestFromClassifiesAndPreservesErrors(t *testing.T) {
	t.Parallel()
	if errs.From(nil) != nil || errs.CodeOf(nil) != "" || errs.KindOf(nil) != errs.Internal {
		t.Fatal("nil must remain absent and have zero-valued accessors")
	}
	unknown := errors.New("private failure details")
	e := errs.From(unknown)
	if e.Kind != errs.Internal || e.Code != "" || e.Message != "" || e.Error() != "operation failed" || !errors.Is(e, unknown) {
		t.Fatalf("unknown error conversion = %#v, text %q", e, e.Error())
	}
	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		wrapped := fmt.Errorf("private call: %w", cause)
		got := errs.From(wrapped)
		if got.Kind != errs.Timeout || got.Code != "" || got.Message != "" || got.Error() != "operation failed" || !errors.Is(got, cause) {
			t.Errorf("From(%v) = %#v", cause, got)
		}
	}
	typed := errs.New(errs.RateLimited, "records.busy", "records.errors.busy").With(errs.Field{Path: "name", Code: "max"})
	typed.Params = map[string]string{"limit": "10"}
	typed.After = 3 * time.Second
	wrapped := fmt.Errorf("private outer text: %w", typed)
	if got := errs.From(wrapped); got != typed {
		t.Fatalf("From must preserve the typed error and its metadata: got %#v", got)
	}
	if errs.KindOf(wrapped) != errs.RateLimited || errs.CodeOf(wrapped) != "records.busy" {
		t.Fatal("kind and code must follow typed errors through wrappers")
	}
	typedContext := errs.Wrap(context.DeadlineExceeded, errs.Conflict, "records.stale")
	if errs.From(typedContext) != typedContext || errs.KindOf(typedContext) != errs.Conflict {
		t.Fatal("an explicitly classified error must keep its classification")
	}
}

func TestIsSearchesEveryJoinedCause(t *testing.T) {
	t.Parallel()
	first := errs.New(errs.NotFound, "records.missing", "records.errors.missing")
	second := errs.New(errs.Conflict, "records.stale", "records.errors.stale")
	joined := fmt.Errorf("outer: %w", errors.Join(first, fmt.Errorf("inner: %w", second)))
	outer := errs.Wrap(joined, errs.Unavailable, "records.unavailable")
	for _, code := range []string{"records.missing", "records.stale", "records.unavailable"} {
		if !errs.Is(outer, code) {
			t.Errorf("Is did not find %q in the joined error tree", code)
		}
	}
	if errs.Is(outer, "records.other") || errs.Is(nil, "") || errs.Is(errors.New("records.stale"), "records.stale") {
		t.Fatal("Is must match typed codes, not error text or absence")
	}
}

func TestFromSkipsTypedNilCauses(t *testing.T) {
	t.Parallel()
	var absent *errs.Error
	live := errs.New(errs.Forbidden, "records.denied", "records.errors.denied")
	joined := fmt.Errorf("outer: %w", errors.Join(absent, live))
	if got := errs.From(joined); got != live {
		t.Fatalf("typed nil hid a live joined error: %#v", got)
	}
	if got := errs.From(errors.Join(absent, context.DeadlineExceeded)); got == nil || got.Kind != errs.Timeout {
		t.Fatalf("typed nil hid a joined context error: %#v", got)
	}
	unknown := errors.New("private failure details")
	if got := errs.From(errors.Join(absent, unknown)); got == nil || got.Kind != errs.Internal || !errors.Is(got, unknown) {
		t.Fatalf("typed nil hid a joined unknown error: %#v", got)
	}
	if got := errs.From(errors.Join(absent, typedView{view: live})); got != live {
		t.Fatalf("typed nil hid a custom As result: %#v", got)
	}
}

type typedView struct{ view *errs.Error }

func (v typedView) Error() string { return "private view details" }

func (v typedView) As(target any) bool {
	typed, ok := target.(**errs.Error)
	if ok {
		*typed = v.view
	}
	return ok
}

func TestErrorTextAndNilReceiver(t *testing.T) {
	t.Parallel()
	var e *errs.Error
	if e.Error() != "" || e.Unwrap() != nil || errs.From(e) != nil {
		t.Fatal("a nil typed error must remain absent")
	}
	if errs.Is(errors.Join(e, errs.New(errs.Conflict, "records.stale", "")), "records.stale") != true {
		t.Fatal("a nil typed error must not hide later joined causes")
	}
	for _, tt := range []struct {
		code, message string
	}{
		{"records.invalid", "records.errors.invalid"},
		{"", "records.errors.invalid"},
		{"records.invalid", ""},
	} {
		text := errs.New(errs.Invalid, tt.code, tt.message).Error()
		if text == "" || !strings.Contains(text, tt.message) || !strings.Contains(text, tt.code) {
			t.Errorf("Error() = %q, omits safe code/message %#v", text, tt)
		}
	}
}
