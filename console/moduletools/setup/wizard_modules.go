package setup

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gorazana/core/module"
)

// ---- Step 3: modules ------------------------------------------------------

// loadSelection reads the catalogue once and applies the module flags.
func (w *Wizard) loadSelection() error {
	if w.selection != nil {
		return nil
	}
	c, err := w.Host.ModuleCatalogue()
	if err != nil {
		return err
	}
	renamed := w.facts.Module != "" && w.facts.Module != OriginalModule
	sel := NewSelection(c, renamed)
	if !renamed {
		// A record left by an abandoned run never applies to a fresh tree.
		if err := w.Host.ClearIntent(); err != nil {
			return err
		}
	}
	if renamed {
		intent, err := w.Host.LoadIntent()
		if err != nil {
			return err
		}
		if intent != nil {
			w.selection = FromIntent(c, *intent)
			w.Console.Say(Warning, text("mod.intent"))
			if w.Preset.Profile != "" || w.Preset.Modules != "" || len(w.Preset.Groups) > 0 {
				w.Console.Say(Warning, text("mod.intent.flags"))
			}
			return nil
		}
	}
	w.selection = sel
	for _, note := range w.applyPreset(sel) {
		w.Console.Say(Warning, "✗ "+note)
	}
	return nil
}

// applyPreset applies the module flags; problems are returned so the
// wizard can show them and ask instead.
func (w *Wizard) applyPreset(sel *Selection) []string {
	p := w.Preset
	var problems []string
	if p.Profile != "" {
		if _, _, err := sel.UseProfile(p.Profile, p.Variant); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if p.Modules != "" {
		if _, err := sel.ApplyModulesFlag(p.Modules); err != nil {
			problems = append(problems, err.Error())
		}
	}
	if err := sel.ApplyGroupFlags(p.Groups); err != nil {
		problems = append(problems, err.Error())
	}
	sel.Demo = p.Demo
	return problems
}

func (w *Wizard) modules() error {
	w.heading(stageModules, "step.modules")
	if err := w.loadSelection(); err != nil {
		return err
	}
	sel := w.selection
	w.Console.Say(Info, text("mod.base", strings.Join(sel.Catalogue.Base, ", ")))
	w.Console.Say(Comment, text("mod.base.desc"))
	if err := w.chooseProfile(sel); err != nil {
		return err
	}
	if err := w.checklist(sel); err != nil {
		return err
	}
	return w.regroup(sel)
}

func (w *Wizard) chooseProfile(sel *Selection) error {
	if len(sel.Catalogue.Profiles) == 0 {
		return nil
	}
	options := []Option{{text("mod.profile.no"), "none"}}
	for _, p := range sel.Catalogue.Profiles {
		options = append(options, Option{p.Title + " — " + p.Summary, p.Key})
	}
	def := sel.Profile
	if def == "" {
		def = "none"
	}
	choice, err := w.choice(text("mod.profile"), text("mod.profile.desc"), options, def)
	if err != nil {
		return err
	}
	if choice == "none" {
		choice = ""
	}
	variant := ""
	if profile, ok := sel.Catalogue.profile(choice); ok {
		variant = profile.DefaultVariant
		if choice == sel.Profile {
			variant = sel.Variant
		}
		if len(profile.Variants) > 1 {
			var vo []Option
			for _, v := range profile.Variants {
				vo = append(vo, Option{v.Title + " (" + v.Key + ")", v.Key})
			}
			if variant, err = w.choice(text("mod.variant", strings.ToLower(profile.Title)), text("mod.variant.desc"), vo, variant); err != nil {
				return err
			}
		}
	}
	if choice == sel.Profile && variant == sel.Variant {
		return nil
	}
	_, unavailable, err := sel.UseProfile(choice, variant)
	if err != nil {
		return err
	}
	// What the profile ticks shows in the checklist; what it needs is
	// summarised once after it. The suggestions that are not modules yet
	// are one line, not a list.
	if len(unavailable) > 0 {
		w.Console.Say(Comment, text("mod.unavailable.count", len(unavailable)))
	}
	if label, ok := sel.TenantLabel(); ok && label.One != w.answers.Identity.TenantLabel {
		id := &w.answers.Identity
		use, err := w.confirm("mod.label", text("mod.label.desc"), id.TenantLabel == "Tenant", label.One, label.Other)
		if err != nil {
			return err
		}
		if use {
			id.TenantLabel, id.TenantLabelPlural = label.One, label.Other
		}
	}
	return nil
}

func (w *Wizard) checklist(sel *Selection) error {
	options := moduleChoices(sel)
	if len(options) == 0 {
		return nil
	}
	picked, err := w.Console.MultiSelect(text("mod.pick"), text("mod.pick.desc"), options, sel.Keys())
	if err != nil {
		return ErrCancelled
	}
	sel.SetTicked(picked)
	for _, line := range SelectionSummary(sel, picked) {
		w.Console.Say(Plain, line)
	}
	if sel.Demo && len(sel.Plan().Demo) == 0 {
		w.Console.Say(Comment, text("mod.demo.none"))
	}
	return nil
}

func moduleChoices(sel *Selection) []Option {
	offers := append([]ModuleOffer(nil), sel.Catalogue.Offers...)
	sort.Slice(offers, func(i, j int) bool {
		return offers[i].Key < offers[j].Key
	})
	var options []Option
	for _, o := range offers {
		label := fmt.Sprintf("%s — %s", o.Key, o.Title)
		if o.Summary != "" {
			label += ": " + o.Summary
		}
		if mark, _ := sel.Mark(o.Key); mark != "" {
			label += " (" + mark + ")"
		}
		options = append(options, Option{label, o.Key})
	}
	return options
}

// SelectionSummary is printed once after the checklist: how many modules
// are chosen and which, then only the modules the selection holds although
// they were not picked, each with the reason (another module needs it, or
// the profile requires it). Base modules are never listed.
func SelectionSummary(sel *Selection, picked []string) []string {
	keys := sel.Keys()
	lines := []string{"✓ " + text("mod.chosen", len(keys), strings.Join(keys, ", "))}
	if len(keys) == 0 {
		return []string{"✓ " + text("mod.chosen.none")}
	}
	for _, key := range keys {
		if slices.Contains(picked, key) {
			continue
		}
		if reason := sel.Locked(key); reason != "" {
			lines = append(lines, "  "+text("mod.kept.by", key, reason))
		} else if dependents := sel.Dependents(key); len(dependents) > 0 {
			lines = append(lines, "  "+text("mod.added.by", key, strings.Join(dependents, ", ")))
		}
	}
	return lines
}

func (w *Wizard) regroup(sel *Selection) error {
	if len(sel.Keys()) == 0 {
		return nil
	}
	change, err := w.confirm("mod.regroup", text("mod.regroup.desc"), len(sel.Groups) > 0)
	if err != nil || !change {
		return err
	}
	for _, key := range sel.Keys() {
		offer, _ := sel.Catalogue.offer(key)
		if _, err := w.ask(Prompt{Question: text("mod.group", key), Description: text("mod.group.desc", offer.DefaultGroup), Default: sel.Group(key),
			Validate: func(group string) error { return sel.SetGroup(key, group) }}, false); err != nil {
			return err
		}
	}
	return nil
}

// moduleSummary is the review's Modules section; it returns module:check's
// problems for the selection.
func (w *Wizard) moduleSummary() []string {
	sel := w.selection
	if sel == nil {
		return nil
	}
	plan := w.modulePlan()
	w.Console.NewLine()
	w.Console.Say(Info, text("rev.modules"))
	w.Console.Detail(text("rev.mod.base"), strings.Join(sel.Catalogue.Base, ", "))
	if sel.Profile != "" {
		w.Console.Detail(text("rev.mod.profile"), sel.Profile+" ("+sel.Variant+")")
		w.Console.Detail(text("rev.mod.labels"), text("rev.mod.lp", len(plan.Profile.Labels), len(plan.Profile.Packs)))
	}
	listOr := func(list []string) string {
		if len(list) == 0 {
			return text("rev.mod.none")
		}
		return strings.Join(list, ", ")
	}
	w.Console.Detail(text("rev.mod.kept"), listOr(plan.Keep))
	w.Console.Detail(text("rev.mod.removed"), listOr(plan.Remove))
	var moves []string
	for _, key := range plan.Keep {
		if g := plan.Moves[key]; g != "" {
			moves = append(moves, key+" → "+g)
		}
	}
	if len(moves) > 0 {
		w.Console.Detail(text("rev.mod.moves"), strings.Join(moves, ", "))
	}
	problems := w.Host.CheckModules(plan)
	if err := w.Host.CheckModuleDatabase(context.Background(), plan); err != nil {
		problems = append(problems, w.redact(err.Error()))
	}
	if len(problems) == 0 {
		w.Console.Say(Success, "✓ "+text("rev.mod.check"))
		return nil
	}
	w.Console.Say(Failure, "✗ "+text("rev.mod.fail"))
	for _, p := range problems {
		w.Console.Say(Plain, "  "+p)
	}
	return problems
}

func (w *Wizard) modulePlan() ModulePlan {
	if w.selection == nil {
		return ModulePlan{}
	}
	plan := w.selection.Plan()
	// The database the wizard's answers name, as .env will hold it; the
	// process environment still overrides it (ResolveDatabase).
	values := map[string]string{}
	for key, value := range w.facts.Values {
		values[key] = value
	}
	for _, v := range EnvValues(w.answers) {
		if strings.HasPrefix(v.Key, "DB_") {
			values[v.Key] = v.Value
		}
	}
	plan.DBValues = values
	return plan
}

// SelectModules applies the module flags without a terminal (options
// mode). It returns the plan, notes to print, and a clear error.
func SelectModules(c ModuleCatalogue, preset ModulePreset, renamed bool, intent *ModulePlan) (ModulePlan, []string, error) {
	if renamed && intent != nil {
		notes := []string{text("mod.intent")}
		if preset.Profile != "" || preset.Modules != "" || len(preset.Groups) > 0 {
			notes = append(notes, text("mod.intent.flags"))
		}
		return FromIntent(c, *intent).Plan(), notes, nil
	}
	sel := NewSelection(c, renamed)
	var notes []string
	if preset.Profile != "" {
		n, unavailable, err := sel.UseProfile(preset.Profile, preset.Variant)
		if err != nil {
			return ModulePlan{}, nil, err
		}
		notes = append(notes, n...)
		if len(unavailable) > 0 {
			notes = append(notes, text("mod.unavailable.count", len(unavailable)))
		}
	} else if preset.Variant != "" {
		return ModulePlan{}, nil, errors.New("--variant needs --profile")
	}
	if preset.Modules != "" {
		n, err := sel.ApplyModulesFlag(preset.Modules)
		if err != nil {
			return ModulePlan{}, nil, err
		}
		notes = append(notes, n...)
	}
	if err := sel.ApplyGroupFlags(preset.Groups); err != nil {
		return ModulePlan{}, nil, err
	}
	sel.Demo = preset.Demo
	plan := sel.Plan()
	if preset.Demo && len(plan.Demo) == 0 {
		notes = append(notes, text("mod.demo.none"))
	}
	return plan, notes, nil
}

// BaseKeys lists installed base modules among keys, for the catalogue.
func BaseKeys(keys []string) []string {
	var out []string
	for _, key := range keys {
		if module.Base(key) {
			out = append(out, key)
		}
	}
	sort.Strings(out)
	return out
}
