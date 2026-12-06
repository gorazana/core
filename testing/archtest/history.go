package archtest

import (
	"archive/tar"
	"encoding/json"
	"fmt"
	"go/constant"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/tools/go/packages"
)

func baseReference(root string) (string, error) {
	ref := os.Getenv("GORAZANA_ARCHTEST_BASE")
	if ref == "" {
		cmd := exec.Command("git", "merge-base", "HEAD", "origin/main")
		cmd.Dir = root
		raw, err := cmd.Output()
		if err != nil {
			return "", fmt.Errorf("API comparison needs full history or GORAZANA_ARCHTEST_BASE: %w", err)
		}
		ref = strings.TrimSpace(string(raw))
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\n\r\x00") {
		return "", fmt.Errorf("invalid API base reference")
	}
	cmd := exec.Command("git", "rev-parse", "--verify", ref+"^{commit}")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("API base %s unavailable (fetch its history): %w", ref, err)
	}
	return strings.TrimSpace(string(raw)), nil
}

func historicalSnapshots(root, ref string) (map[string]string, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", ref, "--", "testing/archtest/api")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	result := map[string]string{}
	for _, name := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.HasSuffix(name, ".txt") {
			continue
		}
		show := exec.Command("git", "show", ref+":"+name)
		show.Dir = root
		content, err := show.Output()
		if err != nil {
			return nil, err
		}
		result[strings.TrimPrefix(name, "testing/archtest/api/")] = string(content)
	}
	return result, nil
}

func historicalFile(root, ref, name string) ([]byte, bool, error) {
	if !filepath.IsLocal(name) {
		return nil, false, fmt.Errorf("historical path must be module-relative")
	}
	name = filepath.ToSlash(name)
	list := exec.Command("git", "ls-tree", "-z", ref, "--", name)
	list.Dir = root
	raw, err := list.Output()
	if err != nil {
		return nil, false, err
	}
	if len(raw) == 0 {
		return nil, false, nil
	}
	show := exec.Command("git", "show", ref+":"+name)
	show.Dir = root
	raw, err = show.Output()
	return raw, err == nil, err
}

func historicalPolicy(root, ref string) (surfacePolicy, bool, error) {
	raw, exists, err := historicalFile(root, ref, "testing/archtest/api/policy.json")
	if err != nil || !exists {
		return surfacePolicy{}, exists, err
	}
	var policy surfacePolicy
	if err := json.Unmarshal(raw, &policy); err != nil {
		return policy, true, err
	}
	return policy, true, nil
}

