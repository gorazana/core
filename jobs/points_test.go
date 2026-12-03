package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/jobs"
	"github.com/gorazana/core/kernel/errs"
)

func TestHandlerPreservesTypedPayloadContextAndError(t *testing.T) {
	t.Parallel()
	type payload struct{ ID string }
	want := errors.New("handler failed")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	called := false
	handle, ok := jobs.Handler(func(got context.Context, p payload) error {
		called = true
		if got != ctx || got.Err() != context.Canceled || p.ID != "42" {
			t.Fatalf("handler input changed: %v, %#v", got.Err(), p)
		}
		return want
	}).(func(context.Context, payload) error)
	if !ok || called {
		t.Fatal("registration must retain the typed handler without executing it")
	}
	if err := handle(ctx, payload{ID: "42"}); !errors.Is(err, want) || !called {
		t.Fatalf("handler result = %v, called = %v", err, called)
	}
}

func TestInvalidJobHandlersAreBootErrors(t *testing.T) {
	t.Parallel()
	var typedNil func(context.Context, struct{}) error
	for _, tt := range []struct {
		name   string
		handle any
	}{
		{"missing", nil},
		{"typed nil", typedNil},
		{"non function", 42},
		{"missing context", func(string) error { return nil }},
		{"wrong context", func(int, string) error { return nil }},
		{"missing error", func(context.Context, string) {}},
		{"variadic", func(context.Context, ...string) error { return nil }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := jobs.Jobs.Descriptor().Validate("sample", jobs.Definition{Name: "sample.run", Handle: tt.handle})
			var typed *errs.Error
			if !errors.As(err, &typed) || typed.Code != "core.jobs.invalid_handler" {
				t.Fatalf("expected typed boot error, got %v", err)
			}
		})
	}
}

func TestTypedJobHandlerIsAcceptedWithoutRunning(t *testing.T) {
	t.Parallel()
	called := false
	definition := jobs.Definition{Name: "sample.run", Handle: jobs.Handler(func(context.Context, struct{ ID string }) error {
		called = true
		return nil
	})}
	if err := jobs.Jobs.Descriptor().Validate("sample", definition); err != nil || called {
		t.Fatalf("validation = %v, called = %v", err, called)
	}
}
