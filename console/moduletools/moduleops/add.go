package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/scaffold"
	"github.com/gorazana/core/module/manifest"
)

// AddOptions are the operator's choices.
type AddOptions struct {
	// Key, when given, must be the key of the module at From. Without From
	// it names a catalogue module (see CatalogueRoot).
	Key string
	// From is a module folder (holding module.go and module.json) in this
	// tree or in another local checkout; with Keys, or with a Key that names
	// a catalogue module, a starter checkout or "<git url>#<ref>". Empty
	// means the catalogue: this repository's catalogue/, else the starter
	// release modules.lock.json records.
	From string
	// Keys, instead of Key, names several modules to add from the source
	// tree whose root (holding go.mod) From names: module:add --profile, or
	// several catalogue modules.
	Keys  []string
	Group string // All newly added modules; empty publishes each at modules/<key>.
	// Groups places named modules in other groups (starter:init's menu).
	Groups map[string]string
	// Profile marks Keys as the list confirmed from an industry profile.
	Profile bool
	// ProfileLabels, with Profile, is the profile's record for the chosen
	// variant (module:add --profile). The words of the modules added go to
	// config/labels.json; without it, the profile modules.lock.json records
	// supplies them. The lock records it when it records no profile yet.
	ProfileLabels catalogue.LockProfile
	Apply         bool
	Migrate       bool
	Today         string // YYYY-MM-DD
}

// AddDeps are the ports module:add works through.
type AddDeps struct {
	Root  string
	Tools Toolchain
}

type addition struct {
	key      string
	source   string // absolute folder
	relative string // folder below the source root (modules/<g>/<k> or catalogue/<g>/<k>)
	group    string
	manifest manifest.Manifest
	reason   string
}

// sourceTree is where --from points: its root (the nearest go.mod), Go
// module path and the modules it offers.
type sourceTree struct {
	root, modulePath string
	inTree           bool
	offers           map[string]catalogue.InventoryEntry
	// fetched is the release a fetched catalogue came from; nil for a
	// local source.
	fetched *catalogue.LockSource
}

func readSourceTree(product, from string) (sourceTree, string, error) {
	folder, err := filepath.Abs(from)
	if err != nil {
		return sourceTree{}, "", err
	}
	info, err := os.Lstat(folder)
	if err != nil {
		return sourceTree{}, "", err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return sourceTree{}, "", fmt.Errorf("--from %s must be a module folder, not a symlink or a file", from)
	}
	for _, marker := range []string{"module.go", "module.json"} {
		if _, err := os.Lstat(filepath.Join(folder, marker)); err != nil {
			return sourceTree{}, "", fmt.Errorf("--from %s is not a module folder: %s is missing", from, marker)
		}
	}
	root := filepath.Dir(folder)
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			return sourceTree{}, "", fmt.Errorf("--from %s is not inside a Go module (no go.mod above it)", from)
		}
		root = parent
	}
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return sourceTree{}, "", err
	}
	parsed, err := modfile.ParseLax("go.mod", raw, nil)
	if err != nil || parsed.Module == nil {
		return sourceTree{}, "", fmt.Errorf("%s/go.mod has no module path", root)
	}
	tree := sourceTree{root: root, modulePath: parsed.Module.Mod.Path, offers: map[string]catalogue.InventoryEntry{}}
	productRoot, _ := filepath.Abs(product)
	tree.inTree = root == productRoot
	// Read declarations already present in the source checkout.
	inventory, err := catalogue.ReadInventory(root)
	if err == nil {
		for _, entry := range append(slices.Clone(inventory.Installed), inventory.Available...) {
			if entry.Manifest != nil {
				tree.offers[entry.Key] = entry
			}
		}
	}
	return tree, folder, nil
}

// readSourceRoot reads a whole source checkout (module:add --profile).
func readSourceRoot(product, from string) (sourceTree, error) {
	root, err := filepath.Abs(from)
	if err != nil {
		return sourceTree{}, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return sourceTree{}, fmt.Errorf("--from %s must be a source checkout holding go.mod: %w", from, err)
	}
	parsed, err := modfile.ParseLax("go.mod", raw, nil)
	if err != nil || parsed.Module == nil {
		return sourceTree{}, fmt.Errorf("%s/go.mod has no module path", root)
	}
	tree := sourceTree{root: root, modulePath: parsed.Module.Mod.Path, offers: map[string]catalogue.InventoryEntry{}}
	productRoot, _ := filepath.Abs(product)
	tree.inTree = root == productRoot
	inventory, err := catalogue.ReadInventory(root)
	if err != nil {
		return sourceTree{}, err
	}
	for _, entry := range append(slices.Clone(inventory.Installed), inventory.Available...) {
		if entry.Manifest != nil {
			tree.offers[entry.Key] = entry
		}
	}
	return tree, nil
}

