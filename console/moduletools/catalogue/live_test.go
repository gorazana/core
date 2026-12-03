package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestDecodeDescriptionsRequiresOneStrictUniqueManifestArray(t *testing.T) {
	declaration := declaredCheckFixture(t, "alpha", "")
	raw, err := json.Marshal([]manifest.Manifest{declaration})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeDescriptions(bytes.NewReader(raw)); err != nil || len(got) != 1 || got[0].Key != "alpha" {
		t.Fatalf("valid export: %#v, %v", got, err)
	}
	duplicate, err := json.Marshal([]manifest.Manifest{declaration, declaration})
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

// describeFixture supplies a real Go entry point for the same go run command
// on every host. Its output and status are controlled independently.
func describeFixture(t *testing.T, output string, fail bool) string {
	t.Helper()
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	source := "package main\nimport \"fmt\"\nfunc main(){fmt.Print(" + strconv.Quote(output) + ")}"
	if fail {
		source = "package main\nimport (\"fmt\"; \"os\")\nfunc main(){fmt.Fprint(os.Stderr," + strconv.Quote(output) + ");os.Exit(23)}"
	}
	for name, content := range map[string]string{"go.mod": "module example.test/fixture\n\ngo 1.26.11\n", "main.go": source} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestDescribeLiveFailureDoesNotExposeChildOutput(t *testing.T) {
	root := describeFixture(t, "synthetic-private-configuration", true)
	_, err := DescribeLive(t.Context(), root)
	if err == nil || strings.Contains(err.Error(), "synthetic-private-configuration") || !strings.Contains(err.Error(), "fresh module:describe") {
		t.Fatalf("unexpected public failure: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = DescribeLive(ctx, root)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation was lost: %v", err)
	}
}

func TestDescribeLiveInvalidSuccessfulOutputDoesNotExposeConfiguration(t *testing.T) {
	for _, output := range []string{
		`[{"synthetic-private-configuration":true}]`,
		"[" + strings.Replace(declarationFixture, `"key":"sample"`, `"key":"synthetic-private-configuration!"`, 1) + "]",
	} {
		_, err := DescribeLive(t.Context(), describeFixture(t, output, false))
		if err == nil || strings.Contains(err.Error(), "synthetic-private-configuration") || !strings.Contains(err.Error(), "metadata") {
			t.Errorf("successful malformed child exposed output or passed: %v", err)
		}
	}
}

func TestDescribeLiveReadsStrictSchemaTwoDeclaredMetadata(t *testing.T) {
	got, err := DescribeLive(t.Context(), describeFixture(t, "["+declarationFixture+"]", false))
	if err != nil {
		t.Fatal(err)
	}
	want, err := manifest.Decode(strings.NewReader(declarationFixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], want) {
		t.Fatalf("fresh declared output differs from the authoritative parser: %#v", got)
	}
}
