package archtest

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"gopkg.in/yaml.v3"
)

//go:embed layers.yaml allow.yaml
var policyFiles embed.FS

func loadAudit(opts Options, core bool) (*audit, error) {
	root, err := moduleRoot(opts.Dir)
	if err != nil {
		return nil, err
	}
	a := &audit{root: root, core: core, opts: opts}
	if err = a.readPolicy(); err != nil {
		return nil, err
	}
	mode := packages.LoadSyntax | packages.NeedModule | packages.NeedForTest
	patterns := []string{"./..."}
	if core {
		for _, name := range []string{"queue", "schedule", "mail", "cache", "translation", "validation", "filesystem", "hash", "crypt", "console", "http"} {
			patterns = append(patterns, "github.com/goravel/framework/contracts/"+name)
		}
	}
	// All compared Go types must come from one load universe. Loading the
	// Goravel interfaces separately would make identical named parameter types
	// appear incompatible to types.Implements.
	loaded, loadErr := packages.Load(&packages.Config{Mode: mode, Dir: root, Tests: true}, patterns...)
	err = loadErr
	if err != nil {
		return nil, err
	}
	if len(loaded) == 0 {
		return nil, fmt.Errorf("no Go packages found in %s", root)
	}
	var loadErrors []string
	for _, p := range loaded {
		for _, e := range p.Errors {
			loadErrors = append(loadErrors, e.Error())
		}
		if p.Module != nil && p.Module.Dir == root {
			a.modulePath = p.Module.Path
			a.packages = append(a.packages, p)
		} else if core && p.ForTest == "" && !strings.HasSuffix(p.ID, ".test") && strings.HasPrefix(p.PkgPath, "github.com/goravel/framework/contracts/") {
			a.goravel = append(a.goravel, p)
		}
	}
	if len(loadErrors) > 0 {
		return nil, fmt.Errorf("architecture package loading failed (never baselined):\n%s", strings.Join(loadErrors, "\n"))
	}
	if a.modulePath == "" {
		return nil, fmt.Errorf("cannot identify module at %s", root)
	}
	if !core {
		metadata, metaErr := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedModule | packages.NeedImports | packages.NeedDeps, Dir: root, Tests: true}, "./...")
		if metaErr != nil {
			return nil, metaErr
		}
		modules := map[string]*packages.Module{}
		packages.Visit(metadata, func(p *packages.Package) bool { modules[p.PkgPath] = p.Module; return true }, nil)
		for _, p := range a.packages {
			for name, imp := range p.Imports {
				if imp != nil {
					imp.Module = modules[name]
				}
			}
		}
	}
	seen := map[string]bool{}
	for _, p := range a.packages {
		if strings.HasSuffix(p.ID, ".test") {
			continue
		}
		for _, tree := range p.Syntax {
			filename := p.Fset.Position(tree.Pos()).Filename
			if seen[filename] {
				continue
			}
			seen[filename] = true
			rel := a.rel(filename)
			if strings.HasPrefix(rel, "../") {
				continue
			}
			raw, readErr := os.ReadFile(filename)
			if readErr != nil {
				return nil, readErr
			}
			a.files = append(a.files, &sourceFile{path: rel, ast: tree, pkg: p, production: !strings.HasSuffix(rel, "_test.go"), text: raw})
		}
	}
	sort.Slice(a.files, func(i, j int) bool { return a.files[i].path < a.files[j].path })
	a.allFiles, err = inventory(root)
	if err != nil {
		return nil, err
	}
	a.trackedFiles = trackedInventory(root)
	return a, nil
}

func (a *audit) readPolicy() error {
	raw, err := policyFiles.ReadFile("layers.yaml")
	if err != nil {
		return err
	}
	if err = decodePolicy(raw, &a.layers); err != nil {
		return err
	}
	// A module can add narrow, accountable exceptions without editing core.
	raw, err = os.ReadFile(filepath.Join(a.root, "testing/archtest/allow.yaml"))
	if os.IsNotExist(err) {
		raw, err = policyFiles.ReadFile("allow.yaml")
	}
	if err != nil {
		return err
	}
	if err = decodePolicy(raw, &a.allow); err != nil {
		return err
	}
	for _, entry := range a.allow {
		if err = validateException(entry); err != nil {
			return err
		}
	}
	return nil
}

func trackedInventory(root string) map[string]bool {
	cmd := exec.Command("git", "ls-files", "--cached", "-z")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil
	}
	files := map[string]bool{}
	for _, name := range strings.Split(string(raw), "\x00") {
		if name != "" {
			files[name] = true
		}
	}
	return files
}

func decodePolicy(raw []byte, value any) error {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	decoder.KnownFields(true)
	return decoder.Decode(value)
}

