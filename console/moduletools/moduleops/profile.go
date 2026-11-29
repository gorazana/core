package moduleops

import (
	"context"
	"slices"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// ProfileChoice is what module:add --profile offers: the profile's
// suggestions that this product lacks, split by what starts ticked.
type ProfileChoice struct {
	Profile     catalogue.Profile
	Variant     string
	Ticked      []catalogue.Suggestion // Required and Recommended, offered by the source
	Optional    []catalogue.Suggestion // Optional, offered by the source: unticked
	Installed   []string               // suggestions the product already has
	Unavailable []string               // suggestions no source offers yet
}

// ChooseProfile reads the profile from the source checkout (or, failing
// that, from the product) and compares its suggestions with the product.
// An empty source, or "<git url>#<ref>", is the catalogue (CatalogueRoot):
// only its index and profiles are read or fetched here.
func ChooseProfile(ctx context.Context, product, source, key, variant string) (ProfileChoice, error) {
	inventory, err := catalogue.ReadInventory(product)
	if err != nil {
		return ProfileChoice{}, err
	}
	if catalogueSource(source) {
		if source, _, err = CatalogueRoot(ctx, product, source, inventory.Lock, nil); err != nil {
			return ProfileChoice{}, err
		}
	}
	profile, err := catalogue.ReadProfile(source, key)
	if err != nil {
		var productErr error
		if profile, productErr = catalogue.ReadProfile(product, key); productErr != nil {
			return ProfileChoice{}, err
		}
	}
	resolved, err := profile.ResolveVariant(variant)
	if err != nil {
		return ProfileChoice{}, err
	}
	tree, err := readSourceRoot(product, source)
	if err != nil {
		return ProfileChoice{}, err
	}
	if hasCatalogue(source) {
		// A fetched catalogue has checked out no module folder yet: its
		// index says what it offers.
		index, err := catalogue.ReadIndex(source)
		if err != nil {
			return ProfileChoice{}, err
		}
		for _, entry := range index.Modules {
			if _, ok := tree.offers[entry.Key]; !ok {
				tree.offers[entry.Key] = catalogue.InventoryEntry{Key: entry.Key, Group: entry.Group, Path: entry.Path}
			}
		}
	}
	installed := map[string]bool{}
	for _, entry := range inventory.Installed {
		installed[entry.Key] = true
	}
	choice := ProfileChoice{Profile: profile, Variant: resolved.Key}
	for _, suggestion := range profile.Suggestions(resolved.Key) {
		switch _, offered := tree.offers[suggestion.Key]; {
		case installed[suggestion.Key]:
			choice.Installed = append(choice.Installed, suggestion.Key)
		case !offered:
			choice.Unavailable = append(choice.Unavailable, suggestion.Key)
		case suggestion.Mark == catalogue.MarkOptional:
			choice.Optional = append(choice.Optional, suggestion)
		default:
			choice.Ticked = append(choice.Ticked, suggestion)
		}
	}
	return choice, nil
}

// TickedKeys lists the keys ticked by default.
func (c ProfileChoice) TickedKeys() []string {
	var out []string
	for _, s := range c.Ticked {
		out = append(out, s.Key)
	}
	return slices.Clip(out)
}
