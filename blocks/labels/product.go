package labels

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// ProductSchema versions the product label file.
const ProductSchema = 1

// Product is the product's own words for generic nouns: the committed file
// config/labels.json, written by starter:init and module:add from an
// industry profile and edited by the product's developers. Its words are
// the product default of every organisation; the module catalogue applies
// only to nouns the file does not name.
//
// Labels maps a label key ("<module>.labels.<noun>") to its words by
// locale, each "One | Other" or a single form for both:
//
// The file is structured by locale, so a word may hold ":" or ";" as plain
// text; "|" separates the forms.
//
//	{"schema": 1, "profile": "education", "variant": "day",
//	 "labels": {"participants.labels.participant": {"en": "Pupil | Pupils", "fr": "Élève | Élèves"}}}
type Product struct {
	Schema  int                          `json:"schema"`
	Profile string                       `json:"profile,omitempty"`
	Variant string                       `json:"variant,omitempty"`
	Labels  map[string]map[string]string `json:"labels"`
}

// DecodeProduct reads and validates a product label file. Empty input is
// an empty product.
func DecodeProduct(raw []byte) (Product, error) {
	product := Product{Schema: ProductSchema, Labels: map[string]map[string]string{}}
	if len(bytes.TrimSpace(raw)) == 0 {
		return product, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&product); err != nil {
		return Product{}, fmt.Errorf("%w: product labels: %v", ErrValue, err)
	}
	if product.Labels == nil {
		product.Labels = map[string]map[string]string{}
	}
	return product, product.Validate()
}

// Validate checks the schema, every key and every value.
func (p Product) Validate() error {
	if p.Schema != ProductSchema {
		return fmt.Errorf("%w: product labels schema %d, want %d", ErrValue, p.Schema, ProductSchema)
	}
	for key := range p.Labels {
		if _, _, err := ParseKey(key); err != nil {
			return err
		}
		if _, err := p.value(key); err != nil {
			return fmt.Errorf("product label %s: %w", key, err)
		}
	}
	return nil
}

// Value is the product's words for a label key, when it names them.
func (p Product) Value(key string) (Value, bool) {
	value, err := p.value(key)
	return value, err == nil && len(value) > 0
}

func (p Product) value(key string) (Value, error) {
	value := Value{}
	for locale, text := range p.Labels[key] {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if !localePattern.MatchString(locale) {
			return nil, fmt.Errorf("%w: locale %q", ErrValue, locale)
		}
		if !utf8.ValidString(text) || strings.ContainsAny(text, "\n"+escapedRunes) {
			return nil, fmt.Errorf("%w: %q", ErrValue, text)
		}
		// The file is structured by locale, so ":" and ";" are plain text
		// in a word; "|" separates the singular from the plural.
		forms, err := parseForms(text)
		if err != nil {
			return nil, err
		}
		value[locale] = forms
	}
	return value, nil
}

// Merge adds the words of every key the product does not name yet and
// reports the keys added. Words already in the file (the developer's own)
// are never replaced.
func (p *Product) Merge(words map[string]map[string]string) []string {
	if p.Labels == nil {
		p.Labels = map[string]map[string]string{}
	}
	added := []string{}
	for _, key := range slices.Sorted(maps.Keys(words)) {
		if _, held := p.Labels[key]; held || len(words[key]) == 0 {
			continue
		}
		p.Labels[key] = maps.Clone(words[key])
		added = append(added, key)
	}
	return added
}

// Encode is the file's canonical text: indented JSON, sorted keys, final
// new line.
func (p Product) Encode() ([]byte, error) {
	if p.Schema == 0 {
		p.Schema = ProductSchema
	}
	if p.Labels == nil {
		p.Labels = map[string]map[string]string{}
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(p); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
