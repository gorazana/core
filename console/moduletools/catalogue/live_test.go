package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeDescriptionsRequiresOneStrictUniqueManifestArray(t *testing.T) {
	manifest := checkManifestFixture(t, "alpha")
	raw, err := json.Marshal([]Manifest{manifest})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeDescriptions(bytes.NewReader(raw)); err != nil || len(got) != 1 || got[0].Key != "alpha" {
		t.Fatalf("valid export: %#v, %v", got, err)
	}
	duplicate, err := json.Marshal([]Manifest{manifest, manifest})
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{
		"null", "{}", "[] []", string(duplicate),
		strings.Replace(string(raw), `"key":"alpha"`, `"key":"alpha","key":"alpha"`, 1),
		strings.Replace(string(raw), `"key":"alpha"`, `"Key":"alpha"`, 1),
		strings.Replace(string(raw), `"key":"alpha"`, `"key":"alpha","unexpected":true`, 1),
	} {
		if _, err := DecodeDescriptions(strings.NewReader(invalid)); err == nil {
			t.Errorf("accepted ambiguous live export: %s", invalid)
		}
	}
}

func TestDescribeLiveFailureDoesNotExposeChildOutput(t *testing.T) {
	// A synthetic executable stands in for a failed build/configuration
	// process. Its stderr must not become a portable diagnostic because
	// module initialization can include deployment values in errors.
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nprintf '%s\\n' 'synthetic-private-configuration' >&2\nexit 23\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	_, err := DescribeLive(t.Context(), t.TempDir())
	if err == nil || strings.Contains(err.Error(), "synthetic-private-configuration") || !strings.Contains(err.Error(), "fresh module:describe") {
		t.Fatalf("unexpected public failure: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = DescribeLive(ctx, t.TempDir())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation was lost: %v", err)
	}
}

func TestDescribeLiveInvalidSuccessfulOutputDoesNotExposeConfiguration(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for _, output := range []string{
		`[{"synthetic-private-configuration":true}]`,
		"[" + strings.Replace(payrollManifest, `"key": "payroll"`, `"key": "synthetic-private-configuration!"`, 1) + "]",
	} {
		// The output is synthetic and single-quote-free; the local stand-in
		// exits successfully so validation, not process failure, rejects it.
		if strings.Contains(output, "'") {
			t.Fatal("fixture unexpectedly requires shell quoting")
		}
		script := "#!/bin/sh\nprintf '%s\\n' '" + output + "'\n"
		if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		_, err := DescribeLive(t.Context(), t.TempDir())
		if err == nil || strings.Contains(err.Error(), "synthetic-private-configuration") || !strings.Contains(err.Error(), "metadata") {
			t.Errorf("successful malformed child exposed output or passed: %v", err)
		}
	}
}
