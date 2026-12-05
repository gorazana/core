// Package archtest checks the architecture of core and its companion packages.
// Layer: testing
package archtest

import (
	"fmt"
	"go/ast"
	"golang.org/x/tools/go/packages"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Core checks the core repository against its architecture rules and committed
// baselines. Known violations remain visible; new violations fail the test.
func Core(t *testing.T) { t.Helper(); check(t, Options{Key: "core"}, true) }

// Package checks a companion's boundaries, owned registrations and manifest.
// Production imports may not use core implementation or testing packages.
func Package(t *testing.T, opts Options) {
	t.Helper()
	if opts.Key == "" {
		t.Fatal("archtest.Options.Key is required")
	}
	check(t, opts, false)
}

func check(t *testing.T, opts Options, core bool) {
	t.Helper()
	a, err := loadAudit(opts, core)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.inspect(); err != nil {
		t.Fatal(err)
	}
	dir := opts.BaselineDir
	if dir == "" {
		dir = "testing/archtest/baseline"
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(a.root, dir)
	}
	baseline, err := readBaselines(dir)
	if err != nil {
		t.Fatal(err)
	}
	active := a.activeFindings()
	newFindings := unbaselined(active, baseline)
	if !core {
		newFindings = append(newFindings, stalePackageTableBaselines(active, baseline)...)
	}
	counts := map[string]int{}
	warnings := map[string]int{}
	for _, item := range active {
		counts[item.Rule]++
		if item.Rule == "A-5" {
			t.Logf("architecture active A-5 pair: %s", item.Detail)
		}
		if item.Warning {
			warnings[item.Rule]++
		}
	}
	for _, rule := range ruleIDs() {
		if core == strings.HasPrefix(rule, "P-") {
			continue
		}
		t.Logf("architecture %s: %d finding(s), %d advisory", rule, counts[rule], warnings[rule])
	}
	for _, item := range newFindings {
		message := fmt.Sprintf("%s %s:%d [%s] %s", item.Rule, item.Path, item.Line, item.Symbol, item.Detail)
		if item.Warning {
			t.Logf("WARNING %s", message)
		} else {
			t.Error(message)
		}
	}
	if err = a.runProofs(); err != nil {
		t.Error(err)
	}
	t.Logf("architecture: %d findings, %d baseline records, %d new records (including advisory)", len(active), len(baseline), len(newFindings))
}

func (a *audit) inspect() error {
	if !a.core {
		a.checkPackage()
		return nil
	}
	a.checkLayers()
	a.checkNames()
	a.checkPorts()
	a.checkMechanisms()
	a.checkGoravel()
	a.checkFolders()
	a.checkSafety()
	return a.checkSurface()
}

func (a *audit) activeFindings() []finding {
	var active []finding
	for _, item := range a.findings {
		if !a.exempt(item) {
			active = append(active, item)
		}
	}
	// Apply path-specific exceptions before selecting a representative import,
	// so an exempted occurrence cannot hide an unexempted import on the pair.
	active = uniqueCyclePairs(active)
	sort.SliceStable(active, func(i, j int) bool { return identity(active[i]) < identity(active[j]) })
	return active
}

// Options identifies the package to check. Dir defaults to the current module
// root. BaselineDir defaults to testing/archtest/baseline in that module.
type Options struct {
	Key         string
	Dir         string
	BaselineDir string
}

type finding struct {
	Rule    string `json:"rule"`
	Path    string    `json:"path"`
	Symbol  string    `json:"symbol,omitempty"`
	Detail  string `json:"detail"`
	Line    int    `json:"line,omitempty"`
	Warning bool   `json:"warning,omitempty"`
}

type sourceFile struct {
	path       string
	ast        *ast.File
	pkg        *packages.Package
	production bool
	text       []byte
}

type audit struct {
	root         string
	modulePath   string
	core         bool
	opts         Options
	packages     []*packages.Package
	files        []*sourceFile
	allFiles     []string
	findings     []finding
	layers       layerPolicy
	allow        []exception
	goravel      []*packages.Package
	proofs       []string
	trackedFiles map[string]bool
}

type layerPolicy struct {
	Packages map[string]int      `json:"packages" yaml:"packages"`
	Peers    map[string][]string `json:"peers" yaml:"peers"`
	TopLevel []string            `json:"top_level" yaml:"top_level"`
}

type exception struct {
	Rule        string    `json:"rule,omitempty" yaml:"rule,omitempty"`
	Rules       [2]string `json:"rules,omitempty" yaml:"rules,omitempty"`
	Import      string    `json:"import,omitempty" yaml:"import,omitempty"`
	Path        string    `json:"path" yaml:"path"`
	Symbol      string    `json:"symbol,omitempty" yaml:"symbol,omitempty"`
	Reason      string    `json:"reason" yaml:"reason"`
	Owner       string    `json:"owner" yaml:"owner"`
	RemovalStep string    `json:"removal_step" yaml:"removal_step"`
	Upstream    string    `json:"upstream,omitempty" yaml:"upstream,omitempty"`
}
