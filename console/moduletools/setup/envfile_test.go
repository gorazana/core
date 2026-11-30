package setup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"github.com/subosito/gotenv"
)

const example = "# Application\nAPP_NAME=Starter\nAPP_KEY=\n\n# Database\nDB_CONNECTION=sqlite\nDB_PASSWORD=\nUNRELATED=keep me # trailing\n"

func TestEnvFileKeepsCommentsAndWritesPrivately(t *testing.T) {
	dir := t.TempDir()
	e := EnvFile{Path: filepath.Join(dir, ".env"), Example: filepath.Join(dir, ".env.example")}
	if err := os.WriteFile(e.Example, []byte(example), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err := e.Ensure()
	if err != nil || !created {
		t.Fatal(created, err)
	}
	secret := `p@ss w0rd $HOME "quoted"`
	if err := e.Set([]EnvValue{{Key: "APP_NAME", Value: "Hotel Hub"}, {Key: "DB_PASSWORD", Value: secret, Secret: true}, {Key: "NEW_KEY", Value: "x"}}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(e.Path)
	if err != nil {
		t.Fatal(err)
	} else if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode())
	}
	content, _ := os.ReadFile(e.Path)
	got := string(content)
	for _, want := range []string{"# Application\n", "\n\n# Database\n", "UNRELATED=keep me # trailing\n", "APP_NAME='Hotel Hub'\n", "NEW_KEY=x\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	// Goravel reads .env with gotenv: the stored values must round-trip.
	parsed, err := gotenv.StrictParse(strings.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if parsed["DB_PASSWORD"] != secret || parsed["APP_NAME"] != "Hotel Hub" || len(parsed["APP_KEY"]) != 32 || parsed["UNRELATED"] != "keep me" {
		t.Fatalf("parsed %q", parsed)
	}
	// Idempotent: a second Ensure keeps the key.
	key := parsed["APP_KEY"]
	if _, err := e.Ensure(); err != nil {
		t.Fatal(err)
	}
	if values, _ := e.Read(); values["APP_KEY"] != key {
		t.Fatal("Ensure replaced an existing key")
	}
}

func TestEnvValuesRoundTripThroughGotenv(t *testing.T) {
	for _, v := range []string{"plain", "with space", "dollar$HOME", `back\slash`, "it's", `a"b`, "#hash", "=eq", "ünïcode"} {
		if ValidEnvSecret(v) != nil {
			t.Fatalf("%q refused", v)
		}
		parsed, err := gotenv.StrictParse(strings.NewReader("K=" + QuoteEnv(v) + "\n"))
		if err != nil || parsed["K"] != v {
			t.Errorf("%q → %q → %q (%v)", v, QuoteEnv(v), parsed["K"], err)
		}
	}
	for _, v := range []string{"it's $x", "it's \"q\"", "line\nbreak"} {
		if ValidEnvSecret(v) == nil {
			t.Errorf("%q accepted", v)
		}
	}
}

func TestEnvPlanReportsChanges(t *testing.T) {
	dir := t.TempDir()
	e := EnvFile{Path: filepath.Join(dir, ".env"), Example: filepath.Join(dir, ".env.example")}
	_ = os.WriteFile(e.Example, []byte(example), 0o644)
	changes, err := e.Plan([]EnvValue{{Key: "APP_NAME", Value: "Starter"}, {Key: "DB_CONNECTION", Value: "postgres"}, {Key: "NEW", Value: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if changes[0].Changed || !changes[1].Changed || !changes[2].Changed || changes[2].Existed {
		t.Fatalf("%+v", changes)
	}
	if e.Exists() {
		t.Fatal("Plan created .env")
	}
}

// snapshot hashes every file under root except .git, plus Git's view.
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if rel == ".git" {
				return filepath.SkipDir
			}
			out[rel+"/"] = "dir"
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, _ := d.Info()
		sum := sha256.Sum256(content)
		out[rel] = hex.EncodeToString(sum[:]) + " " + info.Mode().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDryRunOnARealCheckoutChangesNothing(t *testing.T) {
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "ignore env")
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("# local\nAPP_NAME=Starter\nAPP_KEY=0123456789abcdef0123456789abcdef\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, root)
	host := System{Root: root, Artisan: []string{"false"}}
	script := happy()
	script[text("app.tenant", "hotel")] = []string{"yes"}
	script[text("app.t.name", "Hotel")] = []string{"Grand Hotel"}
	script[text("id.module")] = []string{"github.com/acme/hotelhub"}
	c := newConsole(script)
	w := &Wizard{Console: c, Host: host, DryRun: true}
	if err := w.Run(context.Background()); err != nil {
		t.Fatal(err, c.out.String())
	}
	after := snapshot(t, root)
	if len(before) != len(after) {
		t.Fatalf("files changed: %d → %d", len(before), len(after))
	}
	var changed []string
	for k, v := range before {
		if after[k] != v {
			changed = append(changed, k)
		}
	}
	sort.Strings(changed)
	if len(changed) > 0 {
		t.Fatalf("dry run changed %v", changed)
	}
	out := c.out.String()
	for _, want := range []string{"Would rewrite 10 tracked files (module oldco → github.com/acme/hotelhub):", "  go.mod", "APP_NAME ..... Hotel Hub",
		"AUTH_SEED_PASSWORD ..... ••••", "..... go run . artisan migrate", "..... go run . artisan tenant:create", text("dry.nothing")} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, adminPassword) {
		t.Fatal("secret printed")
	}
}

func TestSystemAppliesEnvAndRenameOnACheckout(t *testing.T) {
	root := fixture(t)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "ignore env")
	host := System{Root: root}
	f := host.Probe(context.Background())
	if f.Module != "oldco" || !f.GitClean || f.EnvExists || f.KeySet {
		t.Fatalf("facts %+v", f)
	}
	if _, err := host.EnsureEnv(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f = host.Probe(context.Background()); !f.EnvExists || !f.KeySet || !f.GitClean {
		t.Fatalf("after ensure %+v", f)
	}
	if err := host.Run(context.Background(), failingTestCommand(t, "boom")); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("run error %v", err)
	}
}
