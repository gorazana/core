// Package contract defines the versioned Go renderer catalogue for the Gorazana React kit.
package contract

import (
	"fmt"

	"github.com/gorazana/core/ui"
)

type TextOptions struct {
	Purpose   string `json:"purpose" ui:"enum=plain|email|phone|url"`
	Maximum   uint32 `json:"maximum" ui:"min=1;max=10000"`
	Multiline bool   `json:"multiline"`
}
type SecretOptions struct {
	Purpose string `json:"purpose" ui:"enum=current_password|new_password|api_key"`
}
type NumberOptions struct {
	Integer        bool   `json:"integer"`
	Minimum        *int64 `json:"minimum,omitempty"`
	Maximum        *int64 `json:"maximum,omitempty"`
	FractionDigits uint8  `json:"fractionDigits" ui:"max=6"`
}
type BooleanOptions struct {
	Presentation string `json:"presentation" ui:"enum=checkbox|switch"`
}
type Choice struct {
	Value string     `json:"value" ui:"minlen=1;maxlen=128"`
	Label ui.Message `json:"label"`
}
type ChoiceOptions struct {
	Choices  []Choice `json:"choices" ui:"minlen=1;maxlen=256"`
	Multiple bool     `json:"multiple"`
}
type DateOptions struct {
	Kind string `json:"kind" ui:"enum=date|datetime-local|time"`
}
type ReferenceOptions struct {
	Choices    []Choice `json:"choices" ui:"maxlen=256"`
	Searchable bool     `json:"searchable"`
}
type FileOptions struct {
	Accept   string `json:"accept" ui:"enum=any|image|pdf"`
	Multiple bool   `json:"multiple"`
}
type FileValue struct {
	Name      string `json:"name" ui:"minlen=1;maxlen=255"`
	MediaType string `json:"mediaType" ui:"maxlen=127"`
	Size      uint64 `json:"size" ui:"max=9007199254740991"`
	Key       string `json:"key" ui:"minlen=1;maxlen=256"`
}
type MoneyOptions struct {
	Currency       string `json:"currency" ui:"pattern=^[A-Z]{3}$"`
	FractionDigits uint8  `json:"fractionDigits" ui:"max=6"`
}
type DocumentOptions struct {
	Maximum uint32 `json:"maximum" ui:"min=1;max=100000"`
}
type DocumentValue struct {
	Text string `json:"text" ui:"maxlen=100000"`
}
type RegionalOptions struct {
	Automatic bool `json:"automatic"`
}
type RegionalValue struct {
	Language     string `json:"language"`
	TimeZone     string `json:"time_zone"`
	DateFormat   string `json:"date_format"`
	NumberFormat string `json:"number_format"`
	WeekStart    string `json:"week_start"`
}
type CustomDefinition struct {
	Key      string     `json:"key" ui:"pattern=^[a-z][a-z0-9_]{0,63}$"`
	Label    ui.Message `json:"label"`
	Kind     string     `json:"kind" ui:"enum=text|email|phone|number|date|choice|yesno"`
	Required bool       `json:"required"`
	Maximum  uint32     `json:"maximum" ui:"min=1;max=10000"`
	Choices  []Choice   `json:"choices" ui:"maxlen=256"`
}
type CustomSection struct {
	Key    string     `json:"key" ui:"pattern=^[a-z][a-z0-9_]{0,63}$"`
	Title  ui.Message `json:"title"`
	Fields []string   `json:"fields" ui:"minlen=1;maxlen=100"`
}
type CustomOptions struct {
	Fields   []CustomDefinition `json:"fields" ui:"minlen=1;maxlen=100"`
	Sections []CustomSection    `json:"sections" ui:"maxlen=32"`
}
type CustomAnswer struct {
	Key   string `json:"key" ui:"pattern=^[a-z][a-z0-9_]{0,63}$"`
	Value string `json:"value" ui:"maxlen=10000"`
}
type CustomValue struct {
	Answers []CustomAnswer `json:"answers" ui:"maxlen=100"`
}

