package appupgrade

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	core "github.com/gorazana/core"
	"github.com/gorazana/core/internal/corepublication"
)

const userCoreConfig = `package config

import "github.com/gorazana/core/facades"

func init() {
	config := facades.Config()
	config.Add("core", map[string]any{
		// Selected providers.
		"capabilities": map[string]any{
			"search.searcher": "catalogue", // "}" in a comment
		},
	})
}
`

func TestWithCoreSecurityKeepsCapabilitiesByteForByte(t *testing.T) {
	edited, ok := withCoreSecurity([]byte(userCoreConfig))
	if !ok || !bytes.Contains(edited, []byte(`"open": config.Env("CORE_SECURITY_OPEN", "false")`)) {
		t.Fatalf("security entry not added:\n%s", edited)
	}
	capabilities := userCoreConfig[strings.Index(userCoreConfig, `		// Selected`):strings.Index(userCoreConfig, `	})`)]
	if !bytes.Contains(edited, []byte(capabilities)) || !bytes.HasSuffix(edited, []byte("\t})\n}\n")) {
		t.Fatalf("capabilities changed:\n%s", edited)
	}
	again, ok := withCoreSecurity(edited)
	if !ok || !bytes.Equal(again, edited) {
		t.Fatal("a file with a security entry changed")
	}
	if _, ok := withCoreSecurity([]byte("package config\n")); ok {
		t.Fatal("unrecognised file accepted")
	}
}

func TestUpgradeAddsCoreConfigOrItsSecurityEntry(t *testing.T) {
	stub, err := core.Stubs.ReadFile("stubs/config/core.go.stub")
	if err != nil {
		t.Fatal(err)
	}
	next := map[string][]byte{coreConfigPath: stub}
	// Absent: the published file is created.
	root := t.TempDir()
	base := corepublication.Baseline{}
	old, incoming, err := rebaseCoreConfig(root, &base, map[string][]byte{}, next)
	if err != nil {
		t.Fatal(err)
	}
	p, err := prepare(t.Context(), root, base, old, incoming, nil, retainedComparison{})
	if err != nil || len(p.conflicts) != 0 || len(p.edits) != 1 || !bytes.Equal(p.edits[0].after.data, stub) {
		t.Fatalf("absent config/core.go plan = %+v, %v", p, err)
	}
	// Present without the entry: the application's file gains it.
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, coreConfigPath), []byte(userCoreConfig), 0o644); err != nil {
		t.Fatal(err)
	}
	base = corepublication.Baseline{Files: map[string]string{}}
	old, incoming, err = rebaseCoreConfig(root, &base, map[string][]byte{}, next)
	if err != nil {
		t.Fatal(err)
	}
	p, err = prepare(t.Context(), root, base, old, incoming, nil, retainedComparison{})
	want, _ := withCoreSecurity([]byte(userCoreConfig))
	if err != nil || len(p.conflicts) != 0 || len(p.edits) != 1 || !bytes.Equal(p.edits[0].after.data, want) {
		t.Fatalf("existing config/core.go plan = %+v, %v", p, err)
	}
}