// trackedFiles lists the folder's files Git tracks in its source checkout;
// nil when the source is not a Git checkout (every file is then copied).
func trackedFiles(root, folder string) []string {
	relative, err := filepath.Rel(root, folder)
	if err != nil {
		return nil
	}
	cmd := exec.Command("git", "ls-files", "-z", "--", filepath.ToSlash(relative))
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	prefix := filepath.ToSlash(relative) + "/"
	for _, name := range strings.Split(string(output), "\x00") {
		if name != "" {
			files = append(files, strings.TrimPrefix(name, prefix))
		}
	}
	return files
}

// catalogueSource reports whether from names the catalogue rather than a
// module folder: empty, "<git url>#<ref>", or a checkout holding catalogue/.
func catalogueSource(from string) bool {
	if _, _, git := GitSource(from); git || from == "" {
		return true
	}
	return hasCatalogue(from) && !isModuleFolder(from)
}

func isModuleFolder(folder string) bool {
	_, err := os.Lstat(filepath.Join(folder, "module.go"))
	return err == nil
}

// Add plans, and with Apply performs, adding exactly the requested modules
// from the catalogue or a local source folder.
func Add(ctx context.Context, deps AddDeps, options AddOptions) (*Report, error) {
	report := newReport("module:add")
	if deps.Tools == nil {
		return report, errors.New("module:add needs the toolchain")
	}
	if options.From == "" && options.Key == "" && len(options.Keys) == 0 {
		return report, errors.New("module:add needs a module key (from the catalogue) or --from <module folder>")
	}
	if err := recoverFirst(deps.Root, options.Apply, report); err != nil {
		return report, err
	}
	inventory, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return report, err
	}
	if inventory.Lock == nil || inventory.ModulePath == "" {
		return report, errors.New("modules.lock.json or go.mod is missing or invalid; run module:doctor")
	}
	// One product, one vocabulary: words from another profile (or variant)
	// would mix with the recorded profile's in config/labels.json.
	if recorded, chosen := inventory.Lock.Profile, options.ProfileLabels; recorded.Key != "" && chosen.Key != "" &&
		(recorded.Key != chosen.Key || recorded.Variant != chosen.Variant) {
		return report, fmt.Errorf("this product records the %s profile (%s); module:add --profile %s --variant %s would mix two vocabularies in %s. "+
			"Use --profile %s --variant %s, or add the modules without --profile and write their words in %s yourself",
			recorded.Key, recorded.Variant, chosen.Key, chosen.Variant, catalogue.ProductLabelsPath, recorded.Key, recorded.Variant, catalogue.ProductLabelsPath)
	}
	var tree sourceTree
	var requested []string
	keys := slices.Clone(options.Keys)
	if len(keys) == 0 && options.Key != "" && catalogueSource(options.From) {
		keys = []string{options.Key}
	}
	if len(keys) > 0 {
		if options.Key != "" && len(options.Keys) > 0 {
			return report, errors.New("module:add takes the module keys or --profile, not both")
		}
		for _, key := range keys {
			for _, entry := range inventory.Installed {
				if entry.Key == key {
					return report, fmt.Errorf("%s is already installed in %s; use module:move to change its group", key, entry.Path)
				}
			}
		}
		source := options.From
		var fetched *catalogue.LockSource
		if catalogueSource(options.From) {
			if source, fetched, err = CatalogueRoot(ctx, deps.Root, options.From, inventory.Lock, func(index catalogue.Index) ([]string, error) {
				return requestedCatalogueKeys(index, keys)
			}); err != nil {
				return report, err
			}
		}
		if tree, err = readSourceRoot(deps.Root, source); err != nil {
			return report, err
		}
		tree.fetched = fetched
		requested = keys
	} else {
		var folder string
		tree, folder, err = readSourceTree(deps.Root, options.From)
		if err != nil {
			return report, err
		}
		raw, err := os.ReadFile(filepath.Join(folder, "module.json"))
		if err != nil {
			return report, err
		}
		primary, err := manifest.Decode(bytes.NewReader(raw))
		if err != nil {
			return report, fmt.Errorf("%s/module.json: %w", options.From, err)
		}
		if options.Key != "" && options.Key != primary.Key {
			return report, fmt.Errorf("--from %s holds module %q, not %q", options.From, primary.Key, options.Key)
		}
		if filepath.Base(folder) != primary.Key {
			return report, fmt.Errorf("--from folder %s does not match its module key %q", filepath.Base(folder), primary.Key)
		}

		for _, entry := range inventory.Installed {
			if entry.Key == primary.Key {
				return report, fmt.Errorf("%s is already installed in %s; use module:move to change its group", primary.Key, entry.Path)
			}
		}
		tree.offers[primary.Key] = catalogue.InventoryEntry{Key: primary.Key, Path: relSlash(tree.root, folder), Manifest: &primary}
		requested = []string{primary.Key}
	}
	installed := map[string]catalogue.InventoryEntry{}
	groups := map[string]bool{}
	for _, entry := range inventory.Installed {
		installed[entry.Key] = entry
		if entry.Group != "" {
			groups[entry.Group] = true
		}
	}

	additions, err := explicitAdditions(tree, requested, installed, options)
	if err != nil {
		return report, err
	}
	adding := map[string]bool{}
	for _, item := range additions {
		adding[item.key] = true
	}

	for _, item := range additions {
		report.Modules = append(report.Modules, item.key)
	}

	// Checks before any file is written (catalogue plan section 6).
	for _, item := range additions {
		uiFiles, err := catalogue.CheckUIFiles(item.source, item.manifest.UI.Special, catalogue.DefaultUIKit)
		if err != nil {
			return report, fmt.Errorf("module %s UI preflight: %w", item.key, err)
		}
		if len(uiFiles) > 0 {
			if selected := trackedFiles(tree.root, item.source); selected != nil {
				for _, file := range uiFiles {
					if !slices.Contains(selected, file) {
						return report, fmt.Errorf("module %s special page %s is not tracked and would not be installed", item.key, file)
					}
				}
			}
		}
		if err := manifest.CheckKey(item.key); err != nil {
			return report, err
		}
		if item.group != "" {
			if err := manifest.CheckGroup(item.group); err != nil {
				return report, fmt.Errorf("%s: %w", item.key, err)
			}
		}
		if item.group == item.key {
			return report, fmt.Errorf("%s: group and module key must differ", item.key)
		}
		if _, ok := installed[item.group]; ok || adding[item.group] {
			return report, fmt.Errorf("%s: group %q is a module key", item.key, item.group)
		}
		if groups[item.key] {
			return report, fmt.Errorf("module key %q is already a group folder", item.key)
		}
		target := filepath.Join(deps.Root, "modules", item.group, item.key)
		if _, err := os.Lstat(target); err == nil {
			return report, fmt.Errorf("modules/%s/%s already exists", item.group, item.key)
		}
	}
	manifests := []manifest.Manifest{}
	for _, entry := range inventory.Installed {
		if entry.Manifest == nil || entry.Manifest.Key != entry.Key {
			return report, fmt.Errorf("installed module %s must have a valid descriptor for its own key at %s/module.json", entry.Key, entry.Path)
		}
		manifests = append(manifests, *entry.Manifest)
	}
	for _, item := range additions {
		manifests = append(manifests, item.manifest)
	}
	checkOptions, problems := catalogue.SourceCheckOptions(ctx, deps.Root, nil)
	for _, offer := range inventory.Available {
		if offer.Manifest != nil {
			checkOptions.Available = append(checkOptions.Available, *offer.Manifest)
		}
	}
	if !tree.inTree && tree.fetched == nil {
		for _, offer := range tree.offers {
			if offer.Manifest != nil && strings.HasPrefix(offer.Path, "catalogue/") {
				checkOptions.Available = append(checkOptions.Available, *offer.Manifest)
			}
		}
	}
	problems = append(problems, catalogue.CheckManifests(manifests, checkOptions)...)
	var blocking []string
	for _, problem := range problems {
		if problem.Code == "core.capability.ambiguous" {
			report.warn("%s", problem.Message)
			continue
		}
		blocking = append(blocking, fmt.Sprintf("%s %s: %s", problem.Code, problem.Module, problem.Message))
	}

	if len(blocking) > 0 {
		slices.Sort(blocking)
		return report, fmt.Errorf("the checks refuse this selection:\n  %s", strings.Join(slices.Compact(blocking), "\n  "))
	}

	lock := *inventory.Lock
	envExample := []byte{}
	if raw, err := os.ReadFile(filepath.Join(deps.Root, ".env.example")); err == nil {
		envExample = raw
	}
	for _, item := range additions {
		destination := filepath.ToSlash(filepath.Join("modules", item.group, item.key))
		report.step("%s: copy %s to %s (%s), rewriting its Go imports", item.key, item.relative, destination, item.reason)
		report.step("%s: add %smodule.Module() at the end of bootstrap/modules.go, after every installed module", item.key, item.key)
		if _, retired := lock.Retired[item.key]; retired {
			report.step("%s: adopt declared tables and retain only registrations absent from the verified application", item.key)
		}
		if _, purged := lock.Purged[item.key]; purged {
			report.step("%s: keep the purged history of scoped tables that are absent from this version", item.key)
		}
		if added := missingEnv(envExample, item.manifest); len(added) > 0 {
			report.step("%s: add %s to .env.example", item.key, strings.Join(added, ", "))
		}
	}
	report.step("record provenance in modules.lock.json, regenerate bootstrap/retired.go and %s, run npm run types, then verify the build (rolled back on failure)", catalogue.ModulesDocPath)
	if profile := addProfileRecord(*inventory.Lock, options); profile.Key != "" {
		added := map[string]bool{}
		for _, item := range additions {
			added[item.key] = true
		}
		if words := profile.Words(added); len(words) > 0 {
			report.step("add the %s profile's words for %d noun(s) of the added modules to %s (words already there are kept)", profile.Key, len(words), catalogue.ProductLabelsPath)
		}
	}
	if !options.Apply {
		return report, nil
	}

	beforeLock()
	s, err := begin(deps.Root)
	if err != nil {
		return report, err
	}
	// The plan read the lock before the generator lock was held: another
	// command may have changed it since. Never write over that change.
	if err := s.unchanged(*inventory.Lock); err != nil {
		return report, s.rollback(err)
	}
	for _, note := range s.recovered {
		report.warn("%s", note)
	}
	fail := func(cause error) (*Report, error) { return report, s.rollback(cause) }
	composition := s.read("bootstrap/modules.go")
	envExample = s.read(".env.example")
	modules := cloneModules(lock.Modules)
	retired := cloneRetired(lock.Retired)
	purged := maps.Clone(lock.Purged)
	var vet []string
	for _, item := range additions {
		destination := filepath.ToSlash(filepath.Join("modules", item.group, item.key))
		staged := filepath.Join(s.stage, item.key)
		files, err := renderModule(deps.Root, tree, item.source, item.relative, inventory.ModulePath, destination, staged)
		if err != nil {
			return fail(fmt.Errorf("%s: %w", item.key, err))
		}
		if err := s.mkdir(filepath.Join(deps.Root, "modules", item.group)); err != nil {
			return fail(err)
		}
		target := filepath.Join(deps.Root, filepath.FromSlash(destination))
		if err := s.move(staged, target); err != nil {
			return fail(err)
		}
		hashes, err := catalogue.HashFiles(target, files)
		if err != nil {
			return fail(err)
		}
		composition, err = scaffold.AddComposition(composition, inventory.ModulePath+"/"+destination, item.key)
		if err != nil {
			return fail(err)
		}
		envExample = appendEnv(envExample, item.manifest)
		record := catalogue.LockedModule{Origin: "local", Version: item.manifest.Version, Group: item.group, InstalledAt: options.Today, Files: hashes}
		if tree.inTree || strings.HasPrefix(item.relative, "catalogue/") {
			// The catalogue (this repository's, or a fetched starter release
			// the lock's source names), or a module folder of this
			// repository at this revision.
			record.Origin, record.From = "catalogue", item.relative
		}
		if source := recordedSource(tree, item.relative); source != nil {
			record.Source = *source
		}
		modules[item.key] = record
		catalogue.Lock{Retired: retired, Purged: purged}.UpdateLeftovers(item.manifest, nil)
		vet = append(vet, "./"+destination+"/...")
	}
	lock.Modules, lock.Retired = modules, retired
	lock.Purged = purged
	profile := addProfileRecord(lock, options)
	if lock.Profile.Key == "" && options.ProfileLabels.Key != "" {
		lock.Profile = options.ProfileLabels
	}
	if len(purged) == 0 {
		lock.Purged = nil
	}
	if err := s.write("bootstrap/modules.go", composition); err != nil {
		return fail(err)
	}
	if err := writeLifecycle(s, lock); err != nil {
		return fail(err)
	}
	// The product's words for the modules added: the profile's values, kept
	// when the developer already chose words for them.
	if profile.Key != "" {
		added := map[string]bool{}
		for _, item := range additions {
			added[item.key] = true
		}
		if words := profile.Words(added); len(words) > 0 {
			if _, err := s.writeProductLabels(profile, words); err != nil {
				return fail(err)
			}
		}
	}
	if !bytes.Equal(envExample, s.read(".env.example")) {
		if err := s.write(".env.example", envExample); err != nil {
			return fail(err)
		}
	}
	if err := guarded(ctx, func() error { return deps.Tools.Types(ctx, deps.Root) }); err != nil {
		return fail(err)
	}
	// The copied source against this product: imports, catalogues, icons.
	after, err := catalogue.ReadInventory(deps.Root)
	if err != nil {
		return fail(err)
	}
	var placed []catalogue.InventoryEntry
	for _, entry := range after.Installed {
		if adding[entry.Key] {
			placed = append(placed, entry)
		}
	}
	problems, _ = catalogue.CheckSourceFiles(deps.Root, placed)
	var lines []string
	for _, problem := range problems {
		if !adding[problem.Module] {
			// The product's own state; module:check reports it too.
			report.warn("%s %s: %s", problem.Code, problem.Path, problem.Message)
			continue
		}
		lines = append(lines, fmt.Sprintf("%s %s %s: %s", problem.Code, problem.Module, problem.Path, problem.Message))
	}
	if len(lines) > 0 {
		return fail(fmt.Errorf("the copied source does not pass the file checks; the addition was rolled back:\n  %s", strings.Join(lines, "\n  ")))
	}
	if err := guarded(ctx, func() error { return deps.Tools.Verify(ctx, deps.Root, vet) }); err != nil {
		return fail(fmt.Errorf("verification failed; the addition was rolled back: %w", err))
	}
	declarations := make([]manifest.Manifest, 0, len(additions))
	for _, item := range additions {
		declarations = append(declarations, item.manifest)
	}
	nextCommands, err := completeCapture(ctx, deps.Tools, s, lock, declarations, inventory.Lock.Retired, true)
	if err != nil {
		return fail(err)
	}
	if err := s.close(); err != nil {
		report.warn("cleanup: %v", err)
	}
	report.Applied = true
	if options.Migrate {
		for _, command := range nextCommands {
			if err := deps.Tools.Artisan(ctx, deps.Root, command...); err != nil {
				return report, fmt.Errorf("the module is added, but %s failed: %w", strings.Join(command, " "), err)
			}
			report.step("ran %s", strings.Join(command, " "))
		}
		return report, nil
	}
	for _, command := range nextCommands {
		report.next("go run . artisan %s", strings.Join(command, " "))
	}
	return report, nil
}

