package target

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestTargetValidationClassifiesInvalidSelection(t *testing.T) {
	registry := fixtureRegistry()
	cases := []struct {
		name     string
		options  *Options
		registry *module.Registry
	}{
		{"nil options", nil, registry},
		{"nil registry", &Options{}, nil},
		{"missing target", &Options{Name: "missing", Mode: "local"}, registry},
		{"ordinary module", &Options{Name: "core", Mode: "local"}, registry},
		{"missing mode", &Options{Name: "fixture", Mode: "missing"}, registry},
		{"relative storage", &Options{Name: "fixture", Mode: "local", Paths: Paths{Storage: "relative"}}, registry},
		{"relative public", &Options{Name: "fixture", Mode: "local", Paths: Paths{Public: "relative"}}, registry},
		{"relative resources", &Options{Name: "fixture", Mode: "local", Paths: Paths{Resources: "relative"}}, registry},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.options != nil {
				tc.options.registry = registry
			}
			err := tc.options.Validate(tc.registry)
			var classified *errs.Error
			if !errors.As(err, &classified) || classified.Kind != errs.Invalid || classified.Code != "core.target.selection_invalid" {
				t.Fatalf("invalid selection did not return its typed error: %v", err)
			}
			if tc.options != nil && tc.options.registry != nil {
				t.Fatal("invalid selection retained an earlier accepted registry")
			}
		})
	}
	options := Options{}
	if err := options.Validate(registry); err != nil || options.registry != registry {
		t.Fatalf("valid web selection did not return genuine nil and retain its registry: %v", err)
	}
}

func TestTargetManifestValidationHidesPrivateDetails(t *testing.T) {
	descriptor := targetModule("fixture", fixtureModes)
	mutable := &mutableTargetModule{Module: descriptor, metadata: descriptor.Manifest()}
	registry := module.NewRegistry(coreModule(), mutable)
	options := validatedOptions(t, registry, Options{Name: "fixture", Mode: "local"})
	const private = "private-selection-secret"
	mutable.metadata.Key = private
	err := options.Validate(registry)
	var classified *errs.Error
	if !errors.As(err, &classified) || classified.Kind != errs.Invalid || classified.Code != "core.target.selection_invalid" {
		t.Fatalf("invalid manifest did not retain selection classification: %v", err)
	}
	cause := classified.Unwrap()
	if cause == nil || !errors.Is(err, cause) || !strings.Contains(cause.Error(), private) {
		t.Fatal("manifest failure lost the original private diagnostic cause")
	}
	if strings.Contains(err.Error(), private) || strings.Contains(classified.Message, private) || options.registry != nil {
		t.Fatal("manifest failure exposed private metadata or retained accepted state")
	}
}

type failingSelectionModule struct {
	module.Module
	failed bool
	value  any
}

func (m *failingSelectionModule) Manifest() manifest.Manifest {
	if m.failed {
		panic(m.value)
	}
	return m.Module.Manifest()
}

func TestTargetValidationPreservesRecoveredFailureIdentity(t *testing.T) {
	const private = "private-provider-secret"
	structured := errs.New(errs.Conflict, "core.target.fixture_conflict", "fixture.safe_message")
	structured.Params = map[string]string{"selection": "visible"}
	structured.Fields = []errs.Field{{Path: "mode", Code: "fixture.mode"}}
	structured.After = 3 * time.Second
	wrapped := fmt.Errorf("%s: %w", private, structured)
	plain := errors.New(private)
	for _, tc := range []struct {
		name  string
		value any
		cause error
		kind  errs.Kind
		code  string
	}{
		{"plain error", plain, plain, errs.Invalid, "core.target.selection_invalid"},
		{"structured", wrapped, wrapped, errs.Conflict, structured.Code},
		{"canceled", fmt.Errorf("%s: %w", private, context.Canceled), context.Canceled, errs.Timeout, "core.target.selection_invalid"},
		{"deadline", fmt.Errorf("%s: %w", private, context.DeadlineExceeded), context.DeadlineExceeded, errs.Timeout, "core.target.selection_invalid"},
		{"non-error panic", private, nil, errs.Invalid, "core.target.selection_invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			descriptor := &failingSelectionModule{Module: targetModule("fixture", fixtureModes), value: tc.value}
			registry := module.NewRegistry(coreModule(), descriptor)
			options := validatedOptions(t, registry, Options{Name: "fixture", Mode: "local"})
			descriptor.failed = true
			err := options.Validate(registry)
			var classified *errs.Error
			if !errors.As(err, &classified) || classified.Kind != tc.kind || classified.Code != tc.code {
				t.Fatalf("recovered descriptor failure lost classification: %v", err)
			}
			if tc.cause != nil && !errors.Is(err, tc.cause) {
				t.Fatal("recovered descriptor failure lost its complete original cause")
			}
			if strings.Contains(err.Error(), private) || options.registry != nil {
				t.Fatal("recovered failure exposed private text or retained accepted state")
			}
			if tc.name == "structured" && (classified.Message != structured.Message ||
				!reflect.DeepEqual(classified.Params, structured.Params) || !reflect.DeepEqual(classified.Fields, structured.Fields) ||
				classified.After != structured.After || !errors.Is(err, structured)) {
				t.Fatal("recovered typed failure lost metadata or typed cause identity")
			}
		})
	}
}
