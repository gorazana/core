package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/internal/corecompat"
)

// newPackage writes a standalone Gorazana module package: the same layout
// make:module creates inside an application, as its own Go module with a
// manifest, README and CI that runs it on the test bench.
func newPackage(args []string) error {
	fs := flag.NewFlagSet("new-package", flag.ExitOnError)
	group := fs.String("group", "", "module group (identity, platform, records, ...)")
	storage := fs.String("storage", "plain", "storage mode: plain or tenant")
	org := fs.String("org", "gorazana", "GitHub owner of the package repository")
	dir := fs.String("dir", "", "target directory (default ./<key>)")
	key := ""
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		key, args = args[0], args[1:]
	}
	_ = fs.Parse(args)
	if key == "" && fs.NArg() == 1 {
		key = fs.Arg(0)
	}
	if key == "" || *group == "" {
		return fmt.Errorf("usage: gorazana new-package <key> --group <group> [--storage plain|tenant] [--org gorazana] [--dir ./<key>]")
	}
	target := *dir
	if target == "" {
		target = key
	}
	if _, err := os.Stat(target); err == nil {
		return fmt.Errorf("%s already exists", target)
	}
	importPath := "github.com/" + *org + "/" + key
	files, err := scaffold.RenderPackageStorage(key, *group, importPath, *storage)
	if err != nil {
		return err
	}
	// Feature tests boot an application, so they run inside the test bench
	// app: they live under _testbench/ (ignored by the Go tool here) and
	// import the app through the placeholder module path "app".
	for name, data := range files {
		if strings.HasPrefix(name, "tests/feature/") {
			delete(files, name)
			files["_testbench/"+strings.TrimPrefix(name, "tests/")] = bytes.ReplaceAll(data, []byte(`"`+importPath+`/bootstrap"`), []byte(`"app/bootstrap"`))
		}
	}
	// Generated descriptors use this core's API, including UI metadata. Keep
	// published builds on their exact tag or pseudo-version; local development
	// uses the first compatible release and the testbench's --core replacement.
	info, _ := debug.ReadBuildInfo()
	coreVersion := buildVersion(info)
	if coreVersion == "" {
		coreVersion = corecompat.DevelopmentVersion
	}
	setPackageCoreVersion(files, importPath, coreVersion)
	files["module.json"], err = packageManifest(key, *group, *storage, files, coreVersion)
	if err != nil {
		return err
	}
	files[".gitignore"] = []byte("node_modules/\n.testbench/\n")
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		path := filepath.Join(target, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, files[name], 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("Wrote %d files to %s (%s).\nNext: git init, then use the core testbench:\n  gorazana testbench init --version %s\n  gorazana testbench add <defender checkout> <tenancy checkout> %s\n  gorazana testbench test %s\n", len(names), target, importPath, coreVersion, target, target)
	return nil
}

// Keep the package dependency, verification workflow and setup instructions on
// the same core API, including when the generating CLI uses a pseudo-version.
func setPackageCoreVersion(files map[string][]byte, importPath, coreVersion string) {
	files["go.mod"] = []byte(fmt.Sprintf("module %s\n\ngo 1.26.11\n\nrequire (\n\tgithub.com/goravel/framework v1.18.0\n\tgithub.com/gorazana/core %s\n)\n", importPath, coreVersion))
	files[".github/workflows/ci.yml"] = []byte(strings.ReplaceAll(ciWorkflow, "__GORAZANA_CORE_VERSION__", coreVersion))
	files["README.md"] = bytes.ReplaceAll(files["README.md"], []byte("\ngorazana testbench init\n"), []byte("\ngorazana testbench init --version "+coreVersion+"\n"))
}

const ciWorkflow = `name: ci
on: [push, pull_request]
permissions:
  contents: read
jobs:
  testbench:
    runs-on: ubuntu-latest
    timeout-minutes: 30
    env:
      GOPRIVATE: github.com/gorazana/*
      GH_TOKEN: ${{ secrets.GORAZANA_CI_TOKEN }}
      GIT_TERMINAL_PROMPT: '0'
      GOWORK: 'off'
      GOMAXPROCS: '2'
      GOFLAGS: '-p=2'
    steps:
      - name: Check private repository access is configured
        run: |
          if [ -z "$GH_TOKEN" ]; then
            echo '::error::Set GORAZANA_CI_TOKEN with read access to core, defender and tenancy.'
            exit 1
          fi
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262
        with:
          path: package
          persist-credentials: false
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262
        with:
          repository: gorazana/defender
          path: defender
          token: ${{ secrets.GORAZANA_CI_TOKEN }}
          persist-credentials: false
      - uses: actions/checkout@11d5960a326750d5838078e36cf38b85af677262
        with:
          repository: gorazana/tenancy
          path: tenancy
          token: ${{ secrets.GORAZANA_CI_TOKEN }}
          persist-credentials: false
      - uses: actions/setup-go@40f1582b2485089dde7abd97c1529aa768e1baff
        with:
          go-version: '1.26.11'
          cache-dependency-path: package/go.mod
      - uses: actions/setup-node@49933ea5288caeca8642d1e84afbd3f7d6820020
        with:
          node-version: '22'
      - run: gh auth setup-git --hostname github.com
      - run: go install github.com/gzuidhof/tygo@v0.2.21
      - run: go run github.com/gorazana/core/cmd/gorazana@__GORAZANA_CORE_VERSION__ testbench init --version __GORAZANA_CORE_VERSION__
      - run: go run github.com/gorazana/core/cmd/gorazana@__GORAZANA_CORE_VERSION__ testbench add defender tenancy package
      - run: go run github.com/gorazana/core/cmd/gorazana@__GORAZANA_CORE_VERSION__ testbench test package
      - run: npm run lint
        working-directory: .testbench/app
`