var fullCoreReleaseTag = regexp.MustCompile(`^v0\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
var recordedCommit = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// ADR-22 R14 makes CoreVersion release metadata. Advancing only its patch
// number within the same minor does not change the API contract. Match the
// actual typed declaration and its exact value-change diagnostic; removal,
// type changes, other constants and every other API change remain subject to
// the ordinary release and upgrade-rule checks.
func corePatchVersionChange(old, current []*packages.Package, oldPath, currentPath string) string {
	const corePath = "github.com/gorazana/core"
	if oldPath != corePath || currentPath != corePath {
		return ""
	}
	value := func(pkgs []*packages.Package) string {
		for _, pkg := range publicPackages(pkgs) {
			if pkg.PkgPath != corePath+"/module" {
				continue
			}
			version, ok := pkg.Types.Scope().Lookup("CoreVersion").(*types.Const)
			if !ok || version.Type() != types.Typ[types.UntypedString] {
				return ""
			}
			return constant.StringVal(version.Val())
		}
		return ""
	}
	before, after := value(old), value(current)
	oldVersion, newVersion := "v"+before, "v"+after
	if !fullCoreReleaseTag.MatchString(oldVersion) || !fullCoreReleaseTag.MatchString(newVersion) ||
		semver.MajorMinor(oldVersion) != semver.MajorMinor(newVersion) || semver.Compare(newVersion, oldVersion) <= 0 {
		return ""
	}
	return fmt.Sprintf("./module.CoreVersion: value changed from %q to %q", before, after)
}

func validateFreezePin(root, base string, policy surfacePolicy) error {
	if !fullCoreReleaseTag.MatchString(policy.FreezeRef) || !strings.HasSuffix(policy.FreezeRef, ".0") || !recordedCommit.MatchString(policy.FreezeSHA) {
		return fmt.Errorf("freeze requires a full v0.MINOR.0 tag and its full recorded freeze_sha")
	}
	cmd := exec.Command("git", "rev-parse", "--verify", "refs/tags/"+policy.FreezeRef+"^{commit}")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("freeze tag %s is unavailable: %w", policy.FreezeRef, err)
	}
	if strings.TrimSpace(string(raw)) != policy.FreezeSHA {
		return fmt.Errorf("freeze tag no longer resolves to recorded commit %s", policy.FreezeSHA)
	}
	cmd = exec.Command("git", "merge-base", "--is-ancestor", policy.FreezeSHA, base)
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("freeze commit is not an ancestor of comparison base %s", base)
	}
	return nil
}

func latestReleaseTag(root, base string) (string, error) {
	tags, err := reachableReleaseTags(root, base)
	if err != nil {
		return "", err
	}
	if len(tags) == 0 {
		return "", fmt.Errorf("API comparison needs the latest reachable v0.MINOR.PATCH release tag")
	}
	return tags[len(tags)-1], nil
}

func validateMigrationRelease(root, base string, policy surfacePolicy) error {
	if policy.Phase != "migration" || !fullCoreReleaseTag.MatchString(policy.Release) || !strings.HasSuffix(policy.Release, ".0") {
		return fmt.Errorf("breaking API changes require migration policy and a full v0.MINOR.0 release")
	}
	if ref := os.Getenv("GITHUB_REF"); strings.HasPrefix(ref, "refs/tags/") && strings.TrimPrefix(ref, "refs/tags/") != policy.Release {
		return fmt.Errorf("published tag %s does not match breaking release %s", strings.TrimPrefix(ref, "refs/tags/"), policy.Release)
	}
	latest, err := latestReleaseTag(root, base)
	if err != nil {
		return err
	}
	minor, err := strconv.Atoi(strings.Split(latest, ".")[1])
	if err != nil {
		return fmt.Errorf("invalid prior release minor: %w", err)
	}
	next := fmt.Sprintf("v0.%d.0", minor+1)
	if policy.Release != next {
		return fmt.Errorf("breaking API changes after %s require next minor %s, got %s", latest, next, policy.Release)
	}
	return nil
}

const upgradeRuleDirectory = "internal/upgradepkg/rules/"

func reachableReleaseTags(root, base string) ([]string, error) {
	cmd := exec.Command("git", "tag", "--merged", base, "--list", "v0.*.*")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var tags []string
	for _, ref := range strings.Fields(string(raw)) {
		if fullCoreReleaseTag.MatchString(ref) {
			tags = append(tags, ref)
		}
	}
	semver.Sort(tags)
	return tags, nil
}

func historicalUpgradeTables(root, ref string) (map[string][]upgradeRecord, error) {
	cmd := exec.Command("git", "ls-tree", "-r", "--name-only", ref, "--", upgradeRuleDirectory)
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	result := map[string][]upgradeRecord{}
	for _, name := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		release := strings.TrimSuffix(strings.TrimPrefix(name, upgradeRuleDirectory), ".json")
		content, _, err := historicalFile(root, ref, name)
		if err != nil {
			return nil, err
		}
		rules, err := readUpgradeRuleSet(content, release)
		if err != nil {
			return nil, fmt.Errorf("historical upgrade table %s at %s: %w", name, ref, err)
		}
		result[name] = rules
	}
	return result, nil
}

// Every reachable release contributes history, even if a later accepted tree
// accidentally removed an older table. The first published table is retained;
// future, still-unpublished tables remain editable on a release branch.
func publishedUpgradeHistory(root, base string) (map[string][]upgradeRecord, []upgradeRecord, error) {
	tags, err := reachableReleaseTags(root, base)
	if err != nil {
		return nil, nil, err
	}
	published := map[string][]upgradeRecord{}
	var records []upgradeRecord
	for _, ref := range tags {
		tables, err := historicalUpgradeTables(root, ref)
		if err != nil {
			return nil, nil, err
		}
		for name, rules := range tables {
			release := strings.TrimSuffix(strings.TrimPrefix(name, upgradeRuleDirectory), ".json")
			if semver.Compare(release, ref) > 0 {
				continue
			}
			if _, exists := published[name]; !exists {
				published[name] = rules
			}
			records = append(records, rules...)
		}
	}
	return published, records, nil
}

// releaseTagOnOtherCommit distinguishes an earlier publication from the tag
// whose candidate commit is being verified. Annotated tags are peeled to commits.
func releaseTagOnOtherCommit(root, release string) (bool, error) {
	cmd := exec.Command("git", "tag", "--list", release)
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil || len(strings.TrimSpace(string(raw))) == 0 {
		return false, err
	}
	cmd = exec.Command("git", "rev-parse", "--verify", "refs/tags/"+release+"^{commit}")
	cmd.Dir = root
	tagged, err := cmd.Output()
	if err != nil {
		return false, err
	}
	cmd = exec.Command("git", "rev-parse", "--verify", "HEAD^{commit}")
	cmd.Dir = root
	head, err := cmd.Output()
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(tagged)) != strings.TrimSpace(string(head)), nil
}

func (a *audit) preservePublishedUpgradeTables(base string) error {
	published, _, err := publishedUpgradeHistory(a.root, base)
	if err != nil {
		return err
	}
	var names []string
	for name := range published {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		release := strings.TrimSuffix(strings.TrimPrefix(name, upgradeRuleDirectory), ".json")
		raw, err := os.ReadFile(filepath.Join(a.root, filepath.FromSlash(name)))
		if err != nil {
			a.report("G-2", name, release, "published upgrade table must remain available")
			continue
		}
		rules, err := readUpgradeRuleSet(raw, release)
		if err != nil || !slices.Equal(rules, published[name]) {
			a.report("G-2", name, release, "published upgrade records and their order cannot change")
		}
	}
	return nil
}

func loadHistorical(root, ref string) ([]*packages.Package, string, error) {
	dir, err := os.MkdirTemp("", "gorazana-archtest-api-")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(dir)
	cmd := exec.Command("git", "archive", "--format=tar", ref)
	cmd.Dir = root
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, "", err
	}
	if err = cmd.Start(); err != nil {
		return nil, "", err
	}
	extractErr := extractArchive(stdout, dir)
	waitErr := cmd.Wait()
	if extractErr != nil {
		return nil, "", extractErr
	}
	if waitErr != nil {
		return nil, "", waitErr
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.LoadTypes | packages.NeedModule, Dir: dir, Env: append(os.Environ(), "GOWORK=off")}, "./...")
	if err != nil {
		return nil, "", err
	}
	module := ""
	for _, p := range pkgs {
		for _, e := range p.Errors {
			return nil, "", fmt.Errorf("historical API %s: %s", ref, e)
		}
		if p.Module != nil && p.Module.Dir == dir {
			module = p.Module.Path
		}
	}
	if module == "" {
		return nil, "", fmt.Errorf("historical module path unavailable")
	}
	return pkgs, module, nil
}

func extractArchive(reader io.Reader, dir string) (result error) {
	defer func() {
		// A tar EOF can precede Git's final record padding. Consume the whole
		// pipe, even after a rejected entry, so Git can exit before cmd.Wait.
		_, err := io.Copy(io.Discard, reader)
		if result == nil && err != nil {
			result = fmt.Errorf("drain historical archive: %w", err)
		}
	}()
	tarReader := tar.NewReader(reader)
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.FromSlash(header.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe archive path %s", header.Name)
		}
		filename := filepath.Join(dir, name)
		switch header.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(filename, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if err = os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
				return err
			}
			file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_EXCL, os.FileMode(header.Mode)&0777)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(file, tarReader)
			closeErr := file.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		case tar.TypeSymlink:
			// Archives may contain fixture links; only links that remain within this
			// extracted revision are accepted, never arbitrary host paths.
			target := filepath.Clean(filepath.Join(filepath.Dir(name), filepath.FromSlash(header.Linkname)))
			if !filepath.IsLocal(target) {
				return fmt.Errorf("unsafe archive link %s", header.Name)
			}
			if err = os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
				return err
			}
			if err = os.Symlink(header.Linkname, filename); err != nil {
				return err
			}
		}
	}
}

// API changes still come from the PR base. Only the existence of the changed
// declaration is release-relative. This also handles releases predating saved
// snapshots: their actual public types remain the authority, as for G-2's diff.
func releasedAPIChanges(changes []string, before, published []*packages.Package, beforePath, publishedPath string) []string {
	previous := map[string]*types.Package{}
	for _, pkg := range publicPackages(published) {
		previous[strings.TrimPrefix(pkg.PkgPath, publishedPath)] = pkg.Types
	}
	base := publicPackages(before)
	sort.Slice(base, func(i, j int) bool { return len(base[i].PkgPath) > len(base[j].PkgPath) })
	var result []string
	for _, change := range changes {
		if releasedAPIDeclaration(change, base, previous, beforePath) {
			result = append(result, change)
		}
	}
	return result
}

func releasedAPIDeclaration(change string, before []*packages.Package, published map[string]*types.Package, modulePath string) bool {
	subject, detail, known := strings.Cut(change, ": ")
	if !known {
		return true // An unrecognized diagnostic cannot establish an exemption.
	}
	if path, removed := strings.CutPrefix(subject, "package "); removed {
		if path != modulePath && !strings.HasPrefix(path, modulePath+"/") {
			return true
		}
		return published[strings.TrimPrefix(path, modulePath)] != nil
	}
	for _, pkg := range before {
		relative := strings.TrimPrefix(pkg.PkgPath, modulePath)
		prefix := "." + relative + "."
		if relative == "" {
			prefix = ""
		}
		name, matched := strings.CutPrefix(subject, pkg.PkgPath+".")
		if !matched {
			name, matched = strings.CutPrefix(subject, prefix)
		}
		if !matched {
			continue
		}
		parts, valid := apiChangeParts(name)
		if !valid {
			continue
		}
		// A new method on a published interface breaks existing implementers,
		// even though that method itself did not exist at the release. Its parent
		// interface is the changed declaration in that case.
		if strings.HasPrefix(detail, "added") && len(parts) > 1 {
			parts = parts[:len(parts)-1]
		}
		return publishedAPIPart(published[relative], parts)
	}
	return true
}

func apiChangeParts(name string) ([]string, bool) {
	var plain strings.Builder
	depth := 0
	// apidiff adds a comma suffix for a particular value/pointer method set;
	// commas inside generic receiver arguments are part of the type instead.
parse:
	for _, char := range name {
		switch char {
		case ',':
			if depth == 0 {
				break parse
			}
		case '[':
			depth++
		case ']':
			depth--
			if depth < 0 {
				return nil, false
			}
		case '(', ')', '*':
		default:
			if depth == 0 {
				plain.WriteRune(char)
			}
		}
	}
	parts := strings.Split(plain.String(), ".")
	for _, part := range parts {
		if !token.IsIdentifier(part) {
			return nil, false
		}
	}
	return parts, depth == 0
}

func publishedAPIPart(pkg *types.Package, parts []string) bool {
	if pkg == nil {
		return false
	}
	// Private named types count only when reachable through the published API.
	var object types.Object
	for _, candidate := range apiObjects(pkg) {
		if candidate.Name() == parts[0] {
			object = candidate
			break
		}
	}
	for _, part := range parts[1:] {
		if object == nil {
			return false
		}
		object, _, _ = types.LookupFieldOrMethod(object.Type(), true, pkg, part)
	}
	return object != nil
}
