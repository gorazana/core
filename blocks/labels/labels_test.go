package labels

import (
	"errors"
	"testing"
)

func TestKeys(t *testing.T) {
	if Key("participants", "participant") != "participants.labels.participant" {
		t.Fatal("Key")
	}
	module, noun, err := ParseKey("receivables.labels.customer")
	if err != nil || module != "receivables" || noun != "customer" {
		t.Fatalf("ParseKey = %s %s %v", module, noun, err)
	}
	for _, bad := range []string{"receivables.customer", "Receivables.labels.customer", "receivables.labels.", "a.labels.b.c"} {
		if _, _, err := ParseKey(bad); !errors.Is(err, ErrKey) {
			t.Errorf("ParseKey(%q) accepted", bad)
		}
	}
}

func TestParseAndCanonicalText(t *testing.T) {
	if got, err := Normalise("fr: Payeur | Payeurs; en: Fee payer | Fee payers"); err != nil || got != "en: Fee payer | Fee payers; fr: Payeur | Payeurs" {
		t.Fatalf("Normalise = %q %v", got, err)
	}
	value, err := Parse(" fr: Élève | Élèves ;\n en:  Pupil|Pupils ")
	if err != nil {
		t.Fatal(err)
	}
	if value.String() != "en: Pupil | Pupils; fr: Élève | Élèves" {
		t.Fatalf("String = %q", value.String())
	}
	if got, _ := Normalise("Staff member | Staff members"); got != "Staff member | Staff members" {
		t.Fatalf("every-language form = %q", got)
	}
	if got, _ := Normalise("en: Staff"); got != "en: Staff | Staff" {
		t.Fatalf("one form = %q", got)
	}
	if got, err := Normalise(""); got != "" || err != nil {
		t.Fatal("empty text is an empty value")
	}
	for _, bad := range []string{"en: | Pupils", "english: Pupil", "en: A | B | C", "en: A; en: B", "en: {noun}", "Pupil: x | y"} {
		if _, err := Parse(bad); !errors.Is(err, ErrValue) {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
}

func TestFormsByLocale(t *testing.T) {
	value, _ := Parse("Applicant | Applicants; fr: Candidat | Candidats")
	if f, ok := value.Forms("fr-CM"); !ok || f.One != "Candidat" {
		t.Fatalf("fr-CM falls back to fr: %+v", f)
	}
	if f, ok := value.Forms("en-GB"); !ok || f.Other != "Applicants" {
		t.Fatalf("en-GB falls back to every language: %+v", f)
	}
	if _, ok := (Value{}).Forms("en"); ok {
		t.Fatal("an empty value has no forms")
	}
}

func TestPluralCategoriesEnglishAndFrench(t *testing.T) {
	forms := Forms{One: "pupil", Other: "pupils"}
	for _, c := range []struct {
		locale string
		count  int
		want   string
	}{{"en", 0, "pupils"}, {"en", 1, "pupil"}, {"en", 2, "pupils"}, {"fr", 0, "pupil"}, {"fr-CM", 1, "pupil"}, {"fr", 2, "pupils"}} {
		if got := forms.For(c.locale, c.count); got != c.want {
			t.Errorf("For(%s, %d) = %s want %s", c.locale, c.count, got, c.want)
		}
	}
}

func TestApplyAndHumanise(t *testing.T) {
	forms := Forms{One: "Fee payer", Other: "Fee payers"}
	if got := Apply("Add {noun} · All {nouns} · {count}", forms); got != "Add Fee payer · All Fee payers · {count}" {
		t.Fatalf("Apply = %q", got)
	}
	if got := Humanise("fee_payer"); got != (Forms{One: "Fee payer", Other: "Fee payers"}) {
		t.Fatalf("Humanise = %+v", got)
	}
}
