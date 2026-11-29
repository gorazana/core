package catalogue

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// lock:base records LF content, so a CRLF checkout (core.autocrlf) checks
// the same hashes; it refuses to run in a product (no catalogue/).
func TestBaseHashesIgnoreLineEndingsAndStayInTheStarter(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("modules.lock.json", `{"schema": 1, "source": {"url": "https://example.test/starter.git", "ref": "v1.0.0"}, "modulePath": "example.test/p", "retired": {},
  "modules": {"access": {"origin": "base", "version": "1.0.0", "group": "identity", "from": "modules/identity/access", "files": {}}}}`)
	write("modules/identity/access/module.go", "package access\n\nfunc A() {}\n")
	write("modules/identity/access/types.generated.ts", "export {}\n")
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	if _, err := RefreshBaseHashes(root); err == nil || !strings.Contains(err.Error(), "starter repository") {
		t.Fatalf("lock:base in a product: %v", err)
	}
	write(IndexFile, "{}\n")
	changed, err := RefreshBaseHashes(root)
	if err != nil || strings.Join(changed, ",") != "access" {
		t.Fatalf("refresh = %v, %v", changed, err)
	}
	lock, err := readLockFile(root)
	if err != nil || len(lock.Modules["access"].Files) != 1 {
		t.Fatalf("files = %v, %v", lock.Modules["access"].Files, err)
	}
	write("modules/identity/access/module.go", "package access\r\n\r\nfunc A() {}\r\n")
	if stale, err := StaleBaseModules(root); err != nil || len(stale) != 0 {
		t.Fatalf("CRLF checkout reported stale: %v, %v", stale, err)
	}
	write("modules/identity/access/module.go", "package access\n\nfunc B() {}\n")
	if stale, err := StaleBaseModules(root); err != nil || strings.Join(stale, ",") != "access" {
		t.Fatalf("an edit was not reported: %v, %v", stale, err)
	}
}
