package catalogue

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

// ReadOnlyArguments selects exact commands that can run before application
// boot. A standalone core-only entry point supplies the same Run API when
// broken application code prevents compiling the root program.
func ReadOnlyArguments(args []string) []string {
	if len(args) < 3 || args[1] != "artisan" {
		return nil
	}
	for index := 2; index < len(args); index++ {
		if args[index] == "--no-ansi" || args[index] == "--no-interaction" {
			continue
		}
		switch args[index] {
		case "module:list", "module:show", "module:check", "module:doctor":
			return slices.Clone(args[index:])
		default:
			return nil
		}
	}
	return nil
}

type commandOptions struct {
	command, key, root, group, profile string
	variant                            string
	help                               string
	json, installed, available, all    bool
	stage                              int
}

// Run executes the read-only catalogue commands. It does not activate a
// module, rewrite files or treat a saved manifest as live execution evidence.
func Run(ctx context.Context, root string, args []string, out io.Writer) error {
	err := runCommand(ctx, root, args, out, DescribeLive)
	if ctx.Err() != nil {
		err = errors.Join(err, ctx.Err())
	}
	return catalogueFailure(errs.Wrap(err, errs.Internal, "core.module.command_failed"), "catalogue command failed")
}

func runCommand(ctx context.Context, root string, args []string, out io.Writer, live func(context.Context, string) ([]manifest.Manifest, error)) error {
	if out == nil {
		return errs.New(errs.Invalid, "core.module.command_invalid", "catalogue output writer is required")
	}
	options, err := parseCommand(root, args)
	if err != nil {
		return err
	}
	if options.help != "" {
		_, err := io.WriteString(out, options.help)
		return err
	}
	inventory, err := ReadInventory(options.root)
	if err != nil {
		return err
	}
	switch options.command {
	case "module:list":
		result, err := listInventory(inventory, options)
		if err != nil {
			return err
		}
		if err := writeResult(out, options.json, result, func() error { return writeModuleList(out, result) }); err != nil {
			return err
		}
		return diagnosticError(result.Diagnostics)
	case "module:show":
		result, err := showInventory(inventory, options.key)
		if err != nil {
			return err
		}
		if err := writeResult(out, options.json, result, func() error {
			if _, err := fmt.Fprintf(out, "%s %s — %s\n%s\nRequires closure: %s\nInstalled dependents: %s\n", result.Manifest.Key, result.Manifest.Version, result.Manifest.Title, result.Manifest.Summary, strings.Join(result.Requires, ", "), strings.Join(result.Dependents, ", ")); err != nil {
				return err
			}
			// Preserve the complete package declaration alongside the
			// dependency evidence shown above.
			if err := encodeJSON(out, result.Manifest); err != nil {
				return err
			}
			return writeDiagnostics(out, result.Diagnostics)
		}); err != nil {
			return err
		}
		return diagnosticError(result.Diagnostics)
	case "module:check":
		result := checkInventory(ctx, inventory, options, live)
		if err := writeResult(out, options.json, result, func() error {
			if _, err := fmt.Fprintf(out, "Stage 1: %d problem(s)\nStage 2: %s\n", len(result.Stage1), result.Stage2.State); err != nil {
				return err
			}
			if err := writeDiagnostics(out, result.Stage1); err != nil {
				return err
			}
			if err := writeDiagnostics(out, result.Stage2.Diagnostics); err != nil {
				return err
			}
			for _, coverage := range result.Coverage {
				if _, err := fmt.Fprintln(out, coverage); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		if !result.OK {
			return errs.New(errs.Invalid, "core.module.check_failed", "module check did not pass; see the reported evidence")
		}
		return nil
	case "module:doctor":
		inventory.Diagnostics = append(inventory.Diagnostics, checkDeclaredInventory(ctx, inventory, inventory.Installed)...)
		sortDiagnostics(inventory.Diagnostics)
		return runDoctor(ctx, inventory, options, out)
	}
	return errs.New(errs.Invalid, "core.module.command_invalid", "unsupported catalogue command")
}

func parseCommand(root string, args []string) (commandOptions, error) {
	var result commandOptions
	if len(args) == 0 {
		return result, errs.New(errs.Invalid, "core.module.command_invalid", "usage: module:list|module:show|module:check|module:doctor [options]")
	}
	result.command = args[0]
	flags := flag.NewFlagSet(result.command, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&result.root, "root", root, "Product source directory")
	flags.BoolVar(&result.json, "json", false, "Write one plain JSON document")
	flags.Bool("no-interaction", false, "Never prompt (read-only commands do not prompt)")
	flags.Bool("no-ansi", false, "Plain output (these commands never add ANSI colours)")
	var help bool
	flags.BoolVar(&help, "help", false, "Show command help without reading source")
	flags.BoolVar(&help, "h", false, "Show command help")
	usage := result.command + " [options]"
	switch result.command {
	case "module:list":
		flags.BoolVar(&result.installed, "installed", false, "Installed modules")
		flags.BoolVar(&result.available, "available", false, "Locally available catalogue source")
		flags.StringVar(&result.group, "group", "", "Filter by group")
		flags.StringVar(&result.profile, "profile", "", "Show the modules an industry profile suggests (catalogue/profiles/<name>.json)")
		flags.StringVar(&result.variant, "variant", "", "With --profile: the profile variant (its default otherwise)")
	case "module:show":
		usage = result.command + " key [options]"
	case "module:check":
		usage = result.command + " [--all | key [--group group]] [options]"
		flags.BoolVar(&result.all, "all", false, "Check all installed modules")
		flags.StringVar(&result.group, "group", "", "Candidate placement group")
		flags.IntVar(&result.stage, "stage", 2, "1: files only; 2: files and fresh live export")
	case "module:doctor":
	default:
		return result, errs.New(errs.Invalid, "core.module.command_invalid", fmt.Sprintf("unsupported read-only command %q", result.command))
	}
	// Standard flag parsing stops at a positional argument; these commands
	// also accept the documented `module:show key --json` form.
	var positionals, ordered []string
	for index := 1; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			positionals = append(positionals, args[index+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}
		ordered = append(ordered, arg)
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		declared := flags.Lookup(name)
		if declared == nil {
			return result, errs.New(errs.Invalid, "core.module.command_invalid", fmt.Sprintf("unknown option %q for %s", name, result.command))
		}
		boolean, isBoolean := declared.Value.(interface{ IsBoolFlag() bool })
		if !hasValue && (!isBoolean || !boolean.IsBoolFlag()) {
			index++
			if index >= len(args) {
				return result, errs.New(errs.Invalid, "core.module.command_invalid", fmt.Sprintf("option --%s requires a value", name))
			}
			ordered = append(ordered, args[index])
		}
	}
	if err := flags.Parse(ordered); err != nil {
		return result, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.command_invalid"), "invalid catalogue option value")
	}
	if help {
		var output strings.Builder
		fmt.Fprintln(&output, "Usage: "+usage)
		fmt.Fprintln(&output, "Read-only catalogue inspection. No module installation or data changes.")
		flags.SetOutput(&output)
		flags.PrintDefaults()
		result.help = output.String()
		return result, nil
	}
	if len(positionals) > 1 || len(positionals) > 0 && result.command != "module:show" && result.command != "module:check" {
		return result, errs.New(errs.Invalid, "core.module.command_invalid", fmt.Sprintf("unexpected arguments for %s", result.command))
	}
	if len(positionals) == 1 {
		result.key = positionals[0]
		if err := manifest.CheckKey(result.key); err != nil {
			return result, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.command_invalid"), "invalid module key")
		}
	}
	if result.command == "module:show" && result.key == "" {
		return result, errs.New(errs.Invalid, "core.module.command_invalid", "module:show requires a module key")
	}
	if result.command == "module:check" && (result.stage < 1 || result.stage > 2 || result.all && result.key != "" || result.group != "" && result.key == "") {
		return result, errs.New(errs.Invalid, "core.module.command_invalid", "usage: module:check [--all | key [--group group]] [--stage=1|2]")
	}
	if result.group != "" {
		if err := manifest.CheckGroup(result.group); err != nil {
			return result, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.command_invalid"), "invalid module group")
		}
	}
	if result.profile != "" {
		if err := manifest.CheckGroup(result.profile); err != nil {
			return result, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.command_invalid"), "invalid profile key")
		}
	}
	if result.variant != "" {
		if result.profile == "" {
			return result, errs.New(errs.Invalid, "core.module.command_invalid", "--variant needs --profile")
		}
		if err := manifest.CheckKey(result.variant); err != nil {
			return result, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.command_invalid"), "invalid profile variant")
		}
	}
	if result.root == "" {
		result.root = "."
	}
	return result, nil
}

type moduleListing struct {
	Key              string   `json:"key"`
	Title            string   `json:"title"`
	Summary          string   `json:"summary"`
	Kind             string   `json:"kind"`
	Version          string   `json:"version"`
	InstalledVersion string   `json:"installedVersion"`
	AvailableVersion string   `json:"availableVersion"`
	Group            string   `json:"group"`
	State            string   `json:"state"`
	Origin           string   `json:"origin,omitempty"`
	Baseline         bool     `json:"baseline"`
	ChangedFiles     []string `json:"changedFiles"`
	MissingFiles     []string `json:"missingFiles"`
	Mark             string   `json:"mark,omitempty"`
	Reason           string   `json:"reason,omitempty"`
}

type listResult struct {
	Profile      string          `json:"profile,omitempty"`
	Variant      string          `json:"variant,omitempty"`
	VariantTitle string          `json:"variantTitle,omitempty"`
	Modules      []moduleListing `json:"modules"`
	Diagnostics  []Diagnostic    `json:"diagnostics"`
}

// StateUnavailable marks a profile suggestion that no installed or local
// catalogue source offers yet.
const StateUnavailable = "unavailable"

func listInventory(inventory Inventory, options commandOptions) (listResult, error) {
	if options.profile != "" {
		every := commandOptions{command: options.command, root: options.root}
		listed, err := listInventory(inventory, every)
		if err != nil {
			return listed, err
		}
		return profileListing(inventory, options, listed)
	}
	return listModules(inventory, options), nil
}

func listModules(inventory Inventory, options commandOptions) listResult {
	result := listResult{Modules: []moduleListing{}, Diagnostics: slices.Clone(inventory.Diagnostics)}
	if result.Diagnostics == nil {
		result.Diagnostics = []Diagnostic{}
	}
	installed, available := map[string]InventoryEntry{}, map[string]InventoryEntry{}
	keys := map[string]bool{}
	for _, entry := range inventory.Installed {
		installed[entry.Key] = entry
		if !options.available || options.installed {
			keys[entry.Key] = true
		}
	}
	for _, entry := range inventory.Available {
		available[entry.Key] = entry
		if !options.installed || options.available {
			keys[entry.Key] = true
		}
	}
	if inventory.Lock != nil && !options.installed && !options.available {
		for key := range inventory.Lock.Retired {
			keys[key] = true
		}
	}
	for key := range keys {
		row := moduleListing{Key: key, State: "retired", ChangedFiles: []string{}, MissingFiles: []string{}}
		if entry, ok := available[key]; ok {
			row.State, row.Group = "available", entry.Group
			if entry.Manifest != nil {
				row.Title, row.Summary, row.Kind = entry.Manifest.Title, entry.Manifest.Summary, entry.Manifest.Kind
				row.Version, row.AvailableVersion = entry.Manifest.Version, entry.Manifest.Version
			}
		}
		if entry, ok := installed[key]; ok {
			row.State, row.Group, row.Baseline = "installed", entry.Group, entry.Baseline
			row.ChangedFiles, row.MissingFiles = append(row.ChangedFiles, entry.ChangedFiles...), append(row.MissingFiles, entry.MissingFiles...)
			if len(entry.ChangedFiles)+len(entry.MissingFiles) > 0 {
				row.State = "modified"
			}
			if entry.Manifest != nil {
				row.Title, row.Summary, row.Kind = entry.Manifest.Title, entry.Manifest.Summary, entry.Manifest.Kind
				row.Version, row.InstalledVersion = entry.Manifest.Version, entry.Manifest.Version
			}
			if inventory.Lock != nil {
				row.Origin = inventory.Lock.Modules[key].Origin
			}
		}
		if options.group == "" || row.Group == options.group {
			result.Modules = append(result.Modules, row)
		}
	}
	sort.Slice(result.Modules, func(i, j int) bool { return result.Modules[i].Key < result.Modules[j].Key })
	return result
}

func writeModuleList(out io.Writer, result listResult) error {
	if result.Profile != "" {
		if _, err := fmt.Fprintf(out, "Profile %s, variant %s (%s)\n", result.Profile, result.Variant, result.VariantTitle); err != nil {
			return err
		}
	}
	for _, item := range result.Modules {
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\t%s\t%s", item.Key, item.Title, item.Summary, item.Kind, item.Version, item.Group, item.State); err != nil {
			return err
		}
		if result.Profile != "" {
			if _, err := fmt.Fprintf(out, "\t%s\t%s\n", item.Mark, item.Reason); err != nil {
				return err
			}
		} else if _, err := fmt.Fprintf(out, "\t%s\t%s\n", item.InstalledVersion, item.AvailableVersion); err != nil {
			return err
		}
	}
	return writeDiagnostics(out, result.Diagnostics)
}

// profileListing keeps the profile's suggestions, in the profile's order,
// with their marks for the variant and their state in this checkout.
func profileListing(inventory Inventory, options commandOptions, listed listResult) (listResult, error) {
	profile, err := ReadProfile(inventory.Root, options.profile)
	if err != nil {
		return listed, err
	}
	variant, err := profile.ResolveVariant(options.variant)
	if err != nil {
		return listed, err
	}
	rows := map[string]moduleListing{}
	for _, row := range listed.Modules {
		rows[row.Key] = row
	}
	result := listResult{Profile: profile.Key, Variant: variant.Key, VariantTitle: variant.Title, Modules: []moduleListing{}, Diagnostics: listed.Diagnostics}
	for _, suggestion := range profile.Suggestions(variant.Key) {
		row, known := rows[suggestion.Key]
		if !known {
			row = moduleListing{Key: suggestion.Key, State: StateUnavailable, ChangedFiles: []string{}, MissingFiles: []string{}}
		}
		row.Mark, row.Reason = suggestion.Mark, suggestion.Reason
		installed := row.State == "installed" || row.State == "modified"
		switch {
		case options.group != "" && row.Group != options.group:
		case options.installed && !options.available && !installed:
		case options.available && !options.installed && row.State != "available":
		default:
			result.Modules = append(result.Modules, row)
		}
	}
	return result, nil
}

type showResult struct {
	Manifest    manifest.Manifest `json:"manifest"`
	Requires    []string          `json:"requires"`
	Dependents  []string          `json:"dependents"`
	Diagnostics []Diagnostic      `json:"diagnostics"`
}

func showInventory(inventory Inventory, key string) (showResult, error) {
	byKey := inventoryManifests(inventory)
	selected := map[string]manifest.Manifest{}
	for _, entry := range inventory.Installed {
		if entry.Manifest != nil {
			selected[entry.Key] = *entry.Manifest
		}
	}
	manifest, exists := byKey[key]
	if !exists {
		return showResult{}, errs.New(errs.NotFound, "core.module.manifest_missing", fmt.Sprintf("module %q has no valid installed or available manifest", key))
	}
	result := showResult{Manifest: manifest, Requires: []string{}, Dependents: []string{}, Diagnostics: []Diagnostic{}}
	visited, visiting := map[string]bool{}, map[string]bool{}
	var visit func(string)
	visit = func(current string) {
		if visiting[current] {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "dependency.cycle", Module: key, Message: "requires closure contains a cycle at " + current})
			return
		}
		if visited[current] {
			return
		}
		entry, ok := byKey[current]
		if !ok {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "dependency.missing", Module: key, Message: "requires missing module " + current})
			return
		}
		visiting[current] = true
		for _, dependency := range SelectedDependencies(entry, selected) {
			visit(dependency)
		}
		visiting[current], visited[current] = false, true
		if current != key {
			result.Requires = append(result.Requires, current)
		}
	}
	visit(key)
	for _, entry := range inventory.Installed {
		if entry.Manifest != nil && dependsOn(entry.Key, key, selected, map[string]bool{}) {
			result.Dependents = append(result.Dependents, entry.Key)
		}
	}
	slices.Sort(result.Dependents)
	sortDiagnostics(result.Diagnostics)
	return result, nil
}

