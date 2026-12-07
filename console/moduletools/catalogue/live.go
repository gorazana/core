package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"unicode/utf8"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

// DescribeLive compiles the target source in a fresh process. Metadata boot
// uses isolated synthetic local storage, not the product's operational stores.
// The Go build may populate its ordinary external cache.
func DescribeLive(ctx context.Context, root string) ([]manifest.Manifest, error) {
	return describeLive(ctx, root, "declared metadata", DecodeDescriptions, nil)
}

func describeLive[T any](ctx context.Context, root, description string, decode func(io.Reader) (T, error), run func(*exec.Cmd) error, flags ...string) (T, error) {
	var zero T
	temporary, err := os.MkdirTemp("", "starter-module-describe-")
	if err != nil {
		return zero, catalogueFailure(errs.Wrap(err, errs.Unavailable, "core.module.describe_failed"), "prepare fresh module:describe storage")
	}
	defer os.RemoveAll(temporary)
	args := append([]string{"run", ".", "artisan", "module:describe", "--json"}, flags...)
	cmd := newCatalogueChild(ctx, args...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"GOWORK=off", catalogueToolchain(ctx, root), "GOFLAGS=-mod=readonly", "GIT_TERMINAL_PROMPT=0",
		"STARTER_MODULE_METADATA_DIRECTORY="+temporary,
		"APP_ENV=testing", "APP_KEY=0123456789abcdef0123456789abcdef",
		"DB_CONNECTION=sqlite", "DB_DATABASE="+filepath.Join(temporary, "metadata.sqlite"),
		"CACHE_STORE=memory", "SESSION_DRIVER=file",
		"TENANT_SHARED_CONNECTION=sqlite", "TENANT_DATABASE_SERVERS=",
		"TENANT_DATABASE_DIRECTORY="+filepath.Join(temporary, "tenants"),
		"TENANT_LOCK_DIRECTORY="+filepath.Join(temporary, "locks"), "STARTER_E2E_SERVER=0",
	)
	// Configuration and third-party initialization failures may include
	// deployment values. Diagnostics preserve the exit reason, not raw output.
	cmd.Stderr = io.Discard
	var output bytes.Buffer
	cmd.Stdout = &output
	if run == nil {
		run = (*exec.Cmd).Run
	}
	err = run(cmd)
	if err != nil {
		stopExitedCatalogueChild(cmd)
		if ctx.Err() != nil {
			err = errors.Join(err, ctx.Err())
		}
		return zero, catalogueFailure(errs.Wrap(err, errs.Unavailable, "core.module.describe_failed"), "fresh module:describe failed; build or bootstrap diagnostics are omitted because they may contain configuration values")
	}
	descriptions, err := decode(&output)
	if err != nil {
		return zero, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.describe_invalid"), fmt.Sprintf("fresh module:describe returned invalid %s; child output is omitted because it may contain configuration values", description))
	}
	return descriptions, nil
}

// DecodeDescriptions requires one JSON array with strictly valid, uniquely
// keyed manifests. Successful parsing is separate from live/file parity.
func DecodeDescriptions(reader io.Reader) ([]manifest.Manifest, error) {
	if reader == nil {
		return nil, errs.New(errs.Invalid, "core.module.descriptions_invalid", "live module descriptions reader is nil")
	}
	input, err := io.ReadAll(reader)
	if err != nil {
		return nil, catalogueFailure(errs.Wrap(err, errs.Unavailable, "core.module.descriptions_read"), "read live module descriptions")
	}
	if !utf8.Valid(input) {
		return nil, errs.New(errs.Invalid, "core.module.descriptions_invalid", "live module descriptions must be valid UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	var raw []json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.descriptions_invalid"), "decode live module descriptions")
	}
	if raw == nil {
		return nil, errs.New(errs.Invalid, "core.module.descriptions_invalid", "live module descriptions must be an array, not null")
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return nil, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.descriptions_invalid"), "live module descriptions must contain one JSON document")
		}
		return nil, errs.New(errs.Invalid, "core.module.descriptions_invalid", "live module descriptions must contain one JSON document")
	}
	result, keys := []manifest.Manifest{}, map[string]bool{}
	for _, item := range raw {
		declaration, err := manifest.Decode(bytes.NewReader(item))
		if err != nil {
			return nil, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.descriptions_invalid"), "invalid manifest in live module descriptions")
		}
		if keys[declaration.Key] {
			return nil, errs.New(errs.Invalid, "core.module.descriptions_invalid", fmt.Sprintf("live export repeats module %q", declaration.Key))
		}
		keys[declaration.Key] = true
		result = append(result, declaration)
	}
	return result, nil
}
