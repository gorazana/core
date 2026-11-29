package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DescribeLive compiles the target source in a fresh process. Metadata boot
// uses isolated synthetic local storage, not the product's operational stores.
// This verifies registrations; it does not certify deployment credentials or
// external services. The Go build may populate its ordinary external cache.
func DescribeLive(ctx context.Context, root string) ([]Manifest, error) {
	temporary, err := os.MkdirTemp("", "starter-module-describe-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temporary)
	cmd := newCatalogueChild(ctx, "run", ".", "artisan", "module:describe", "--json")
	cmd.Dir = root
	cmd.Env = append(os.Environ(),
		"GOFLAGS="+strings.TrimSpace(os.Getenv("GOFLAGS")+" -mod=readonly"),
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
	err = runCatalogueChild(cmd)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("fresh module:describe failed: %w; build or bootstrap diagnostics are omitted because they may contain configuration values", err)
	}
	descriptions, err := DecodeDescriptions(&output)
	if err != nil {
		// Strict decoding remains detailed for direct source readers, but its
		// errors can quote child-provided field names or invalid values.
		return nil, fmt.Errorf("fresh module:describe returned invalid registration metadata; child output is omitted because it may contain configuration values")
	}
	return descriptions, nil
}

// DecodeDescriptions requires one JSON array with strictly valid, uniquely
// keyed manifests. Successful parsing is separate from live/file parity.
func DecodeDescriptions(reader io.Reader) ([]Manifest, error) {
	decoder := json.NewDecoder(reader)
	var raw []json.RawMessage
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode live module descriptions: %w", err)
	}
	if raw == nil {
		return nil, fmt.Errorf("live module descriptions must be an array, not null")
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("live module descriptions must contain one JSON document")
	}
	result, keys := []Manifest{}, map[string]bool{}
	for _, item := range raw {
		manifest, err := DecodeManifest(bytes.NewReader(item))
		if err != nil {
			return nil, err
		}
		if keys[manifest.Key] {
			return nil, fmt.Errorf("live export repeats module %q", manifest.Key)
		}
		keys[manifest.Key] = true
		result = append(result, manifest)
	}
	return result, nil
}
