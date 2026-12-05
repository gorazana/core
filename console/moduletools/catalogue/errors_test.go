package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"golang.org/x/mod/modfile"
)

type catalogueFailedIO struct{ cause error }

func (f catalogueFailedIO) Read([]byte) (int, error)  { return 0, f.cause }
func (f catalogueFailedIO) Write([]byte) (int, error) { return 0, f.cause }

func requireCatalogueFailure(t *testing.T, err error, kind errs.Kind, code string) *errs.Error {
	t.Helper()
	typed, ok := err.(*errs.Error)
	if !ok || typed == nil || typed.Kind != kind || typed.Code != code {
		t.Fatalf("boundary error = %#v, want typed kind %v and code %q", err, kind, code)
	}
	if strings.Contains(err.Error(), "private-value") {
		t.Fatalf("private cause escaped the boundary: %v", err)
	}
	return typed
}

func TestCatalogueIOBoundariesPreserveCausesAndTypedMetadata(t *testing.T) {
	classified := errs.New(errs.RateLimited, "test.catalogue.retry", "retry safely")
	classified.Params = map[string]string{"operation": "read"}
	classified.Fields = []errs.Field{{Path: "source", Code: "busy", Message: "source.busy"}}
	classified.After = 3 * time.Second
	for _, tc := range []struct {
		name  string
		cause error
		kind  errs.Kind
	}{
		{"plain", errors.New("private-value"), errs.Internal},
		{"structured", fmt.Errorf("private-value: %w", classified), errs.RateLimited},
		{"canceled", fmt.Errorf("private-value: %w", context.Canceled), errs.Timeout},
	} {
		for _, operation := range []string{"reader", "command writer"} {
			t.Run(operation+"/"+tc.name, func(t *testing.T) {
				var err error
				kind, code := tc.kind, "core.module.command_failed"
				if operation == "reader" {
					_, err = DecodeDescriptions(catalogueFailedIO{tc.cause})
					code = "core.module.descriptions_read"
					if kind == errs.Internal {
						kind = errs.Unavailable
					}
				} else {
					err = Run(t.Context(), t.TempDir(), []string{"module:list", "--help"}, catalogueFailedIO{tc.cause})
				}
				if tc.name == "structured" {
					code = classified.Code
				}
				typed := requireCatalogueFailure(t, err, kind, code)
				if !errors.Is(err, tc.cause) {
					t.Fatal("original wrapped cause is no longer reachable")
				}
				if tc.name == "structured" && (!errors.Is(err, classified) || !reflect.DeepEqual(typed.Params, classified.Params) || !reflect.DeepEqual(typed.Fields, classified.Fields) || typed.After != classified.After || !strings.Contains(typed.Message, classified.Message)) {
					t.Fatalf("structured metadata was lost: %#v", typed)
				}
			})
		}
	}
	if err := Run(t.Context(), t.TempDir(), []string{"module:list", "--help"}, io.Discard); err != nil {
		t.Fatalf("successful command returned a typed nil: %v", err)
	}
	if got, err := DecodeDescriptions(strings.NewReader("[]")); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("successful empty descriptions changed: %#v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cause := errors.New("private-value")
	err := Run(ctx, t.TempDir(), []string{"module:list", "--help"}, catalogueFailedIO{cause})
	requireCatalogueFailure(t, err, errs.Timeout, "core.module.command_failed")
	if !errors.Is(err, context.Canceled) || !errors.Is(err, cause) {
		t.Fatal("command cancellation discarded one of the joined causes")
	}
}

func TestCatalogueDecodingHidesInputAndPreservesParserTypes(t *testing.T) {
	_, err := DecodeDescriptions(strings.NewReader(`[{"private-value":true}]`))
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.descriptions_invalid")
	_, err = DecodeDescriptions(strings.NewReader(`[invalid]`))
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.descriptions_invalid")
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) {
		t.Fatalf("JSON parser cause is no longer inspectable: %v", err)
	}
	_, err = DecodeDescriptions(strings.NewReader(`[] [invalid]`))
	if !errors.As(err, &syntax) {
		t.Fatalf("trailing document parser cause was discarded: %v", err)
	}
	err = Run(t.Context(), t.TempDir(), []string{"module:check", "--stage=private-value"}, io.Discard)
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.command_invalid")
}