func moduleRoot(dir string) (string, error) {
	if dir == "" {
		dir = "."
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for {
		if stat, err := os.Stat(filepath.Join(abs, "go.mod")); err == nil && !stat.IsDir() {
			return abs, nil
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return "", fmt.Errorf("no go.mod above %s", dir)
		}
		abs = parent
	}
}

func inventory(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "--cached", "--others", "--exclude-standard", "-z")
	cmd.Dir = root
	if raw, err := cmd.Output(); err == nil {
		var paths []string
		seen := map[string]bool{}
		for _, p := range strings.Split(string(raw), "\x00") {
			if p != "" && !seen[p] {
				if _, err := os.Stat(filepath.Join(root, p)); err == nil {
					paths = append(paths, p)
					seen[p] = true
				}
			}
		}
		sort.Strings(paths)
		return paths, nil
	}
	var paths []string
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		if d.IsDir() {
			if rel != "." && (strings.HasPrefix(d.Name(), ".") && d.Name() != ".github" || d.Name() == "node_modules" || d.Name() == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(paths)
	return paths, err
}

func (a *audit) runProofs() error {
	if len(a.proofs) == 0 {
		return nil
	}
	if os.Getenv("GORAZANA_ARCHTEST_CONTRACT_CHILD") == "1" {
		return fmt.Errorf("contract suite must not recursively invoke architecture checks")
	}
	sort.Strings(a.proofs)
	var patterns []string
	seen := map[string]bool{}
	for _, proof := range a.proofs {
		pattern, _, _ := strings.Cut(proof, "#")
		if !seen[pattern] {
			patterns = append(patterns, pattern)
			seen[pattern] = true
		}
	}
	args := append([]string{"test", "-count=1", "-json"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = a.root
	cmd.Env = append(os.Environ(), "GORAZANA_ARCHTEST_CONTRACT_CHILD=1")
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("architecture contract proof failed: %w\n%s", err, raw)
	}
	passed := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		var item struct{ Action, Package, Test string }
		if json.Unmarshal([]byte(line), &item) == nil && item.Action == "pass" && item.Test != "" {
			passed[item.Package]++
			passed[item.Package+"#"+item.Test]++
		}
	}
	for _, proof := range a.proofs {
		pattern, test, _ := strings.Cut(proof, "#")
		pkg := a.modulePath + "/" + strings.TrimPrefix(pattern, "./")
		if test != "" {
			pkg += "#" + test
		}
		if passed[pkg] == 0 {
			return fmt.Errorf("contract proof %s did not execute the required passing test", proof)
		}
	}
	return nil
}

func (a *audit) exempt(item finding) bool {
	for _, e := range a.allow {
		if e.Rules != [2]string{} {
			// R31 permits an exact, multi-rule import exception, not a whole
			// file or signature exception. Keep the diagnostic text exact.
			if item.Path != e.Path || item.Symbol != "imports" {
				continue
			}
			switch item.Rule {
			case "A-1":
				if item.Detail == "layer direction forbids import "+e.Import {
					return true
				}
			case "A-3":
				if item.Detail == "port dependency is outside L0: "+e.Import {
					return true
				}
			}
			continue
		}
		if e.Rule != item.Rule {
			continue
		}
		matches, _ := path.Match(e.Path, item.Path)
		if !matches && strings.HasSuffix(e.Path, "/**") {
			matches = strings.HasPrefix(item.Path, strings.TrimSuffix(e.Path, "**"))
		}
		if matches && (e.Symbol == "" || e.Symbol == item.Symbol) {
			return true
		}
	}
	return false
}

func validateException(e exception) error {
	valid := validRule(e.Rule) && e.Rules == [2]string{} && e.Import == ""
	if e.Rules != [2]string{} {
		// A combined rule exception must be the exact R31 A-1/A-3 import
		// shape; a wildcard path, other rule, or declaration is not allowed.
		valid = e.Rule == "" && e.Rules == [2]string{"A-1", "A-3"} &&
			e.Symbol == "imports" && strings.TrimSpace(e.Import) != "" &&
			!strings.ContainsAny(e.Path, "*?[") && !strings.ContainsAny(e.Import, "*?[")
	}
	if !valid || e.Path == "" || strings.TrimSpace(e.Reason) == "" || strings.TrimSpace(e.Owner) == "" || strings.TrimSpace(e.RemovalStep) == "" {
		return fmt.Errorf("exception %s %s requires a known rule, path, reason, owner and removal step", e.Rule, e.Path)
	}
	if filepath.IsAbs(e.Path) || strings.Contains(e.Path, "..") {
		return fmt.Errorf("exception path must be module-relative: %s", e.Path)
	}
	if _, err := path.Match(e.Path, "test"); err != nil {
		return fmt.Errorf("exception path: %w", err)
	}
	if e.Rule == "E-5" && !strings.HasPrefix(e.Upstream, "https://") {
		return fmt.Errorf("shim exception %s needs an upstream issue URL", e.Path)
	}
	return nil
}
