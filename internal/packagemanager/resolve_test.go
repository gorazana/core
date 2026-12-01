package packagemanager

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestResolveUsesTheApplicationManager(t *testing.T) {
	for _, test := range []struct {
		name, manifest, tool string
		args, want           []string
	}{
		{"pnpm types", `{"packageManager":"pnpm@10.1.0"}`, "npm", []string{"run", "types"}, []string{"pnpm", "run", "types"}},
		{"pnpm frozen install", `{"packageManager":"pnpm@10.1.0"}`, "npm", []string{"ci", "--no-audit", "--offline", "--no-fund"}, []string{"pnpm", "install", "--frozen-lockfile", "--offline"}},
		{"pnpm install without npm flags", `{"packageManager":"pnpm@10.1.0"}`, "npm", []string{"ci"}, []string{"pnpm", "install", "--frozen-lockfile"}},
		{"pnpm import", `{"packageManager":"pnpm@10.1.0"}`, "pnpm", []string{"import"}, []string{"pnpm", "import"}},
		{"npm keeps ci", `{"packageManager":"npm@10.9.4"}`, "npm", []string{"ci", "--no-audit", "--no-fund"}, []string{"npm", "ci", "--no-audit", "--no-fund"}},
		{"npm declaration wins", `{"packageManager":"npm@10.9.4"}`, "pnpm", []string{"run", "build"}, []string{"npm", "run", "build"}},
		{"npm tool execution", `{"packageManager":"npm@10.9.4"}`, "npx", []string{"vitest", "run"}, []string{"npx", "vitest", "run"}},
		{"pnpm tool execution", `{"packageManager":"pnpm@10.1.0"}`, "npx", []string{"vitest", "run"}, []string{"pnpm", "exec", "vitest", "run"}},
		{"legacy declaration", `{}`, "npm", []string{"run", "glyphs"}, []string{"npm", "run", "glyphs"}},
		{"missing manifest", "", "pnpm", []string{"run", "types"}, []string{"npm", "run", "types"}},
		{"other tool", `{"packageManager":"bun@1.0.0"}`, "go", []string{"run", "."}, []string{"go", "run", "."}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if test.manifest != "" {
				if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(test.manifest), 0644); err != nil {
					t.Fatal(err)
				}
			}
			before := append([]string(nil), test.args...)
			got, err := Resolve(root, test.tool, test.args...)
			want := test.want
			if runtime.GOOS == "windows" && (test.tool == "npm" || test.tool == "pnpm" || test.tool == "npx") {
				want = append([]string{"cmd.exe", "/d", "/v:off", "/c"}, want...)
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("Resolve = %v, %v; want %v", got, err, want)
			}
			if !reflect.DeepEqual(test.args, before) {
				t.Fatalf("Resolve changed caller's arguments: %v", test.args)
			}
		})
	}
}

func TestResolveRefusesUnsupportedManifestWithoutWriting(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "package.json")
	before := `{"packageManager":"bun@1.0.0","scripts":{"build":"vite build"}}`
	if err := os.WriteFile(path, []byte(before), 0644); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"npm", "pnpm", "npx"} {
		if argv, err := Resolve(root, tool, "run", "build"); err == nil || argv != nil {
			t.Fatalf("unsupported manager returned %s executable arguments: %v, %v", tool, argv, err)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || string(after) != before {
		t.Fatalf("Resolve changed package.json: %s, %v", after, err)
	}
}

func TestResolveExecutesTheSelectedManagerWithFixedArguments(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "tools with spaces")
	if err := os.Mkdir(bin, 0755); err != nil {
		t.Fatal(err)
	}
	name, script := "pnpm", "#!/bin/sh\nprintf '%s\\n' \"$@\"\n"
	if runtime.GOOS == "windows" {
		name, script = "pnpm.cmd", "@echo off\r\nfor %%a in (%*) do @echo %%a\r\n"
	}
	for _, executable := range []string{name, strings.Replace(name, "pnpm", "npx", 1)} {
		if err := os.WriteFile(filepath.Join(bin, executable), []byte(script), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"packageManager":"pnpm@10.1.0"}`), 0644); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		tool string
		args []string
		want string
	}{
		{"npm", []string{"run", "dev:vite"}, "run\ndev:vite\n"},
		{"npm", []string{"ci", "--no-audit", "--no-fund"}, "install\n--frozen-lockfile\n"},
		{"npx", []string{"vitest", "run"}, "exec\nvitest\nrun\n"},
	} {
		argv, err := Resolve(root, test.tool, test.args...)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = root
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("execute %v: %v: %s", argv, err, output)
		}
		if got := strings.ReplaceAll(string(output), "\r\n", "\n"); got != test.want {
			t.Fatalf("child arguments = %q, want %q", got, test.want)
		}
	}
}
