package upgradepkg

import (
	"embed"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/token"
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/gorazana/core/internal/corecompat"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

//go:embed rules
var ruleFiles embed.FS

type RuleSet struct {
	Release string `json:"release"`
	Rules   []Rule `json:"rules"`
}

type Rule struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Package     string `json:"package"`
	Symbol      string `json:"symbol"`
	Change      string `json:"change"`
	Replacement string `json:"replacement"`
	Guide       string `json:"guide"`
	Step        int    `json:"step"`
}

func Embedded() ([]RuleSet, error) { return Load(ruleFiles) }

// Load validates the same release envelope consumed by the architecture gate.
// Unknown transformations fail closed until this CLI implements their meaning.
func Load(files fs.FS) ([]RuleSet, error) {
	names, err := fs.Glob(files, "rules/*.json")
	if err != nil {
		return nil, err
	}
	var sets []RuleSet
	seen := map[string]bool{}
	for _, name := range names {
		raw, err := fs.ReadFile(files, name)
		if err != nil {
			return nil, err
		}
		var set RuleSet
		if err := json.Unmarshal(raw, &set); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if !stableZeroVersion(set.Release) || !strings.HasSuffix(set.Release, ".0") || path.Base(name) != set.Release+".json" {
			return nil, fmt.Errorf("%s must name its canonical v0.MINOR.0 release", name)
		}
		for _, rule := range set.Rules {
			if err := rule.validate(); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if seen[rule.ID] {
				return nil, fmt.Errorf("%s: duplicate rule ID %q", name, rule.ID)
			}
			seen[rule.ID] = true
		}
		sets = append(sets, set)
	}
	sort.Slice(sets, func(i, j int) bool { return semver.Compare(sets[i].Release, sets[j].Release) < 0 })
	return sets, nil
}

func (r Rule) validate() error {
	for _, value := range []string{r.ID, r.Kind, r.Package, r.Symbol, r.Change, r.Replacement, r.Guide} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("incomplete upgrade rule %q", r.ID)
		}
	}
	if r.Step < 1 || r.Step > 24 {
		return fmt.Errorf("rule %q has invalid step", r.ID)
	}
	switch r.Kind {
	case "remove":
		if r.Symbol == "*" {
			if module.CheckImportPath(r.Package) != nil || strings.Contains(r.Package, "...") || r.Change != "package "+r.Package+": removed" {
				return fmt.Errorf("rule %q must describe removal of one exact import path", r.ID)
			}
		} else if strings.Contains(r.Symbol, "*") || strings.HasPrefix(r.Change, "package ") && strings.HasSuffix(r.Change, ": removed") {
			return fmt.Errorf("rule %q must use symbol * for a whole-package removal", r.ID)
		}
	case "call-rewrite":
		if r.Package != "github.com/gorazana/core/http" || r.Symbol != "CorrelationID" || r.Replacement != "scope.From(ctx).Correlation" {
			return fmt.Errorf("rule %q requires an unsupported call rewrite", r.ID)
		}
	case "manual":
		if module.CheckImportPath(r.Package) != nil || strings.Contains(r.Package, "...") {
			return fmt.Errorf("rule %q must name one exact import path", r.ID)
		}
		parts := strings.Split(r.Symbol, ".")
		if len(parts) > 2 {
			return fmt.Errorf("rule %q must name an exported symbol or Type.Member", r.ID)
		}
		for _, part := range parts {
			if !token.IsIdentifier(part) || !ast.IsExported(part) {
				return fmt.Errorf("rule %q must name an exported symbol or Type.Member", r.ID)
			}
		}
		if strings.HasSuffix(strings.TrimSpace(r.Change), ": removed") {
			return fmt.Errorf("rule %q must use a removal rule for a removed API", r.ID)
		}
	default:
		return fmt.Errorf("rule %q has unsupported kind %q; update the CLI", r.ID, r.Kind)
	}
	return nil
}

func stableZeroVersion(version string) bool {
	return semver.IsValid(version) && semver.Canonical(version) == version && semver.Major(version) == "v0" && semver.Prerelease(version) == "" && semver.Build(version) == ""
}

// Select includes the current minor's rules so a previous failed build cannot
// skip unfinished changes just because go.mod already names the attempted release.
func Select(sets []RuleSet, current, target string) ([]RuleSet, error) {
	if !semver.IsValid(current) || semver.Major(current) != "v0" || !stableZeroVersion(target) || semver.Compare(target, current) < 0 {
		return nil, fmt.Errorf("--to must be a full, non-decreasing 0.x release such as v0.7.0")
	}
	// The current go.mod pin is not evidence that this CLI knows that release:
	// a failed attempt or a manual edit may already have advanced it.
	latest := corecompat.DevelopmentVersion
	var selected []RuleSet
	for _, set := range sets {
		if semver.Compare(set.Release, latest) > 0 {
			latest = set.Release
		}
		if semver.Compare(set.Release, target) <= 0 && (semver.Compare(set.Release, current) > 0 || semver.MajorMinor(set.Release) == semver.MajorMinor(current)) {
			selected = append(selected, set)
		}
	}
	if semver.Compare(semver.MajorMinor(target), semver.MajorMinor(latest)) > 0 {
		return nil, fmt.Errorf("no upgrade rules cover %s; install a CLI that includes that release", target)
	}
	sort.Slice(selected, func(i, j int) bool { return semver.Compare(selected[i].Release, selected[j].Release) < 0 })
	return selected, nil
}
