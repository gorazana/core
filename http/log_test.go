package http

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"

	frameworkjson "github.com/goravel/framework/foundation/json"
	frameworklog "github.com/goravel/framework/log"
	"github.com/goravel/framework/log/logger"
	mocksconfig "github.com/goravel/framework/mocks/config"
)

// credentialKey stands in for the access module's private credential-stamp key.
type credentialKey struct{ guard string }

const (
	secretStamp    = "stamp-4f1c9a-credential-secret"
	secretOldEmail = "old-input-person@example.test"
)

// requestContext mirrors what a failed request carries: a correlation ID, a
// tenant scope, a credential stamp and flashed old input.
func requestContext() context.Context {
	ctx := kernelscope.With(context.Background(), kernelscope.Scope{Tenant: 42, Correlation: "corr-0123456789", Unit: "private.unit:99@42", Actor: kernelscope.Actor{ID: 17, Kind: kernelscope.Support}})
	ctx = context.WithValue(ctx, credentialKey{"tenant"}, struct{ Stamp string }{secretStamp})
	return context.WithValue(ctx, formKey{"login"}, FormState{Old: map[string]any{"email": secretOldEmail}})
}

// logThroughHandler writes one entry through Goravel's real text handler,
// as Log().WithContext(ctx) does, and returns the output.
func logThroughHandler(t *testing.T, ctx context.Context, exclude []any) string {
	t.Helper()
	config := mocksconfig.NewConfig(t)
	config.EXPECT().GetString("app.env").Return("testing").Maybe()
	config.EXPECT().Get("logging.context.exclude", []any{}).Return(exclude).Maybe()
	var out bytes.Buffer
	handler := logger.NewIOHandler(&out, config, frameworkjson.New(), slog.LevelDebug, logger.FormatterText)
	frameworklog.NewWriter(ctx, slog.New(frameworklog.HandlerToSlogHandler(handler))).Warningf("Request failed: %v", "boom")
	return out.String()
}

func TestRawRequestContextLeaksIntoGoravelLogs(t *testing.T) {
	// The control case: without LogContext, Goravel dumps every value.
	out := logThroughHandler(t, requestContext(), nil)
	if !strings.Contains(out, secretStamp) || !strings.Contains(out, secretOldEmail) {
		t.Fatalf("expected the raw context to reach the handler, got:\n%s", out)
	}
}

func TestLogContextKeepsOnlyCorrelationAndTenant(t *testing.T) {
	out := logThroughHandler(t, LogContext(requestContext()), nil)
	for _, secret := range []string{secretStamp, secretOldEmail, "private.unit:99@42", "ID:17"} {
		if strings.Contains(out, secret) {
			t.Fatalf("log entry leaked %q:\n%s", secret, out)
		}
	}
	for _, want := range []string{"Correlation:corr-0123456789", "Tenant:42", "Request failed: boom"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log entry is missing %q:\n%s", want, out)
		}
	}
}

func TestLogContextWithoutRequestValues(t *testing.T) {
	//lint:ignore SA1012 Verify the supported nil input produces an empty logging context.
	if values := LogContext(nil); kernelscope.From(values) != (kernelscope.Scope{}) {
		t.Fatal("a nil context must yield an empty log context")
	}
	out := logThroughHandler(t, LogContext(context.Background()), nil)
	if strings.Contains(out, "[Context]") {
		t.Fatalf("an empty log context must not print a context line:\n%s", out)
	}
}

func TestConfiguredExclusionDropsFormState(t *testing.T) {
	// config/logging.go excludes private keys by fully qualified type name,
	// as defence in depth for code that bypasses LogContext.
	out := logThroughHandler(t, requestContext(), []any{"github.com/gorazana/core/http.formKey", "github.com/gorazana/core/http.credentialKey"})
	if strings.Contains(out, secretOldEmail) || strings.Contains(out, secretStamp) {
		t.Fatalf("excluded keys reached the log:\n%s", out)
	}
	if !strings.Contains(out, "corr-0123456789") {
		t.Fatalf("non-excluded values should remain:\n%s", out)
	}
}
