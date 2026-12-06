package scaffold

import (
	"bytes"
	"errors"
	"go/scanner"
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
)

func TestCompositionRemovalClassifiesWithoutExposingSource(t *testing.T) {
	source := []byte("package bootstrap\nvar value = private-value @\n")
	before := bytes.Clone(source)
	out, err := RemoveComposition(source, "example.test/notes")
	typed, ok := err.(*errs.Error)
	var parse scanner.ErrorList
	if !ok || typed.Kind != errs.Invalid || typed.Code != "core.module.composition_invalid" || !errors.As(err, &parse) || len(out) != 0 {
		t.Fatalf("invalid composition lost its classification or parser cause: %v", err)
	}
	if strings.Contains(err.Error(), "private-value") || !bytes.Equal(source, before) {
		t.Fatal("composition error exposed or changed source")
	}
	valid := []byte(explicitComposition)
	before = bytes.Clone(valid)
	out, err = RemoveComposition(valid, "example.test/library/v2")
	if err != nil || len(out) == 0 || !bytes.Equal(valid, before) {
		t.Fatalf("successful removal changed its input or returned typed nil: %v", err)
	}
	_, err = RemoveComposition(valid, "example.test/missing")
	if typed, ok := err.(*errs.Error); !ok || typed.Kind != errs.Invalid || !strings.Contains(typed.Message, "does not import") {
		t.Fatalf("safe corrective composition context was lost: %v", err)
	}
}

func TestPackageRenderingClassifiesInputAndKeepsSuccessNil(t *testing.T) {
	for _, tc := range []struct{ name, key, path, storage string }{
		{"storage", "notes", "example.test/notes", "invalid"},
		{"key", "bad key", "example.test/notes", "plain"},
		{"path", "notes", "private-value bad", "plain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files, err := RenderPackageStorage(tc.key, tc.path, tc.storage)
			typed, ok := err.(*errs.Error)
			if !ok || typed.Kind != errs.Invalid || typed.Code != "core.module.scaffold_invalid" || files != nil {
				t.Fatalf("invalid package input was not classified: %v", err)
			}
			if strings.Contains(err.Error(), "private-value") {
				t.Fatal("underlying module parser text escaped the boundary")
			}
		})
	}
	files, err := RenderPackageStorage("notes", "example.test/notes", "plain")
	if err != nil || len(files["module.json"]) == 0 {
		t.Fatalf("valid package rendering returned typed nil or no manifest: %v", err)
	}
}
