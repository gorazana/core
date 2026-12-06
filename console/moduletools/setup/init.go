// Package setup turns a fresh clone of the starter into a named product:
// Go module path, product name, slug and the word for a tenant.
package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Options names the product. Every field is required.
type Options struct {
	Name              string // product name shown to people, e.g. "HotelHub"
	Module            string // Go module path, e.g. "github.com/acme/hotelhub"
	Slug              string // lowercase identifier, e.g. "hotelhub"
	TenantLabel       string // e.g. "Hotel"
	TenantLabelPlural string // e.g. "Hotels"
}

// Report lists what Init changed, relative to the root.
type Report struct {
	OldModule string
	Changed   []string
}

var (
	modulePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._~-]*(/[a-z0-9._~-]+)*$`)
	slugPattern   = regexp.MustCompile(`^[a-z][a-z0-9-]{1,40}$`)
	labelPattern  = regexp.MustCompile(`^[\p{L}][\p{L} '’-]{0,39}$`)
	goModLine     = regexp.MustCompile(`(?m)^module\s+(\S+)\s*$`)
)

// ErrDirtyTree is returned when the working tree has uncommitted changes, so
// every rewrite can be reviewed and reverted with Git.
var ErrDirtyTree = errors.New("starter:init needs a clean Git working tree; commit or stash first")

// Validate checks every option before anything is written.
func (o Options) Validate() error {
	switch {
	case strings.TrimSpace(o.Name) == "" || strings.ContainsAny(o.Name, "\"\\\n\r`") || len(o.Name) > 60:
		return errors.New("--name is required: up to 60 characters, no quotes or backslashes")
	case !modulePattern.MatchString(o.Module):
		return errors.New("--module must be a Go module path such as github.com/acme/product")
	case !slugPattern.MatchString(o.Slug):
		return errors.New("--slug must be 2–41 lowercase letters, digits or hyphens, starting with a letter")
	case !labelPattern.MatchString(o.TenantLabel) || !labelPattern.MatchString(o.TenantLabelPlural):
		return errors.New("--tenant-label and --tenant-label-plural must be words, e.g. Hotel and Hotels")
	}
	return nil
}

// Init rewrites the clone at root. It refuses a dirty Git tree and is
// idempotent: running it again with the same options changes nothing.
func Init(root string, o Options) (Report, error) { return initTree(root, o, true) }

// Plan reports what Init would change without writing anything. It applies
// the same validation and clean-tree check.
func Plan(root string, o Options) (Report, error) { return initTree(root, o, false) }

// CurrentModule returns the module path in root's go.mod.
func CurrentModule(root string) (string, error) {
	goMod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", err
	}
	match := goModLine.FindSubmatch(goMod)
	if match == nil {
		return "", errors.New("go.mod has no module line")
	}
	return string(match[1]), nil
}

func initTree(root string, o Options, write bool) (Report, error) {
	var report Report
	if err := o.Validate(); err != nil {
		return report, err
	}
	if err := cleanTree(root); err != nil {
		return report, err
	}
	old, err := CurrentModule(root)
	if err != nil {
		return report, err
	}
	report.OldModule = old
	lock, err := loadInitModuleLock(root)
	if err != nil {
		return report, fmt.Errorf("%s: %w", initModuleLockFilename, err)
	}
	files, err := trackedFiles(root)
	if err != nil {
		return report, err
	}
	var changes []*plannedRewrite
	for _, rel := range files {
		if rel == initModuleLockFilename {
			continue // Its validated metadata is updated after source rewrites are planned.
		}
		change, err := planRewrite(root, rel, report.OldModule, o)
		if err != nil {
			return report, fmt.Errorf("%s: %w", rel, err)
		}
		if change != nil {
			changes = append(changes, change)
		}
	}
	if lock != nil {
		change, err := lock.planRename(o.Module, changes, starterSource(root, lock.document.Source))
		if err != nil {
			return report, fmt.Errorf("%s: %w", initModuleLockFilename, err)
		}
		if change != nil {
			changes = append(changes, change)
		}
	}
	// All rewrites and lock validation finish before the first write. The lock
	// is applied last, after the source bytes represented by its updated hashes.
	for _, change := range changes {
		if write {
			if err := writeFileRetry(filepath.Join(root, filepath.FromSlash(change.relative)), change.content, change.mode); err != nil {
				return report, fmt.Errorf("%s: %w", change.relative, err)
			}
		}
		report.Changed = append(report.Changed, change.relative)
	}
	return report, nil
}

