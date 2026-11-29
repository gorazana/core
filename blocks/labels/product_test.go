package labels

import (
	"strings"
	"testing"
)

func TestProductDecodeValueAndEncode(t *testing.T) {
	raw := `{"schema":1,"profile":"education","variant":"day","labels":{
		"participants.labels.participant":{"en":"Pupil | Pupils","fr":"Élève | Élèves"},
		"pipelines.labels.payer":{"en":"Fee Payer"}}}`
	product, err := DecodeProduct([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	value, ok := product.Value("participants.labels.participant")
	if !ok {
		t.Fatal("participant has no product words")
	}
	if forms, _ := value.Forms("fr-FR"); forms != (Forms{One: "Élève", Other: "Élèves"}) {
		t.Fatalf("fr forms %+v", forms)
	}
	payer, _ := product.Value("pipelines.labels.payer")
	if forms, _ := payer.Forms("en"); forms != (Forms{One: "Fee Payer", Other: "Fee Payer"}) {
		t.Fatalf("single form %+v", forms)
	}
	if _, ok := payer.Forms("fr"); ok {
		t.Fatal("a locale the file does not name has no product words")
	}
	if _, ok := product.Value("people.labels.worker"); ok {
		t.Fatal("an unnamed key has no product words")
	}
	encoded, err := product.Encode()
	if err != nil {
		t.Fatal(err)
	}
	again, err := DecodeProduct(encoded)
	if err != nil || len(again.Labels) != 2 || !strings.Contains(string(encoded), "Élève") {
		t.Fatalf("round trip: %v %s", err, encoded)
	}
}

func TestProductRejectsInvalidFiles(t *testing.T) {
	for name, raw := range map[string]string{
		"schema":  `{"schema":2,"labels":{}}`,
		"key":     `{"schema":1,"labels":{"participant":{"en":"Pupil"}}}`,
		"value":   `{"schema":1,"labels":{"a.labels.b":{"en":"A | B | C"}}}`,
		"locale":  `{"schema":1,"labels":{"a.labels.b":{"EN":"A"}}}`,
		"unknown": `{"schema":1,"labels":{},"extra":true}`,
	} {
		if _, err := DecodeProduct([]byte(raw)); err == nil {
			t.Errorf("%s: accepted %s", name, raw)
		}
	}
	if product, err := DecodeProduct(nil); err != nil || len(product.Labels) != 0 {
		t.Fatalf("empty file: %v", err)
	}
}

func TestProductMergeKeepsTheDevelopersWords(t *testing.T) {
	product := Product{Schema: ProductSchema, Labels: map[string]map[string]string{"a.labels.b": {"en": "Mine"}}}
	added := product.Merge(map[string]map[string]string{"a.labels.b": {"en": "Profile"}, "a.labels.c": {"en": "New"}})
	if len(added) != 1 || added[0] != "a.labels.c" || product.Labels["a.labels.b"]["en"] != "Mine" {
		t.Fatalf("merge: %v %+v", added, product.Labels)
	}
}

func TestIsFormKey(t *testing.T) {
	for key, want := range map[string]bool{
		"participants.labels.participant.one": true, "receivables.labels.customer.other": true,
		"participants.labels.participant": false, "participants.title": false, "participants.labels.one": false, "participants.add.one": false,
	} {
		if IsFormKey(key) != want {
			t.Errorf("IsFormKey(%q) = %v", key, !want)
		}
	}
}

// P3: a word may hold ":" or ";": in the product file as plain text, in a
// label setting escaped with a backslash; the canonical text escapes them.
func TestWordsMayHoldColonsAndSemicolons(t *testing.T) {
	product, err := DecodeProduct([]byte(`{"schema":1,"labels":{"a.labels.b":{"en":"Gift Aid: UK | Gift Aid: UK","fr":"Don; legs | Dons; legs"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	value, _ := product.Value("a.labels.b")
	if f, _ := value.Forms("en"); f.One != "Gift Aid: UK" {
		t.Fatalf("en = %+v", f)
	}
	if f, _ := value.Forms("fr"); f.Other != "Dons; legs" {
		t.Fatalf("fr = %+v", f)
	}
	parsed, err := Parse(`en: Gift Aid\: UK | Gift Aid\: UK; fr: Don\; legs \| plus | Dons`)
	if err != nil {
		t.Fatal(err)
	}
	if f, _ := parsed.Forms("en"); f.One != "Gift Aid: UK" {
		t.Fatalf("escaped colon = %+v", f)
	}
	if f, _ := parsed.Forms("fr"); f.One != "Don; legs | plus" || f.Other != "Dons" {
		t.Fatalf("escaped semicolon and bar = %+v", f)
	}
	again, err := Parse(parsed.String())
	if err != nil || again.String() != parsed.String() {
		t.Fatalf("canonical text %q does not read back: %v", parsed.String(), err)
	}
	if _, err := Parse("Gift Aid: UK"); err == nil {
		t.Fatal("an unescaped colon read as a locale was accepted")
	}
}
