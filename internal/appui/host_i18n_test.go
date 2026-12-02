package appui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestGeneratedHostSynchronizesBothMessageStores(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable for generated host message-store execution")
	}
	root := hostFixture(t)
	files, err := renderHost(root, "example.test/uiapp")
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range files {
		writeHostTestFile(t, root, name, raw)
	}
	// Execute current Core's real stores and resolver, plus byte-exact source
	// from the accepted kit. No network or fake message-store implementation.
	for _, name := range []string{"i18n.ts", "messages.ts", "product.ts", "page_resolver.ts"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "resources", "js", "lib", name))
		if err != nil {
			t.Fatal(err)
		}
		writeHostTestFile(t, root, filepath.Join("core", "resources", "js", "lib", name), raw)
	}
	for name, digest := range map[string]string{
		"messages.ts": "0da2a695df14a43437d86c85f78a0a71a9d0e7d465409a9965bb19eab5388149",
		"product.ts":  "b9a13410b8b818b14ec081484010cecae409cf195b666d36557b35e15ce929a0",
	} {
		raw, err := os.ReadFile(filepath.Join("testdata", "react", "messages", name))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
			t.Fatalf("accepted kit source %s changed: got %s, want %s", name, got, digest)
		}
		writeHostTestFile(t, root, filepath.Join("kit", "src", "lib", name), raw)
	}
	harness, err := os.ReadFile(filepath.Join("testdata", "host-i18n.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	writeHostTestFile(t, root, "host-i18n.mjs", harness)
	for _, scenario := range []string{
		"initial-render", "described-navigation", "described-title", "special-navigation", "direct-described-and-special-render",
		"missing-null-i18n", "missing-null-product", "missing-null-both",
	} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, node, "--experimental-vm-modules", "host-i18n.mjs", scenario)
			cmd.Dir = root
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("generated host %s: %v\n%s", scenario, err, output)
			}
		})
	}
}

func TestRenderHostRejectsUnrecognizedI18nStartup(t *testing.T) {
	const sync = "syncI18n((props.initialPage.props as { i18n?: I18nView }).i18n, sharedProps.product)"
	for name, replacement := range map[string]string{
		"missing":   "// application-owned message synchronization",
		"changed":   "syncI18n(sharedProps.i18n as I18nView, sharedProps.product)",
		"duplicate": sync + "\n    " + sync,
	} {
		t.Run(name, func(t *testing.T) {
			root := hostFixture(t)
			path := filepath.Join(root, "core", "resources", "js", "app.tsx")
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(before, []byte(sync)) != 1 {
				t.Fatal("Core startup fixture no longer has the expected initial sync")
			}
			before = bytes.Replace(before, []byte(sync), []byte(replacement), 1)
			if err := os.WriteFile(path, before, 0644); err != nil {
				t.Fatal(err)
			}
			if _, err := renderHost(root, "example.test/uiapp"); err == nil {
				t.Fatal("accepted an unrecognized initial message synchronization")
			}
			if after, err := os.ReadFile(path); err != nil || !bytes.Equal(before, after) {
				t.Fatal("changed application-owned startup while rejecting it")
			}
		})
	}
}