// renderModule writes the module folder source (relative below the source
// tree's root) into staged exactly as module:add installs it at destination
// (modules/<group>/<key>): Git-tracked files only, imports of the module
// itself, then of core, bootstrap and the other root packages of a
// differently named source rewritten, folder paths in text rewritten, and the
// load-test generator left out where the product has no load-test tool. The
// same rendering re-creates an installed module's baseline for module:diff
// and module:update, so it must stay deterministic.
func renderModule(product string, tree sourceTree, source, relative, productModulePath, destination, staged string) ([]string, error) {
	return renderWith(product, tree, source, relative, productModulePath, destination, staged, false)
}

// renderWith is renderModule; raw leaves rewritten Go files unformatted, as
// starter:init's module rename leaves the files it rewrites (a module added
// while starter:init runs is copied after that rename, so its recorded
// baseline can hold unsorted imports).
func renderWith(product string, tree sourceTree, source, relative, productModulePath, destination, staged string, raw bool) ([]string, error) {
	rewriter := newPathRewriter([2]string{relative, destination}).withImports(
		[2]string{tree.modulePath + "/" + relative, productModulePath + "/" + destination},
		[2]string{tree.modulePath, productModulePath},
	)
	rewriter.raw = raw
	files, err := copySelected(source, staged, trackedFiles(tree.root, source), rewriter.rewrite)
	if err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	if files, err = dropLoadtest(product, staged, files); err != nil {
		return nil, fmt.Errorf("copy: %w", err)
	}
	if err := checkForeignImports(staged, tree.modulePath, productModulePath, destination); err != nil {
		return nil, err
	}
	return files, nil
}

