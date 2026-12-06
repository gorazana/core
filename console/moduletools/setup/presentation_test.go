package setup

import (
	"reflect"
	"testing"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
)

func TestModuleChoicesShowMetadataInKeyOrderAndKeepVariantMarks(t *testing.T) {
	offers := []ModuleOffer{
		{Key: "zeta", Title: "First by title", Summary: "Review the last item.", Group: "aa"},
		{Key: "alpha", Title: "Last by title", Summary: "Review the first item.", Group: "zz"},
		{Key: "middle", Title: "Middle"},
	}
	before := append([]ModuleOffer(nil), offers...)
	selection := &Selection{Catalogue: ModuleCatalogue{
		Offers: offers,
		Profiles: []modulecatalogue.Profile{{
			Key: "sample", DefaultVariant: "small",
			Modules: []modulecatalogue.ProfileModule{{Key: "alpha", Mark: modulecatalogue.MarkOptional, Variants: map[string]string{"large": modulecatalogue.MarkRequired}}},
		}},
	}, Profile: "sample", Variant: "large"}
	want := []Option{
		{Label: "alpha — Last by title: Review the first item. (required)", Value: "alpha"},
		{Label: "middle — Middle", Value: "middle"},
		{Label: "zeta — First by title: Review the last item.", Value: "zeta"},
	}
	if got := moduleChoices(selection); !reflect.DeepEqual(got, want) {
		t.Fatalf("module choices = %+v, want %+v", got, want)
	}
	if !reflect.DeepEqual(offers, before) {
		t.Fatalf("presentation reordered caller-owned offers: %+v", offers)
	}
}