// SyncModules regenerates tsconfig paths and tygo packages from go.mod.
func SyncModules(root string) error {
	cmd := exec.Command("npm", "run", "--silent", "modules:sync")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("npm run modules:sync: %w: %s", err, out)
	}
	return nil
}

// NextSteps are the manual follow-ups printed after a successful run.
func NextSteps() []string {
	return []string{
		"Review the changes with git diff, then commit them.",
		"Set your brand: edit core/resources/brand/styles/source/tokens.source.json, then npm --prefix core/resources/brand/styles run build.",
		"Regenerate the placeholder identity in your colours (python3 core/resources/brand/styles/scripts/generate-identity.py core/resources/brand/identity) or add your own files with the same names.",
		"Replace role icons in core/resources/brand/icons with artwork that fits your business (keep the file names).",
		"In .env (created before starter:init with key:generate), set APP_URL, TENANT_LANDLORD_DOMAINS, the mail sender and the seed administrator (AUTH_SEED_*).",
		"Run npm ci, npm run types (needs tygo: go install github.com/gzuidhof/tygo@v0.2.21) and npm run build, then go run . artisan migrate, go run . artisan modules:apply, go run . artisan db:seed and go run . artisan tenant:migrate --all.",
	}
}

func cleanTree(root string) error {
	cmd := exec.Command("git", "status", "--porcelain", "--untracked-files=all", "--ignore-submodules=none")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("starter:init must run inside a Git checkout: %w", err)
	}
	if len(bytes.TrimSpace(out)) != 0 {
		return ErrDirtyTree
	}
	return nil
}

func trackedFiles(root string) ([]string, error) {
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		// The plan documents are history; never rewrite them.
		if f == "" || strings.HasPrefix(f, "docs/starter/") || strings.HasPrefix(f, "node_modules/") {
			continue
		}
		files = append(files, filepath.ToSlash(f))
	}
	return files, nil
}

var textExtensions = map[string]bool{".go": true, ".md": true, ".yaml": true, ".yml": true, ".tmpl": true, ".json": true, ".webmanifest": true, ".example": true, ".mod": true}

type plannedRewrite struct {
	relative          string
	original, content []byte
	mode              os.FileMode
}

func planRewrite(root, rel string, oldModule string, o Options) (*plannedRewrite, error) {
	ext := filepath.Ext(rel)
	if !textExtensions[ext] && filepath.Base(rel) != ".env.example" {
		return nil, nil
	}
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return nil, nil
	}
	original, err := os.ReadFile(full)
	if err != nil {
		return nil, err
	}
	s := string(original)
	switch {
	case rel == "go.mod":
		s = goModLine.ReplaceAllString(s, "module "+o.Module)
	case strings.HasSuffix(rel, "/go.mod"):
		// A nested module (catalogue/go.mod) builds against this one: its
		// own path and its require and replace of the root are renamed.
		s = replaceModule(s, oldModule, o.Module)
		s = nestedRequire(oldModule).ReplaceAllString(s, "${1}"+o.Module+"${2}")
	case ext == ".go" || ext == ".tmpl":
		s = replaceModule(s, oldModule, o.Module)
	case ext == ".md" || ext == ".yaml" || ext == ".yml":
		s = replaceModule(s, oldModule, o.Module)
	}
	switch rel {
	case "config/app.go":
		s = setEnvDefault(s, "APP_NAME", o.Name)
		s = setEnvDefault(s, "APP_TENANT_LABEL", o.TenantLabel)
		s = setEnvDefault(s, "APP_TENANT_LABEL_PLURAL", o.TenantLabelPlural)
	case ".env.example":
		s = setEnvLine(s, "APP_NAME", quoteEnv(o.Name))
		s = setEnvLine(s, "APP_TENANT_LABEL", quoteEnv(o.TenantLabel))
		s = setEnvLine(s, "APP_TENANT_LABEL_PLURAL", quoteEnv(o.TenantLabelPlural))
	case "package.json", "package-lock.json":
		s, err = setPackageName(s, o.Slug)
	case "public/site.webmanifest":
		s, err = setManifestName(s, o.Name)
	}
	if err != nil {
		return nil, err
	}
	if s == string(original) {
		return nil, nil
	}
	return &plannedRewrite{relative: rel, original: original, content: []byte(s), mode: info.Mode().Perm()}, nil
}