// recordedSource is the source module:add records for a module copied from
// relative below tree: the fetched release, or a local starter checkout at
// its HEAD commit when the module's catalogue/ folder there has no
// uncommitted change, so module:diff and
// module:update can re-create the installed code later. Nil for this
// repository's own tree and for a source that is not a clean checkout.
func recordedSource(tree sourceTree, relative string) *catalogue.LockSource {
	if tree.fetched != nil {
		return tree.fetched
	}
	if tree.inTree || !strings.HasPrefix(relative, "catalogue/") {
		// Only a catalogue folder can be found again (by its key, in the
		// checkout's index); a module folder elsewhere names no baseline.
		return nil
	}
	git := func(args ...string) (string, bool) {
		cmd := exec.Command("git", args...)
		cmd.Dir = tree.root
		cmd.Env = append(os.Environ(), "GIT_CEILING_DIRECTORIES="+filepath.Dir(tree.root))
		output, err := cmd.Output()
		return strings.TrimSpace(string(output)), err == nil
	}
	top, ok := git("rev-parse", "--show-toplevel")
	if !ok {
		return nil
	}
	// Git can expand a Windows short path or select different path casing.
	topInfo, topErr := os.Stat(top)
	rootInfo, rootErr := os.Stat(tree.root)
	if topErr != nil || rootErr != nil || !os.SameFile(topInfo, rootInfo) {
		return nil
	}
	commit, ok := git("rev-parse", "HEAD")
	if !ok {
		return nil
	}
	if changes, ok := git("status", "--porcelain", "--untracked-files=all", "--", relative); !ok || changes != "" {
		return nil
	}
	return &catalogue.LockSource{URL: tree.root, Ref: commit, Commit: commit}
}

