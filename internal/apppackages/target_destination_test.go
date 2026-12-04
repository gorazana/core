package apppackages

import (
	"errors"
	"io/fs"
	"testing"
)

func TestTargetOwnershipRejectsForbiddenPathsBeforeFileReads(t *testing.T) {
	for _, name := range []string{"../outside.go", "/outside.go", "cmd/../main.go", `cmd\native.go`, "cmd/native:main.go", "cmd/native\x00.go", "cmd/native\n.go", "cmd/.native/main.go", "bootstrap/app.go", "core/resources/page.go"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			owned := map[string]string{name: targetHash([]byte("package main"))}
			if err := checkTargetFiles(root, owned); err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("unsafe target reached file read: %v", err)
			}
			if err := checkTargetReferences(root, "example.com/app", map[string]map[string]string{"native": owned}, map[string][]targetFile{"native": nil}); err == nil || errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("unsafe reference reached file read: %v", err)
			}
		})
	}
}