// nestedRequire matches the root module in a nested go.mod's require and
// replace directives ("require starter v0.0.0", "replace starter => ../").
func nestedRequire(oldModule string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^(\s*(?:require\s+|replace\s+)?)` + regexp.QuoteMeta(oldModule) + `(\s+(?:v|=>))`)
}

// replaceModule rewrites the module path where it is used as one: as an
// import path prefix ("github.com/gorazana/core/http") and as the code span naming the
// module in prose ("Go module `starter`"). A bare word is left alone: in
// the starter it is English ("the starter", "starter(SEC-019)" commit
// subjects) or another name (the "starter" command category, a CMS
// "starter" pack), never the module, which go.mod alone states.
func replaceModule(s, oldModule, newModule string) string {
	if oldModule == newModule {
		return s
	}
	q := regexp.QuoteMeta(oldModule)
	path := regexp.MustCompile(`(^|[^A-Za-z0-9_./-])` + q + `/`)
	for {
		next := path.ReplaceAllString(s, "${1}"+newModule+"/")
		if next == s {
			break
		}
		s = next
	}
	span := regexp.MustCompile("((?i:\\bmodule\\b)[^`\\n]{0,12})`" + q + "`")
	return span.ReplaceAllString(s, "${1}`"+newModule+"`")
}

func setEnvDefault(s, key, value string) string {
	pattern := regexp.MustCompile(`config\.Env\("` + key + `", "[^"]*"\)`)
	return pattern.ReplaceAllLiteralString(s, fmt.Sprintf(`config.Env("%s", %q)`, key, value))
}

func setEnvLine(s, key, value string) string {
	line := key + "=" + value
	pattern := regexp.MustCompile(`(?m)^` + key + `=.*$`)
	if pattern.MatchString(s) {
		return pattern.ReplaceAllLiteralString(s, line)
	}
	if !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return s + line + "\n"
}

func quoteEnv(value string) string {
	if strings.ContainsAny(value, " #'") {
		return `"` + value + `"`
	}
	return value
}

func setPackageName(s, slug string) (string, error) {
	// Only the top-level "name" (and the lockfile's root package entry) change.
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &doc); err != nil {
		return s, err
	}
	quoted, _ := json.Marshal(slug)
	top := regexp.MustCompile(`(?m)^  "name": "[^"]*"`)
	s = top.ReplaceAllLiteralString(s, `  "name": `+string(quoted))
	root := regexp.MustCompile(`(?m)("": \{\n\s+)"name": "[^"]*"`)
	return root.ReplaceAllString(s, `${1}"name": `+string(quoted)), nil
}

func setManifestName(s, name string) (string, error) {
	quoted, _ := json.Marshal(name)
	for _, key := range []string{"name", "short_name"} {
		pattern := regexp.MustCompile(`"` + key + `": "[^"]*"`)
		s = pattern.ReplaceAllLiteralString(s, `"`+key+`": `+string(quoted))
	}
	return s, nil
}

// writeFileRetry writes a file, retrying a few times with a short pause.
// Windows can refuse an open for a moment ("insufficient system resources",
// sharing violations) while antivirus software scans thousands of freshly
// written files; a later attempt succeeds.
func writeFileRetry(name string, data []byte, mode os.FileMode) error {
	var err error
	for attempt := 0; attempt < 8; attempt++ {
		if err = os.WriteFile(name, data, mode); err == nil {
			return nil
		}
		time.Sleep(time.Duration(attempt+1) * 250 * time.Millisecond)
	}
	return err
}