func checkChoices(choices []Choice) error {
	seen := map[string]bool{}
	for _, choice := range choices {
		if seen[choice.Value] || choice.Label.Key == "" {
			return fmt.Errorf("choice %q requires a unique value and a label", choice.Value)
		}
		seen[choice.Value] = true
	}
	return nil
}
func checkCustom(o CustomOptions) error {
	fields := map[string]bool{}
	for _, f := range o.Fields {
		if fields[f.Key] || f.Key == "constructor" || f.Key == "prototype" || f.Label.Key == "" {
			return fmt.Errorf("invalid or duplicate custom field %q", f.Key)
		}
		if (len(f.Choices) > 0) != (f.Kind == "choice") {
			return fmt.Errorf("field %q choice list conflicts with its kind", f.Key)
		}
		if err := checkChoices(f.Choices); err != nil {
			return err
		}
		fields[f.Key] = true
	}
	sections, assigned := map[string]bool{}, map[string]bool{}
	for _, section := range o.Sections {
		if sections[section.Key] || section.Key == "constructor" || section.Key == "prototype" || section.Title.Key == "" {
			return fmt.Errorf("invalid or duplicate custom section %q", section.Key)
		}
		sections[section.Key] = true
		for _, key := range section.Fields {
			if !fields[key] || assigned[key] {
				return fmt.Errorf("unknown or repeated section field %q", key)
			}
			assigned[key] = true
		}
	}
	return nil
}
func field[O any](id string, kinds ...ui.ValueKind) ui.TypeSpec[O] {
	return ui.TypeSpec[O]{Ref: ref("field." + id), Family: ui.FieldFamily, Accepts: kinds}
}
func choiceType(name string, many bool) ui.Type[ChoiceOptions] {
	spec := field[ChoiceOptions](name, ui.StringValue)
	if many {
		spec.Cardinality = ui.ManyObjects
	}
	spec.Validate = func(o ChoiceOptions) error {
		if o.Multiple != many {
			return fmt.Errorf("multiple must match renderer cardinality")
		}
		return checkChoices(o.Choices)
	}
	return ui.DefineType(spec)
}
func fileType(name string, many bool) ui.Type[FileOptions] {
	spec := field[FileOptions](name, ui.FileValue)
	if many {
		spec.Cardinality = ui.ManyObjects
	}
	spec.Validate = func(o FileOptions) error {
		if o.Multiple != many {
			return fmt.Errorf("multiple must match renderer cardinality")
		}
		return nil
	}
	return ui.DefineType(spec)
}

var (
	Text   = ui.DefineType(field[TextOptions]("text", ui.StringValue))
	Secret = ui.DefineType(ui.TypeSpec[SecretOptions]{Ref: ref("field.secret"), Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.StringValue}, Secret: true})
	Number = ui.DefineType(ui.TypeSpec[NumberOptions]{
		Ref:     ref("field.number"),
		Family:  ui.FieldFamily,
		Accepts: []ui.ValueKind{ui.IntegerValue, ui.DecimalValue},
		Validate: func(o NumberOptions) error {
			if o.Minimum != nil && o.Maximum != nil && *o.Minimum > *o.Maximum {
				return fmt.Errorf("minimum exceeds maximum")
			}
			if o.Integer && o.FractionDigits != 0 {
				return fmt.Errorf("integer cannot have fractional digits")
			}
			return nil
		},
	})
	Boolean     = ui.DefineType(field[BooleanOptions]("boolean", ui.BooleanValue))
	ChoiceField = choiceType("choice", false)
	MultiChoice = choiceType("multichoice", true)
	Date        = ui.DefineType(field[DateOptions]("date", ui.DateValue, ui.DateTimeValue, ui.StringValue))
	Reference   = ui.DefineType(ui.TypeSpec[ReferenceOptions]{
		Ref:      ref("field.reference"),
		Family:   ui.FieldFamily,
		Accepts:  []ui.ValueKind{ui.ReferenceValue},
		Validate: func(o ReferenceOptions) error { return checkChoices(o.Choices) },
	})
	File      = fileType("file", false)
	MultiFile = fileType("multifile", true)
	Money     = ui.DefineType(field[MoneyOptions]("money", ui.MoneyValue))
	Document  = ui.DefineType(field[DocumentOptions]("document", ui.DocumentValue))
	Regional  = ui.DefineType(field[RegionalOptions]("regional", ui.DocumentValue))
	Custom    = ui.DefineType(ui.TypeSpec[CustomOptions]{Ref: ref("field.custom"), Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.DocumentValue}, Validate: checkCustom})
)