func TestCatalogueLiveBoundaryHidesRunnerAndChildText(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		t.Run(fmt.Sprintf("canceled=%t", canceled), func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			cause := &os.PathError{Op: "execute", Path: "private-value", Err: os.ErrPermission}
			_, err := ObserveLive(ctx, t.TempDir(), func(cmd *exec.Cmd) error {
				fmt.Fprint(cmd.Stdout, "private-value")
				if canceled {
					cancel()
				}
				return cause
			})
			kind := errs.Unavailable
			if canceled {
				kind = errs.Timeout
			}
			requireCatalogueFailure(t, err, kind, "core.module.describe_failed")
			var path *os.PathError
			if !errors.Is(err, cause) || !errors.As(err, &path) || path != cause || !strings.Contains(err.Error(), "fresh module:describe") || canceled && !errors.Is(err, context.Canceled) {
				t.Fatalf("live process classification or causes changed: %v", err)
			}
		})
	}
	_, err := ObserveLive(t.Context(), t.TempDir(), func(cmd *exec.Cmd) error {
		_, err := io.WriteString(cmd.Stdout, `[{invalid]`)
		return err
	})
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.describe_invalid")
	var syntax *json.SyntaxError
	if !errors.As(err, &syntax) || !strings.Contains(err.Error(), "registry observations") {
		t.Fatalf("live decoder cause or safe context was lost: %v", err)
	}
}

func TestCatalogueSourceErrorsKeepPrivateParserAndFilesystemCauses(t *testing.T) {
	source, _ := coreDeclarationSource(t)
	writeCoreDeclarationFile(t, source, "go.mod", "module github.com/gorazana/core\nprivate-value secret\n")
	_, err := ReadCoreManifest(source)
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.source_invalid")
	var parse modfile.ErrorList
	if !errors.As(err, &parse) || !strings.Contains(err.Error(), "go.mod") {
		t.Fatalf("source parser classification or context lost: %v", err)
	}
	_, err = ReadCoreManifest(t.TempDir())
	requireCatalogueFailure(t, err, errs.Unavailable, "core.module.source_unavailable")
	var path *os.PathError
	if !errors.Is(err, os.ErrNotExist) || !errors.As(err, &path) {
		t.Fatalf("missing source filesystem cause lost: %v", err)
	}
	output := boundedSourceOutput{limit: 2}
	if n, err := output.Write([]byte("ok")); n != 2 || err != nil {
		t.Fatalf("bounded writer success changed: %d, %v", n, err)
	}
	if n, err := output.Write([]byte("private-value")); n != 0 {
		t.Fatal("over-limit output was partially accepted")
	} else {
		requireCatalogueFailure(t, err, errs.Invalid, "core.module.source_output_limit")
	}
}

func TestCatalogueObservationErrorsPreserveTheOriginalLock(t *testing.T) {
	_, err := ObservedFacts([]module.Observation{{Module: "alpha", Points: map[string][]string{" private-value": {"name"}}}})
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.observations_invalid")
	lock := Lock{Modules: map[string]LockedModule{"alpha": {}, "beta": {}}}
	next, err := lock.Capture([]string{"alpha", "beta"}, map[string]Registrations{"alpha": {ObservedModule: ObservedModule{Names: []string{"alpha.real"}}}})
	requireCatalogueFailure(t, err, errs.Invalid, "core.module.observation_missing")
	if !reflect.DeepEqual(next, lock) || lock.Modules["alpha"].Observed != nil {
		t.Fatal("missing observation published a partial lock capture")
	}
}