// moduleLoadtest is a module's optional load-test generator. It builds on
// the starter's load-test tool, which starter:init removes from a product
// together with every module's generator (core/console/moduletools/setup/cleanup.go).
const moduleLoadtest = "tests/loadtest"

// dropLoadtest leaves a copied module's load-test generator out when the
// product has no load-test tool to build it against, as starter:init does;
// the files are then not part of the module's lock baseline either.
func dropLoadtest(product, staged string, files []string) ([]string, error) {
	if info, err := os.Stat(filepath.Join(product, "tools", "loadtest")); err == nil && info.IsDir() {
		return files, nil
	}
	if err := os.RemoveAll(filepath.Join(staged, filepath.FromSlash(moduleLoadtest))); err != nil {
		return nil, err
	}
	kept := files[:0:0]
	for _, name := range files {
		if name != moduleLoadtest && !strings.HasPrefix(name, moduleLoadtest+"/") {
			kept = append(kept, name)
		}
	}
	return kept, nil
}

// copySelected copies the listed files (or the whole folder when files is nil).
func copySelected(source, destination string, files []string, rewrite func(string, []byte) ([]byte, error)) ([]string, error) {
	copied, err := copyTree(source, destination, rewrite)
	if err != nil || files == nil {
		return copied, err
	}
	keep := map[string]bool{}
	for _, name := range files {
		keep[name] = true
	}
	var out []string
	for _, name := range copied {
		if keep[name] {
			out = append(out, name)
			continue
		}
		// Untracked or ignored in the source checkout: not part of the module.
		if err := os.Remove(filepath.Join(destination, filepath.FromSlash(name))); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// checkForeignImports refuses a copied module that imports another module
// (modules never import each other) or still imports its source tree.
func checkForeignImports(folder, sourcePath, productPath, destination string) error {
	own := productPath + "/" + destination
	return filepathWalkGo(folder, func(name string, data []byte) error {
		for _, line := range strings.Split(string(data), "\n") {
			for _, root := range slices.Compact([]string{productPath, sourcePath}) {
				index := strings.Index(line, `"`+root+`/`)
				if index < 0 {
					continue
				}
				imported := line[index+1:]
				if end := strings.IndexByte(imported, '"'); end >= 0 {
					imported = imported[:end]
				}
				switch {
				case imported == own || strings.HasPrefix(imported, own+"/"):
				case root != productPath:
					return fmt.Errorf("%s still imports %s from the source tree", name, imported)
				case strings.HasPrefix(imported, productPath+"/modules/"):
					return fmt.Errorf("%s imports %s; a module may import only core and itself", name, imported)
				}
			}
		}
		return nil
	})
}

func filepathWalkGo(folder string, visit func(name string, data []byte) error) error {
	return filepath.WalkDir(folder, func(file string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") {
			return err
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		return visit(relSlash(folder, file), data)
	})
}

// missingEnv lists a manifest's input names .env.example does not mention.
func missingEnv(content []byte, manifest manifest.Manifest) []string {
	present := map[string]bool{}
	for _, line := range strings.Split(string(content), "\n") {
		if match := envAssignment.FindStringSubmatch(strings.TrimSpace(line)); match != nil {
			present[match[1]] = true
		}
	}
	var missing []string
	for _, env := range manifest.Env {
		if !present[env.Name] {
			missing = append(missing, env.Name)
		}
	}
	return missing
}

// appendEnv adds a paragraph for the manifest's missing input names. Inputs
// are documented as comments. Secret defaults are never written.
func appendEnv(content []byte, manifest manifest.Manifest) []byte {
	missing := missingEnv(content, manifest)
	if len(missing) == 0 {
		return content
	}
	var b strings.Builder
	b.Write(bytes.TrimRight(content, "\n"))
	if b.Len() > 0 {
		b.WriteString("\n\n")
	}
	fmt.Fprintf(&b, "# %s (module %s).\n", manifest.Title, manifest.Key)
	for _, env := range manifest.Env {
		if !slices.Contains(missing, env.Name) {
			continue
		}
		value := ""
		if len(env.Default) > 0 && !env.Secret {
			var scalar any
			if json.Unmarshal(env.Default, &scalar) == nil && scalar != nil {
				value = fmt.Sprint(scalar)
			}
		}
		fmt.Fprintf(&b, "# %s=%s\n", env.Name, value)
	}
	return []byte(b.String())
}

func addProfileRecord(lock catalogue.Lock, options AddOptions) catalogue.LockProfile {
	if options.ProfileLabels.Key != "" {
		return options.ProfileLabels
	}
	return lock.Profile
}

// requestedCatalogueKeys validates only the operator's explicit fetch list.
func requestedCatalogueKeys(index catalogue.Index, keys []string) ([]string, error) {
	for _, key := range keys {
		if _, ok := index.Entry(key); !ok {
			return nil, fmt.Errorf("catalogue does not offer module %q", key)
		}
	}
	return slices.Clone(keys), nil
}

func explicitAdditions(tree sourceTree, requested []string, installed map[string]catalogue.InventoryEntry, options AddOptions) ([]addition, error) {
	additions := []addition{}
	seen := map[string]bool{}
	for _, key := range requested {
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, exists := installed[key]; exists {
			continue
		}
		offer, ok := tree.offers[key]
		if !ok || offer.Manifest == nil {
			return nil, fmt.Errorf("requested module %s is not installed and %s offers no module folder for it", key, tree.root)
		}
		if offer.Manifest.Key != key {
			return nil, fmt.Errorf("requested module %q at %s declares key %q", key, offer.Path, offer.Manifest.Key)
		}
		group := options.Groups[key]
		if options.Group != "" {
			group = options.Group
		}
		reason := "was requested"
		if options.Profile {
			reason = "was confirmed from the profile"
		}
		additions = append(additions, addition{
			key: key, source: filepath.Join(tree.root, filepath.FromSlash(offer.Path)), relative: offer.Path,
			group: group, manifest: *offer.Manifest, reason: reason,
		})
	}
	return additions, nil
}
