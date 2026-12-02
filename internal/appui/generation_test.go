package appui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/corepublication"
)

func generationFixture(t *testing.T, installed bool) (string, func(string, bool) ([]byte, error), map[string][]byte) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable")
	}
	root := t.TempDir()
	writeFixture(t, root, "scripts/gorazana-ui-contracts.mjs", contractScript)
	bin := filepath.Join(root, "bin")
	if err = os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	goBinary := filepath.Join(bin, "go")
	compiler, err := exec.LookPath("go")
	if err != nil {
		t.Fatalf("find Go compiler before installing the generator fixture: %v", err)
	}
	if runtime.GOOS == "windows" {
		goBinary += ".exe"
	}
	source := filepath.Join(root, "fake-go.go")
	writeFixture(t, root, "fake-go.go", `package main
import ("os";"path/filepath")
func main(){
 output:=os.Getenv("GORAZANA_UI_OUTPUT_DIR");if output==""{output="."}
 paths:=[]string{"ui/generated/wire.ts","ui/generated/registry.ts","internal/uiassets/wire/wire_gen.go"}
 for index,name:=range paths{
  target:=filepath.Join(output,filepath.FromSlash(name));if err:=os.MkdirAll(filepath.Dir(target),0755);err!=nil{panic(err)}
  if err:=os.WriteFile(target,[]byte("new generated: "+name+"\n"),0644);err!=nil{panic(err)}
  if index==0&&os.Getenv("GORAZANA_UI_TEST_PARTIAL")=="1"{os.Exit(9)}
 }
}`)
	build := exec.Command(compiler, "build", "-o", goBinary, source)
	build.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build portable generator fixture: %v\n%s", err, output)
	}
	original := map[string][]byte{}
	if installed {
		raw, err := os.ReadFile("testdata/react/application-lock.json")
		if err != nil {
			t.Fatal(err)
		}
		lock, err := decodeLock(raw)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range generatedContractPaths {
			data := []byte("old generated: " + name + "\n")
			original[name] = data
			writeFixture(t, root, name, string(data))
			if err = os.Chmod(filepath.Join(root, filepath.FromSlash(name)), 0600); err != nil {
				t.Fatal(err)
			}
			lock.ManagedFiles[name] = corepublication.Digest(data)
		}
		raw, err = encodeJSON(lock)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err = json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		fields["releaseEvidence"] = json.RawMessage(`{"number":9007199254740993,"reference":"future metadata"}`)
		raw, err = encodeJSON(fields)
		if err != nil {
			t.Fatal(err)
		}
		original[LockName] = raw
		writeFixture(t, root, LockName, string(raw))
	}
	writeFixture(t, root, "fail-lock.mjs", `import fs from 'node:fs';
import { syncBuiltinESMExports } from 'node:module';
const original = fs.renameSync;
fs.renameSync = (from,to) => { if (String(to).endsWith('gorazana.ui.lock.json')) throw Object.assign(new Error('controlled lock publication failure'), { code:'EACCES' }); return original(from,to) };
syncBuiltinESMExports();
await import('./scripts/gorazana-ui-contracts.mjs');
`)
	run := func(partial string, failLock bool) ([]byte, error) {
		script := "scripts/gorazana-ui-contracts.mjs"
		if failLock {
			script = "fail-lock.mjs"
		}
		cmd := exec.Command(node, script)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "GORAZANA_UI_TEST_PARTIAL="+partial)
		return cmd.CombinedOutput()
	}
	return root, run, original
}

func TestGeneratedContractsRetryAfterPartialGeneratorFailure(t *testing.T) {
	for _, installed := range []bool{false, true} {
		t.Run(map[bool]string{false: "first-install", true: "existing-install"}[installed], func(t *testing.T) {
			root, run, before := generationFixture(t, installed)
			if output, err := run("1", false); err == nil {
				t.Fatalf("partial generator succeeded: %s", output)
			}
			assertGenerationUnchanged(t, root, before)
			if output, err := run("", false); err != nil {
				t.Fatalf("cannot retry after partial failure: %v\n%s", err, output)
			}
			for _, name := range generatedContractPaths {
				raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
				if err != nil || string(raw) != "new generated: "+name+"\n" {
					t.Fatalf("retry did not publish %s: %q %v", name, raw, err)
				}
			}
			if installed {
				raw, err := os.ReadFile(filepath.Join(root, LockName))
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(string(raw), "9007199254740993") {
					t.Fatal("rounded unrelated UI lock metadata")
				}
			}
		})
	}
}

func TestGeneratedContractsRollbackAfterLockPublicationFailure(t *testing.T) {
	root, run, before := generationFixture(t, true)
	if output, err := run("", true); err == nil || !strings.Contains(string(output), "controlled lock publication failure") {
		t.Fatalf("missing injected lock failure: %v\n%s", err, output)
	}
	assertGenerationUnchanged(t, root, before)
	if output, err := run("", false); err != nil {
		t.Fatalf("cannot retry after lock publication failure: %v\n%s", err, output)
	}
}

func assertGenerationUnchanged(t *testing.T, root string, before map[string][]byte) {
	t.Helper()
	for _, name := range append(append([]string{}, generatedContractPaths...), LockName) {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if old, existed := before[name]; existed {
			if err != nil || string(raw) != string(old) {
				t.Fatalf("failure changed %s: %q %v", name, raw, err)
			}
			if name != LockName && runtime.GOOS != "windows" {
				info, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
				if err != nil || info.Mode().Perm() != 0600 {
					t.Fatalf("lost original mode for %s: %v", name, err)
				}
			}
		} else if !os.IsNotExist(err) {
			t.Fatalf("failed first install left %s: %v", name, err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".gorazana-ui-contracts-") || strings.Contains(entry.Name(), ".tmp-") {
			t.Fatalf("left generated temporary artifact %s", entry.Name())
		}
	}
}
