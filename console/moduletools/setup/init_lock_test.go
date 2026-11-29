package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func initLockDigest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func writeInitLock(t *testing.T, root string, document map[string]any) {
	t.Helper()
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readInitLock(t *testing.T, root string) map[string]any {
	t.Helper()
	var document map[string]any
	if err := json.Unmarshal([]byte(read(t, root, "modules.lock.json")), &document); err != nil {
		t.Fatal(err)
	}
	return document
}

func initLockFixture(t *testing.T) string {
	t.Helper()
	root := fixture(t)
	clean := "package alphamodule\n\nimport _ \"oldco/core/module\"\n"
	pristine := "package alphamodule\n\nimport _ \"oldco/core/http\"\n"
	files := map[string]string{
		"modules/records/alpha/module.go": clean,
		"modules/records/alpha/custom.go": pristine + "\n// A committed product customization.\n",
		"modules/records/alpha/README.md": "Module documentation without an import path.\n",
		"modules/content/beta/module.go":  "package betamodule\n",
		"modules/finance/delta/module.go": "package deltamodule\n",
	}
	for relative, content := range files {
		filename := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeInitLock(t, root, map[string]any{
		"schema":     1,
		"source":     map[string]any{"url": "https://github.com/elcomware/enterprise-starter", "ref": strings.Repeat("a", 40)},
		"modulePath": "oldco",
		"modules": map[string]any{
			"alpha": map[string]any{
				"origin": "base", "version": "1.0.0", "group": "records", "from": "modules/records/alpha",
				"files": map[string]string{
					"module.go": initLockDigest(clean),
					"custom.go": initLockDigest(pristine),
					"README.md": initLockDigest(files["modules/records/alpha/README.md"]),
					"gone.go":   initLockDigest("package alphamodule\n"),
				},
			},
			"beta": map[string]any{
				"origin": "catalogue", "version": "2.0.0", "group": "content", "from": "catalogue/records/beta", "installedAt": "2026-11-17", "files": map[string]string{},
			},
			"delta": map[string]any{"origin": "local", "group": "finance"},
		},
		"retired": map[string]any{
			"gamma": map[string]any{
				"removedAt":  "2026-11-17",
				"tables":     map[string]any{"landlord": []string{"gamma_events"}, "tenant": []string{"gamma_records"}},
				"migrations": map[string]any{"landlord": []string{}, "tenant": []string{"20261117000000_create_gamma_records"}},
			},
		},
	})
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "lock fixture")
	return root
}

func TestPlanIncludesModuleLockWithoutWriting(t *testing.T) {
	root := initLockFixture(t)
	before := treeSnapshot(t, root)
	report, err := Plan(root, hotel)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.Changed, "modules.lock.json") {
		t.Errorf("rename plan omitted modules.lock.json: %v", report.Changed)
	}
	if after := treeSnapshot(t, root); !reflect.DeepEqual(after, before) {
		t.Fatal("planning the lock update changed checkout files")
	}
}

func TestInitUpdatesModuleLockWithoutLosingCustomization(t *testing.T) {
	root := initLockFixture(t)
	want := readInitLock(t, root)
	report, err := Init(root, hotel)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(report.Changed, "modules.lock.json") {
		t.Errorf("rename report omitted modules.lock.json: %v", report.Changed)
	}
	for filename, suffix := range map[string]string{"module.go": "/core/module", "custom.go": "/core/http"} {
		if !strings.Contains(read(t, root, "modules/records/alpha/"+filename), hotel.Module+suffix) {
			t.Errorf("module source %s was not renamed", filename)
		}
	}
	want["modulePath"] = hotel.Module
	files := want["modules"].(map[string]any)["alpha"].(map[string]any)["files"].(map[string]any)
	files["module.go"] = initLockDigest(read(t, root, "modules/records/alpha/module.go"))
	// custom.go differed before the rewrite, and gone.go was already missing.
	// Their recorded baselines must remain evidence of those local changes.
	got := readInitLock(t, root)
	if !reflect.DeepEqual(got, want) {
		actual, _ := json.MarshalIndent(got, "", "  ")
		expected, _ := json.MarshalIndent(want, "", "  ")
		t.Errorf("lock update changed more than modulePath and the pristine rewritten file hash:\n got: %s\nwant: %s", actual, expected)
	}

	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "rename with lock")
	before := treeSnapshot(t, root)
	again, err := Init(root, hotel)
	if err != nil || len(again.Changed) != 0 {
		t.Errorf("second rename changed %v: %v", again.Changed, err)
	}
	if after := treeSnapshot(t, root); !reflect.DeepEqual(after, before) {
		t.Error("second rename changed lock or product bytes")
	}
}

