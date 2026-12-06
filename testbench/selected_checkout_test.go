package testbench

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestSelectedCheckoutUsesRequiredLocalSourceWithoutWriting(t *testing.T) {
	checkout := selectionCheckout(t, "notes", nil, nil)
	app := t.TempDir()
	relative, err := filepath.Rel(app, checkout.dir)
	if err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "notes")
	if err := os.Symlink(checkout.dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, replacement := range []string{checkout.dir, relative, alias} {
		raw := "module example.test/bench\nrequire example.test/notes v1.0.0\nreplace example.test/notes => " + strconv.Quote(replacement) + "\n"
		name := filepath.Join(app, "go.mod")
		if err := os.WriteFile(name, []byte(raw), 0o640); err != nil {
			t.Fatal(err)
		}
		selected, err := selectedCheckout(app, checkout.mod)
		if err != nil || selected != checkout.dir {
			t.Fatalf("actual selected source = %q, %v", selected, err)
		}
		if after, err := os.ReadFile(name); err != nil || string(after) != raw {
			t.Fatalf("reading selection changed application requirements: %q, %v", after, err)
		}
	}
}

func TestSelectedCheckoutRejectsAmbiguousOrUnownedGoSelection(t *testing.T) {
	checkout := selectionCheckout(t, "notes", nil, nil)
	for name, body := range map[string]string{
		"not required":                      "replace example.test/notes => " + strconv.Quote(checkout.dir),
		"no local replacement":              "require example.test/notes v1.0.0",
		"versioned source":                  "require example.test/notes v1.0.0\nreplace example.test/notes => example.test/other v1.0.0",
		"versioned requirement replacement": "require example.test/notes v1.0.0\nreplace example.test/notes v1.0.0 => " + strconv.Quote(checkout.dir),
		"multiple replacements":             "require example.test/notes v1.0.0\nreplace example.test/notes => " + strconv.Quote(checkout.dir) + "\nreplace example.test/notes v1.0.0 => " + strconv.Quote(checkout.dir),
		"unavailable source":                "require example.test/notes v1.0.0\nreplace example.test/notes => ./missing",
		"source file":                       "require example.test/notes v1.0.0\nreplace example.test/notes => " + strconv.Quote(filepath.Join(checkout.dir, "go.mod")),
	} {
		t.Run(name, func(t *testing.T) {
			app := t.TempDir()
			if err := os.WriteFile(filepath.Join(app, "go.mod"), []byte("module example.test/bench\n"+body+"\n"), 0o640); err != nil {
				t.Fatal(err)
			}
			if _, err := selectedCheckout(app, checkout.mod); err == nil {
				t.Fatal("ambiguous or unavailable source became selected")
			}
		})
	}
}

func TestSelectedCheckoutRejectsLinkedApplicationIdentity(t *testing.T) {
	checkout := selectionCheckout(t, "notes", nil, nil)
	app := t.TempDir()
	outside := filepath.Join(t.TempDir(), "go.mod")
	raw := "module example.test/bench\nrequire example.test/notes v1.0.0\nreplace example.test/notes => " + strconv.Quote(checkout.dir) + "\n"
	if err := os.WriteFile(outside, []byte(raw), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(app, "go.mod")); err != nil {
		t.Fatal(err)
	}
	if _, err := selectedCheckout(app, checkout.mod); err == nil || !strings.Contains(err.Error(), "regular source file") {
		t.Fatalf("linked application identity accepted: %v", err)
	}
}