func inventoryManifests(inventory Inventory) map[string]manifest.Manifest {
	result := map[string]manifest.Manifest{}
	for _, entries := range [][]InventoryEntry{inventory.Available, inventory.Installed} {
		for _, entry := range entries {
			if entry.Manifest != nil {
				result[entry.Key] = *entry.Manifest
			}
		}
	}
	return result
}

func dependsOn(current, target string, manifests map[string]manifest.Manifest, seen map[string]bool) bool {
	if seen[current] {
		return false
	}
	seen[current] = true
	for _, key := range SelectedDependencies(manifests[current], manifests) {
		if key == target || dependsOn(key, target, manifests, seen) {
			return true
		}
	}
	return false
}

type liveResult struct {
	State       string       `json:"state"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

type checkResult struct {
	OK       bool         `json:"ok"`
	Stage1   []Diagnostic `json:"stage1"`
	Stage2   liveResult   `json:"stage2"`
	Coverage []string     `json:"coverage"`
}

func checkInventory(ctx context.Context, inventory Inventory, options commandOptions, live func(context.Context, string) ([]manifest.Manifest, error)) checkResult {
	result := checkResult{Stage1: append([]Diagnostic{}, inventory.Diagnostics...), Stage2: liveResult{State: "not_requested", Diagnostics: []Diagnostic{}}, Coverage: []string{
		"Stage 1 reads source metadata and files without executing modules.",
		"Stage 2 boots an isolated fresh application before Artisan and compares declared manifests; it does not prove observed registrations.",
		"Named routes, static/signed endpoint declarations and actual configuration writes are verified by the live runtime guards, not inferred from manifests.",
	}}
	entries := slices.Clone(inventory.Installed)
	candidateUnverified := false
	if options.key != "" {
		found := slices.IndexFunc(entries, func(entry InventoryEntry) bool { return entry.Key == options.key })
		if found < 0 {
			candidate := slices.IndexFunc(inventory.Available, func(entry InventoryEntry) bool { return entry.Key == options.key })
			if candidate < 0 {
				result.Stage1 = append(result.Stage1, Diagnostic{Code: "candidate.missing", Module: options.key, Message: "no installed or available source manifest"})
			} else {
				entry := inventory.Available[candidate]
				if options.group != "" {
					entry.Group = options.group
				}
				entries = append(entries, entry)
				candidateUnverified = true
			}
		}
		if options.group != "" {
			for _, entry := range entries {
				if entry.Key == options.group {
					result.Stage1 = append(result.Stage1, Diagnostic{Code: "candidate.group", Module: options.key, Message: "placement group collides with module key " + options.group})
				}
			}
		}
	}
	result.Stage1 = append(result.Stage1, checkDeclaredInventory(ctx, inventory, entries)...)
	fileProblems, coverage := CheckSourceFiles(inventory.Root, entries)
	result.Stage1 = append(result.Stage1, fileProblems...)
	result.Coverage = append(result.Coverage, coverage...)
	sortDiagnostics(result.Stage1)
	if options.stage == 2 {
		if live == nil {
			result.Stage2 = liveResult{State: "unavailable", Diagnostics: []Diagnostic{{Code: "live.unavailable", Message: "fresh application export is unavailable"}}}
		} else if exported, err := live(ctx, inventory.Root); err != nil {
			result.Stage2 = liveResult{State: "unavailable", Diagnostics: []Diagnostic{{Code: "live.unavailable", Message: err.Error()}}}
		} else {
			result.Stage2 = compareLive(inventory.Installed, exported)
			if candidateUnverified {
				result.Coverage = append(result.Coverage, "The candidate is not activated; live parity covers installed modules only. Candidate execution remains unverified until staged installation.")
				result.Stage2.Diagnostics = append(result.Stage2.Diagnostics, Diagnostic{Code: "live.candidate_unverified", Module: options.key, Message: "candidate is not activated; only installed modules have fresh declaration parity evidence"})
				if result.Stage2.State == "passed" {
					result.Stage2.State = "partial"
				}
				sortDiagnostics(result.Stage2.Diagnostics)
			}
		}
	}
	result.OK = diagnosticError(result.Stage1) == nil && (result.Stage2.State == "passed" || result.Stage2.State == "not_requested")
	return result
}

func checkDeclaredInventory(ctx context.Context, inventory Inventory, entries []InventoryEntry) []Diagnostic {
	diagnostics := []Diagnostic{}
	manifests := []manifest.Manifest{}
	for _, entry := range entries {
		if entry.Manifest != nil {
			manifests = append(manifests, *entry.Manifest)
		}
	}
	checkOptions, metadataProblems := SourceCheckOptions(ctx, inventory.Root, nil)
	for _, entry := range inventory.Available {
		if entry.Manifest != nil {
			checkOptions.Available = append(checkOptions.Available, *entry.Manifest)
		}
	}
	diagnostics = append(diagnostics, metadataProblems...)
	for _, problem := range CheckManifests(manifests, checkOptions) {
		for _, entry := range entries {
			if entry.Key == problem.Module && problem.Path == "module.json" {
				problem.Path = filepath.ToSlash(filepath.Join(entry.Path, "module.json"))
				break
			}
		}
		diagnostics = append(diagnostics, problem)
	}
	sortDiagnostics(diagnostics)
	return diagnostics
}

func compareLive(entries []InventoryEntry, live []manifest.Manifest) liveResult {
	result := liveResult{State: "passed", Diagnostics: []Diagnostic{}}
	actual := map[string]manifest.Manifest{}
	for _, manifest := range live {
		if _, duplicate := actual[manifest.Key]; duplicate {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "live.duplicate", Module: manifest.Key, Message: "fresh export repeats a module"})
		}
		actual[manifest.Key] = manifest
	}
	for _, entry := range entries {
		manifest, exists := actual[entry.Key]
		if !exists {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "live.missing", Module: entry.Key, Message: "module is absent from fresh application export"})
		} else if entry.Manifest == nil || !reflect.DeepEqual(*entry.Manifest, manifest) {
			result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "live.drift", Module: entry.Key, Path: entry.Path + "/module.json", Message: "saved manifest differs from the fresh declared manifest; review module:describe output"})
		}
		delete(actual, entry.Key)
	}
	for key := range actual {
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Code: "live.extra", Module: key, Message: "fresh export has no installed source manifest"})
	}
	sortDiagnostics(result.Diagnostics)
	if len(result.Diagnostics) != 0 {
		result.State = "failed"
	}
	return result
}

func diagnosticError(problems []Diagnostic) error {
	fatal := 0
	for _, problem := range problems {
		if problem.Code != "core.capability.ambiguous" {
			fatal++
		}
	}
	if fatal == 0 {
		return nil
	}
	return errs.New(errs.Invalid, "core.module.check_failed", fmt.Sprintf("catalogue inspection reported %d problem(s)", fatal))
}

func encodeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}

func writeResult(out io.Writer, asJSON bool, value any, plain func() error) error {
	if asJSON {
		return encodeJSON(out, value)
	}
	return plain()
}

func writeDiagnostics(out io.Writer, problems []Diagnostic) error {
	for _, problem := range problems {
		if _, err := fmt.Fprintf(out, "%s %s %s: %s\n", problem.Code, problem.Module, problem.Path, problem.Message); err != nil {
			return err
		}
	}
	return nil
}