func TestInitValidatesPresentModuleLockBeforeRewriting(t *testing.T) {
	for name, run := range map[string]func(string, Options) (Report, error){"plan": Plan, "init": Init} {
		for _, invalid := range []string{"malformed JSON", "unsupported schema", "unknown field", "escaping hash path"} {
			t.Run(name+"/"+invalid, func(t *testing.T) {
				root := initLockFixture(t)
				document := readInitLock(t, root)
				switch invalid {
				case "malformed JSON":
					if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), []byte(`{"schema":`), 0o644); err != nil {
						t.Fatal(err)
					}
				case "unsupported schema":
					document["schema"] = 2
					writeInitLock(t, root, document)
				case "unknown field":
					document["unreviewed"] = true
					writeInitLock(t, root, document)
				case "escaping hash path":
					files := document["modules"].(map[string]any)["alpha"].(map[string]any)["files"].(map[string]any)
					files["../escape.go"] = initLockDigest("package escape\n")
					writeInitLock(t, root, document)
				}
				git(t, root, "add", "-A")
				git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "invalid lock fixture")
				before := treeSnapshot(t, root)
				if _, err := run(root, hotel); err == nil || !strings.Contains(err.Error(), "modules.lock.json") {
					t.Errorf("invalid present lock must be rejected with its path: %v", err)
				}
				if after := treeSnapshot(t, root); !reflect.DeepEqual(after, before) {
					t.Error("invalid lock was discovered after product files had changed")
				}
			})
		}
	}
}

func TestInitRefusesSymlinkModuleLockWithoutWriting(t *testing.T) {
	for name, run := range map[string]func(string, Options) (Report, error){"plan": Plan, "init": Init} {
		t.Run(name, func(t *testing.T) {
			root := initLockFixture(t)
			original := read(t, root, "modules.lock.json")
			target := filepath.Join(t.TempDir(), "external-lock.json")
			if err := os.WriteFile(target, []byte(original), 0o644); err != nil {
				t.Fatal(err)
			}
			filename := filepath.Join(root, "modules.lock.json")
			if err := os.Remove(filename); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, filename); err != nil {
				t.Fatal(err)
			}
			git(t, root, "add", "-A")
			git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "symlink lock fixture")
			before := treeSnapshot(t, root)
			if _, err := run(root, hotel); err == nil || !strings.Contains(err.Error(), "modules.lock.json") {
				t.Errorf("symlink lock must be rejected with its path: %v", err)
			}
			if after := treeSnapshot(t, root); !reflect.DeepEqual(after, before) {
				t.Error("symlink lock allowed product files to change")
			}
			if link, err := os.Readlink(filename); err != nil || link != target {
				t.Errorf("lock symlink changed: %q, %v", link, err)
			}
			if raw, err := os.ReadFile(target); err != nil || string(raw) != original {
				t.Errorf("external lock target changed: %v", err)
			}
		})
	}
}

// The product records the starter revision it was created from as its
// catalogue source: origin without credentials, the tag at HEAD (else the
// commit) and the commit. A checkout without catalogue/ keeps the old source.
func TestInitRecordsTheStarterRevisionAsCatalogueSource(t *testing.T) {
	root := initLockFixture(t)
	if _, err := Init(root, hotel); err != nil {
		t.Fatal(err)
	}
	if source := readInitLock(t, root)["source"].(map[string]any); source["ref"] != strings.Repeat("a", 40) || source["commit"] != nil {
		t.Fatalf("no catalogue at HEAD: source = %v", source)
	}

	root = initLockFixture(t)
	if err := os.MkdirAll(filepath.Join(root, "catalogue"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "catalogue", "catalogue.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "catalogue")
	git(t, root, "tag", "v9.9.9")
	git(t, root, "remote", "add", "origin", "https://reader:synthetic-token@example.test/starter.git")
	head := revParseHead(t, root)
	if _, err := Init(root, hotel); err != nil {
		t.Fatal(err)
	}
	source := readInitLock(t, root)["source"].(map[string]any)
	if source["url"] != "https://example.test/starter.git" || source["ref"] != "v9.9.9" || source["commit"] != head {
		t.Fatalf("source = %v", source)
	}
}

func revParseHead(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
