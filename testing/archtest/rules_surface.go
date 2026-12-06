package archtest

import (
	"encoding/json"
	"fmt"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/mod/module"
)

type surfacePolicy struct {
	Phase        string         `json:"phase"`
	Release      string         `json:"release,omitempty"`
	FreezeRef    string         `json:"freeze_ref"`
	FreezeSHA    string         `json:"freeze_sha,omitempty"`
	Budgets      map[string]int `json:"budgets"`
	UpgradeRules string         `json:"upgrade_rules"`
}

func (a *audit) checkSurface() error {
	api := snapshotTypes(a)
	if err := a.compareSnapshotFiles("G-1", "testing/archtest/api", api); err != nil {
		return err
	}
	if err := a.compareSnapshotFiles("G-4", "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(a.root, "testing/archtest/api/policy.json"))
	if err != nil {
		return err
	}
	var policy surfacePolicy
	if err = json.Unmarshal(raw, &policy); err != nil {
		return err
	}
	if policy.Phase != "migration" && policy.Phase != "frozen" {
		return fmt.Errorf("unknown API policy phase %q", policy.Phase)
	}
	base, err := baseReference(a.root)
	if err != nil {
		return err
	}
	policy, freezeValid, err := a.enforceSurfacePolicy(base, policy)
	if err != nil {
		return err
	}
	if err := a.preservePublishedUpgradeTables(base); err != nil {
		return err
	}
	old, err := historicalSnapshots(a.root, base)
	if err != nil {
		return err
	}
	if snapshotsChanged(old, api) {
		before, beforePath, err := loadHistorical(a.root, base)
		if err != nil {
			return err
		}
		changes := incompatibleAPI(before, a.packages, beforePath, a.modulePath)
		if len(changes) > 0 {
			latest, releaseErr := latestReleaseTag(a.root, base)
			if releaseErr == nil {
				published, publishedPath, err := loadHistorical(a.root, latest)
				if err != nil {
					return err
				}
				changes = releasedAPIChanges(changes, before, published, beforePath, publishedPath)
			}
			if releaseErr != nil {
				a.report("G-2", "testing/archtest/api/policy.json", "release", releaseErr.Error())
			} else if len(changes) == 0 {
				// Only declarations introduced by this unreleased cohort changed.
			} else if err := validateMigrationRelease(a.root, base, policy); err != nil {
				a.report("G-2", "testing/archtest/api/policy.json", "release", err.Error())
			} else {
				for _, change := range changes {
					if !a.hasUpgradeRecord(policy, change) {
						a.report("G-2", "testing/archtest/api", base, "breaking release lacks a new release-bound upgrade rule and Breaking changelog entry: "+change)
					}
				}
			}
		}
	}
	if policy.Phase == "frozen" && freezeValid {
		latest, err := latestReleaseTag(a.root, base)
		if err != nil {
			return err
		}
		before, beforePath, err := loadHistorical(a.root, latest)
		if err != nil {
			return err
		}
		_, previousMajor, previousOK := module.SplitPathVersion(beforePath)
		_, currentMajor, currentOK := module.SplitPathVersion(a.modulePath)
		if !previousOK || !currentOK {
			return fmt.Errorf("invalid module path for major-version comparison")
		}
		if previousMajor == currentMajor {
			for _, change := range incompatibleAPI(before, a.packages, beforePath, a.modulePath) {
				a.report("G-3", "testing/archtest/api", latest, "frozen surface changes without module major: "+change)
			}
		}
	}
	if policy.Phase == "frozen" {
		for layer, count := range apiCounts(a) {
			limit, ok := policy.Budgets[layer]
			if !ok || count > limit {
				a.report("G-5", "testing/archtest/api/policy.json", layer, fmt.Sprintf("%d exported identifiers exceeds budget %d", count, limit))
			}
		}
	}
	return nil
}

func (a *audit) enforceSurfacePolicy(base string, current surfacePolicy) (surfacePolicy, bool, error) {
	previous, exists, err := historicalPolicy(a.root, base)
	if err != nil {
		return current, false, err
	}
	// Historical policies predate the owner's repeated 0.x cutovers. They are
	// interpreted only when reading accepted history, never as current modes.
	if !exists || previous.Phase == "additive" || previous.Phase == "phase-f" {
		previous.Phase = "migration"
	}
	if previous.Phase != "migration" && previous.Phase != "frozen" {
		return current, false, fmt.Errorf("unknown historical API policy phase %q", previous.Phase)
	}
	if previous.Phase == "frozen" && current.Phase != "frozen" {
		a.report("G-3", "testing/archtest/api/policy.json", "phase", "the accepted frozen API policy cannot return to migration")
	}
	if current.Phase == "frozen" {
		if err := validateFreezePin(a.root, base, current); err != nil {
			a.report("G-3", "testing/archtest/api/policy.json", "freeze", err.Error())
		}
	}
	if previous.Phase == "frozen" {
		if current.FreezeRef != previous.FreezeRef || current.FreezeSHA != previous.FreezeSHA {
			a.report("G-3", "testing/archtest/api/policy.json", "freeze", "frozen tag and recorded commit cannot be changed")
		}
		if !maps.Equal(current.Budgets, previous.Budgets) {
			a.report("G-5", "testing/archtest/api/policy.json", "budgets", "frozen layer budgets cannot be changed")
		}
		// Always enforce the accepted policy, even when HEAD attempts to weaken it.
		current = previous
	}
	freezeValid := current.Phase == "frozen" && validateFreezePin(a.root, base, current) == nil
	if current.Phase == "frozen" && !freezeValid && previous.Phase == "frozen" {
		a.report("G-3", "testing/archtest/api/policy.json", "freeze", "accepted freeze tag is unavailable or no longer matches its recorded commit")
	}
	return current, freezeValid, nil
}

func snapshotsChanged(old, current map[string]string) bool {
	// Releases before guardrails have no saved snapshot. Their actual types still
	// form the accepted API, so a first snapshot cannot bypass semantic comparison.
	if len(old) == 0 {
		return true
	}
	for name, content := range old {
		if current[name] != content {
			return true
		}
	}
	return false
}

func (a *audit) compareSnapshotFiles(rule, dir string, current map[string]string) error {
	var names []string
	for name := range current {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		rel := dir + "/" + name
		raw, err := os.ReadFile(filepath.Join(a.root, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			a.report(rule, rel, "snapshot", "snapshot missing")
			continue
		}
		if err != nil {
			return err
		}
		if string(raw) != current[name] {
			a.report(rule, rel, "snapshot", "snapshot differs from generated declarations or names")
		}
	}
	root := filepath.Join(a.root, filepath.FromSlash(dir))
	return filepath.WalkDir(root, func(name string, entry os.DirEntry, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(name, ".txt") {
			return nil
		}
		rel, _ := filepath.Rel(root, name)
		rel = filepath.ToSlash(rel)
		if _, ok := current[rel]; !ok {
			a.report(rule, dir+"/"+rel, "snapshot", "snapshot has no current package or protocol inventory")
		}
		return nil
	})
}

func (a *audit) hasUpgradeRecord(policy surfacePolicy, change string) bool {
	filename := "internal/upgradepkg/rules/" + policy.Release + ".json"
	if !fullCoreReleaseTag.MatchString(policy.Release) || !strings.HasSuffix(policy.Release, ".0") || policy.UpgradeRules != filename {
		return false
	}
	if published, err := releaseTagOnOtherCommit(a.root, policy.Release); err != nil || published {
		return false
	}
	raw, err := os.ReadFile(filepath.Join(a.root, filename))
	if err != nil {
		return false
	}
	rules, err := readUpgradeRuleSet(raw, policy.Release)
	if err != nil {
		return false
	}
	base, err := baseReference(a.root)
	if err != nil {
		return false
	}
	_, oldRules, err := publishedUpgradeHistory(a.root, base)
	if err != nil {
		return false
	}
	latest, err := latestReleaseTag(a.root, base)
	if err != nil {
		return false
	}
	changelog, err := os.ReadFile(filepath.Join(a.root, "CHANGELOG.md"))
	if err != nil {
		return false
	}
	oldLog, _, err := historicalFile(a.root, latest, "CHANGELOG.md")
	if err != nil || !newBreakingLine(string(oldLog), string(changelog), change) {
		return false
	}
	oldIDs, oldMeaning := map[string]bool{}, map[string]bool{}
	for _, rule := range oldRules {
		oldIDs[rule.ID] = true
		oldMeaning[rule.meaning()] = true
	}
	for _, rule := range rules {
		if rule.Change == change && !oldIDs[rule.ID] && !oldMeaning[rule.meaning()] {
			return true
		}
	}
	return false
}

// Each breaking minor has its own table, shared with the upgrade-package CLI.
type upgradeRuleSet struct {
	Release string          `json:"release"`
	Rules   []upgradeRecord `json:"rules"`
}

func readUpgradeRuleSet(raw []byte, release string) ([]upgradeRecord, error) {
	var set upgradeRuleSet
	if err := json.Unmarshal(raw, &set); err != nil {
		return nil, err
	}
	if !fullCoreReleaseTag.MatchString(release) || !strings.HasSuffix(release, ".0") || set.Release != release {
		return nil, fmt.Errorf("upgrade table must name its v0.MINOR.0 release")
	}
	seen := map[string]bool{}
	for _, rule := range set.Rules {
		if !rule.valid() || seen[rule.ID] {
			return nil, fmt.Errorf("upgrade table has an incomplete or duplicate rule")
		}
		seen[rule.ID] = true
	}
	return set.Rules, nil
}

// Go API breaks require a new exact record in the release's upgrade table.
// Step is the numeric migration-plan step, 1..24; package-wide rules use symbol
// "*". Change carries the exact semantic API-diff message, without paraphrase.
type upgradeRecord struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Package     string `json:"package"`
	Symbol      string `json:"symbol"`
	Change      string `json:"change"`
	Replacement string `json:"replacement"`
	Guide       string `json:"guide"`
	Step        int    `json:"step"`
}

func (r upgradeRecord) valid() bool {
	// A package-removal diff requires an executable rule for that exact import.
	if r.Symbol == "*" || strings.HasPrefix(r.Change, "package ") && strings.HasSuffix(r.Change, ": removed") {
		if r.Kind != "remove" || r.Symbol != "*" || r.Change != "package "+r.Package+": removed" || module.CheckImportPath(r.Package) != nil || strings.Contains(r.Package, "...") {
			return false
		}
	}
	if r.Step < 1 || r.Step > 24 {
		return false
	}
	for _, value := range []string{r.ID, r.Kind, r.Package, r.Symbol, r.Change, r.Replacement, r.Guide} {
		if strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

func (r upgradeRecord) meaning() string { r.ID = ""; raw, _ := json.Marshal(r); return string(raw) }

func newBreakingLine(old, current, change string) bool {
	counts := map[string]int{}
	for _, line := range breakingLines(old) {
		counts[line]++
	}
	for _, line := range breakingLines(current) {
		if counts[line] > 0 {
			counts[line]--
			continue
		}
		if change != "" && strings.Contains(line, change) {
			return true
		}
	}
	return false
}

func breakingLines(text string) []string {
	var result []string
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	section, fence := 0, ""
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		left := strings.TrimLeft(line, " ")
		if len(line)-len(left) > 3 {
			continue
		}
		if strings.HasPrefix(left, "```") || strings.HasPrefix(left, "~~~") {
			length := 0
			for length < len(left) && left[length] == left[0] {
				length++
			}
			marker := left[:length]
			if fence == "" {
				fence = marker
			} else if marker[0] == fence[0] && len(marker) >= len(fence) && strings.TrimSpace(left[length:]) == "" {
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		level, title := breakingHeading(left)
		if level == 0 && strings.TrimSpace(left) != "" && i+1 < len(lines) {
			underline := strings.TrimSpace(lines[i+1])
			if underline != "" && strings.Trim(underline, "=") == "" {
				level, title = 1, strings.TrimSpace(left)
				i++
			}
			if underline != "" && strings.Trim(underline, "-") == "" {
				level, title = 2, strings.TrimSpace(left)
				i++
			}
		}
		if level > 0 {
			if section > 0 && level <= section {
				section = 0
			}
			if strings.EqualFold(title, "Breaking") || strings.EqualFold(title, "Breaking changes") {
				section = level
			}
			continue
		}
		if section > 0 && strings.TrimSpace(line) != "" {
			result = append(result, strings.TrimSpace(line))
		}
	}
	return result
}

func breakingHeading(line string) (int, string) {
	level := 0
	for level < len(line) && line[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level < len(line) && line[level] != ' ' && line[level] != '\t' {
		return 0, ""
	}
	title := strings.TrimSpace(line[level:])
	end := len(title)
	for end > 0 && title[end-1] == '#' {
		end--
	}
	if end < len(title) && end > 0 && (title[end-1] == ' ' || title[end-1] == '\t') {
		title = strings.TrimSpace(title[:end])
	}
	return level, title
}

func apiCounts(a *audit) map[string]int {
	counts := map[string]int{}
	for _, p := range publicPackages(a.packages) {
		layer := fmt.Sprintf("L%d", a.layer(p.PkgPath))
		members := map[types.Object]bool{}
		seen := map[types.Type]bool{}
		var visit func(types.Type)
		add := func(obj types.Object) {
			if obj.Exported() && obj.Pkg() == p.Types {
				members[obj] = true
			}
		}
		visit = func(typ types.Type) {
			if typ == nil || seen[typ] {
				return
			}
			seen[typ] = true
			switch x := typ.(type) {
			case *types.Alias:
				visit(x.Rhs())
			case *types.Named:
				if x.Obj().Pkg() != p.Types {
					return
				}
				x = x.Origin()
				visit(x.Underlying())
				for i := 0; i < x.NumMethods(); i++ {
					m := x.Method(i)
					if m.Exported() {
						add(m)
						visit(m.Type())
					}
				}
			case *types.Struct:
				for i := 0; i < x.NumFields(); i++ {
					f := x.Field(i)
					if f.Exported() || f.Embedded() {
						add(f)
						visit(f.Type())
					}
				}
			case *types.Interface:
				x.Complete()
				for i := 0; i < x.NumMethods(); i++ {
					m := x.Method(i)
					if m.Exported() {
						add(m)
						visit(m.Type())
					}
				}
			case *types.Signature:
				visit(x.Params())
				visit(x.Results())
				for i := 0; i < x.TypeParams().Len(); i++ {
					visit(x.TypeParams().At(i).Constraint())
				}
			case *types.Tuple:
				if x != nil {
					for i := 0; i < x.Len(); i++ {
						visit(x.At(i).Type())
					}
				}
			case *types.Pointer:
				visit(x.Elem())
			case *types.Slice:
				visit(x.Elem())
			case *types.Array:
				visit(x.Elem())
			case *types.Chan:
				visit(x.Elem())
			case *types.Map:
				visit(x.Key())
				visit(x.Elem())
			case *types.TypeParam:
				visit(x.Constraint())
			case *types.Union:
				for i := 0; i < x.Len(); i++ {
					visit(x.Term(i).Type())
				}
			}
		}
		for _, obj := range apiObjects(p.Types) {
			add(obj)
			visit(obj.Type())
		}
		counts[layer] += len(members)
	}
	return counts
}

func writeSnapshots(root, dir string, values map[string]string) error {
	for name, text := range values {
		filename := filepath.Join(root, dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(filename, []byte(text), 0644); err != nil {
			return err
		}
	}
	return nil
}
