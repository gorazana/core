package fields

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/rules"
)

func ptr(f float64) *float64 { return &f }

// application is a synthetic application form: a public section, a
// conditional question, a staff-only field and a restricted section.
func application() Form {
	return Form{Version: Version,
		Fields: []Field{
			{Key: "full_name", Type: TypeText, Label: "Full name", Required: true, Public: true, MaxLength: 80},
			{Key: "email", Type: TypeEmail, Label: "Email", Public: true},
			{Key: "phone", Type: TypePhone, Label: "Phone", Public: true},
			{Key: "birth_date", Type: TypeDate, Label: "Date of birth", Public: true, Sensitive: true},
			{Key: "siblings", Type: TypeNumber, Label: "Siblings at the school", Public: true, Min: ptr(0), Max: ptr(10)},
			{Key: "transferring", Type: TypeYesNo, Label: "Transferring from another school?", Public: true, Required: true},
			{Key: "previous_school", Type: TypeText, Label: "Previous school", Public: true, Required: true,
				ShowWhen: &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "form.transferring", Op: rules.OpEq, Value: "true"}}}},
			{Key: "level", Type: TypeChoice, Label: "Level", Public: true, Choices: []Choice{{Value: "year_1", Label: "Year 1"}, {Value: "year_2", Label: "Year 2"}}},
			{Key: "officer_note", Type: TypeText, Label: "Officer note"},
			{Key: "safeguarding", Type: TypeText, Label: "Safeguarding concerns", Public: true},
		},
		Sections: []Section{
			{Key: "about", Title: "About the applicant", Fields: []string{"full_name", "email", "phone", "birth_date", "siblings"}},
			{Key: "history", Title: "History", Fields: []string{"transferring", "previous_school", "level"}},
			{Key: "office", Title: "Office use", Fields: []string{"officer_note"}},
			{Key: "screening", Title: "Screening", Restricted: true, Fields: []string{"safeguarding"}},
		},
	}
}

func TestFormRoundTripsAndValidates(t *testing.T) {
	form := application()
	if p := form.Validate(); len(p) != 0 {
		t.Fatal(p)
	}
	data, err := form.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(data)
	if err != nil || len(back.Fields) != 10 || back.Fields[6].ShowWhen == nil || *back.Fields[4].Max != 10 {
		t.Fatalf("round trip: %v", err)
	}
	for _, bad := range []string{`{"version":2,"fields":[],"sections":[]}`, `{"version":1,"fields":[],"sections":[],"x":1}`, `{"version":1,"fields":[]} []`, `[`} {
		if _, err := Parse([]byte(bad)); !errors.Is(err, ErrInvalidJSON) {
			t.Errorf("Parse(%s) = %v", bad, err)
		}
	}
	order := []string{}
	for _, f := range form.Ordered() {
		order = append(order, f.Key)
	}
	if order[5] != "transferring" || order[9] != "safeguarding" {
		t.Fatalf("order %v", order)
	}
}

func TestValidateReportsFormProblems(t *testing.T) {
	form := Form{Version: Version,
		Fields: []Field{
			{Key: "Name", Type: TypeText, Label: "x"},                                    // key
			{Key: "a", Type: TypeText, Label: ""},                                        // label
			{Key: "a", Type: TypeText, Label: "dup"},                                     // duplicate
			{Key: "b", Type: "money", Label: "b"},                                        // type
			{Key: "c", Type: TypeChoice, Label: "c"},                                     // choices
			{Key: "d", Type: TypeText, Label: "d", Choices: []Choice{{"x", "X"}}},        // choices
			{Key: "e", Type: TypeNumber, Label: "e", MaxLength: 5},                       // max_length
			{Key: "f", Type: TypeNumber, Label: "f", Min: ptr(5), Max: ptr(1)},           // range
			{Key: "g", Type: TypeText, Label: "g", Min: ptr(1)},                          // range
			{Key: "h", Type: TypeText, Label: "h"},                                       // placement (twice)
			{Key: "i", Type: TypeText, Label: "i", Help: strings.Repeat("x", MaxHelp+1)}, // help, placement (none)
		},
		Sections: []Section{
			{Key: "s", Title: "S", Fields: []string{"a", "b", "c", "d", "e", "f", "g", "h", "Name"}},
			{Key: "s", Title: "", Fields: []string{"h", "zz"}},
			{Key: "t", Title: "T"},
		},
	}
	var codes []string
	for _, p := range form.Validate() {
		codes = append(codes, p.Path+"="+p.Code)
	}
	want := []string{"fields[0]=key", "fields[1]=label", "fields[2]=duplicate", "fields[3]=type", "fields[4]=choices", "fields[5]=choices",
		"fields[6]=max_length", "fields[7]=range", "fields[8]=range", "fields[10]=help",
		"sections[1]=duplicate", "sections[1]=label", "sections[1]=section", "sections[2]=section",
		"fields[9]=placement", "fields[10]=placement"}
	if strings.Join(codes, " ") != strings.Join(want, " ") {
		t.Fatalf("codes\n got %v\nwant %v", codes, want)
	}
}

func TestShowWhenUsesOnlyEarlierReadableAnswers(t *testing.T) {
	later := application()
	// The first field depends on a later one.
	later.Fields[0].ShowWhen = &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "form.transferring", Op: rules.OpEq, Value: "true"}}}
	if p := later.Validate(); len(p) != 1 || p[0].Code != ProblemShowWhen || !strings.Contains(p[0].Detail, rules.ProblemFactUnknown) {
		t.Fatalf("later: %v", p)
	}
	secret := application()
	// Encrypted answers are never facts, so they cannot drive visibility.
	secret.Fields[6].ShowWhen = &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "form.birth_date", Op: rules.OpPresent}}}
	if p := secret.Validate(); len(p) != 1 || p[0].Code != ProblemShowWhen {
		t.Fatalf("encrypted: %v", p)
	}
	external := application()
	external.Fields[6].ShowWhen = &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "receivables.item.paid", Op: rules.OpPresent}}}
	if p := external.Validate(); len(p) != 1 {
		t.Fatalf("external: %v", p)
	}
	typed := application()
	typed.Fields[6].ShowWhen = &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "form.siblings", Op: rules.OpGt, Value: "many"}}}
	if p := typed.Validate(); len(p) != 1 {
		t.Fatalf("typed: %v", p)
	}
}

func TestAudiencesAndEncryption(t *testing.T) {
	form := application()
	if !form.CanSee("full_name", Respondent) || form.CanSee("officer_note", Respondent) || !form.CanSee("officer_note", Staff) {
		t.Fatal("respondent and staff")
	}
	if !form.CanSee("safeguarding", Respondent) || form.CanSee("safeguarding", Staff) || !form.CanSee("safeguarding", RestrictedReader) {
		t.Fatal("restricted section: the respondent answers it, staff cannot read it")
	}
	if form.CanSee("nope", RestrictedReader) || form.CanSee("full_name", "visitor") {
		t.Fatal("unknown key or audience")
	}
	if !form.IsEncrypted("birth_date") || !form.IsEncrypted("safeguarding") || form.IsEncrypted("full_name") || !form.IsRestricted("safeguarding") {
		t.Fatal("encryption")
	}
	public := form.ForAudience(Respondent)
	if len(public.Fields) != 9 || len(public.Sections) != 3 || public.Sections[2].Key != "screening" {
		t.Fatalf("respondent form: %+v", public.Sections)
	}
	staff := form.ForAudience(Staff)
	if _, ok := staff.Field("safeguarding"); ok || len(staff.Sections) != 3 {
		t.Fatal("staff form shows restricted answers")
	}
	keys := []string{}
	for _, f := range form.Facts() {
		keys = append(keys, f.Key)
	}
	if slices.Contains(keys, "form.birth_date") || slices.Contains(keys, "form.safeguarding") || !slices.Contains(keys, "form.level") {
		t.Fatalf("facts %v", keys)
	}
}

func TestCleanValidatesForTheAudience(t *testing.T) {
	form := application()
	values, errs := form.Clean(map[string]string{
		"full_name":    "  Ada Example ",
		"email":        "ADA@Example.TEST",
		"phone":        "+237 6 00 00 00 00",
		"birth_date":   "2016-04-01",
		"siblings":     "02",
		"transferring": "no",
		// Hidden: transferring is no; the answer is cleared, not required.
		"previous_school": "Old School",
		"level":           "year_2",
		// Not the respondent's to write.
		"officer_note": "injected",
		"unknown":      "x",
		"safeguarding": "none",
	}, Respondent)
	if errs != nil {
		t.Fatal(errs)
	}
	want := Values{"full_name": "Ada Example", "email": "ada@example.test", "phone": "+237 6 00 00 00 00", "birth_date": "2016-04-01",
		"siblings": "2", "transferring": "no", "previous_school": "", "level": "year_2", "safeguarding": "none"}
	if len(values) != len(want) {
		t.Fatalf("values %v", values)
	}
	for k, v := range want {
		if values[k] != v {
			t.Errorf("%s = %q, want %q", k, values[k], v)
		}
	}
	_, errs = form.Clean(map[string]string{"transferring": "yes", "email": "nope", "phone": "call me", "birth_date": "01/04/2016",
		"siblings": "11", "level": "year_9", "full_name": strings.Repeat("x", 81)}, Respondent)
	wantErrs := Errors{"full_name": ErrTooLong, "email": ErrEmail, "phone": ErrPhone, "birth_date": ErrDate, "siblings": ErrMax,
		"previous_school": ErrRequired, "level": ErrChoice}
	if len(errs) != len(wantErrs) {
		t.Fatalf("errors %v", errs)
	}
	for k, v := range wantErrs {
		if errs[k] != v {
			t.Errorf("%s: %q, want %q", k, errs[k], v)
		}
	}
	if _, errs := form.Clean(map[string]string{"full_name": "A", "transferring": "maybe", "siblings": "-1"}, Respondent); errs["transferring"] != ErrYesNo || errs["siblings"] != ErrMin {
		t.Fatal(errs)
	}
	staff, errs := form.Clean(map[string]string{"full_name": "A", "transferring": "no", "officer_note": "ok", "safeguarding": "x"}, Staff)
	if errs != nil || staff["officer_note"] != "ok" {
		t.Fatal(staff, errs)
	}
	if _, ok := staff["safeguarding"]; ok {
		t.Fatal("staff wrote a restricted answer")
	}
	if got := form.Visible(Values{"transferring": "yes"}, Respondent); !slices.Contains(got, "previous_school") || slices.Contains(got, "officer_note") {
		t.Fatalf("visible %v", got)
	}
	if got := form.Visible(Values{"transferring": "no"}, Respondent); slices.Contains(got, "previous_school") {
		t.Fatalf("visible %v", got)
	}
}

func TestSectionShowWhenAndFactValues(t *testing.T) {
	form := application()
	form.Sections[1].ShowWhen = &rules.Group{Join: rules.And, Conditions: []rules.Condition{{Fact: "form.siblings", Op: rules.OpGte, Value: "1"}}}
	if p := form.Validate(); len(p) != 0 {
		t.Fatal(p)
	}
	values, errs := form.Clean(map[string]string{"full_name": "A", "siblings": "0", "transferring": "maybe"}, Respondent)
	if errs != nil || values["transferring"] != "" {
		t.Fatalf("a hidden section is neither required nor validated: %v %v", values, errs)
	}
	facts := form.FactValues(Values{"transferring": "yes", "siblings": "2"})
	if facts["form.transferring"] != rules.Bool(true) || facts["form.siblings"] != rules.Text("2") || !facts["form.level"].Absent {
		t.Fatalf("facts %v", facts)
	}
	if _, ok := facts["form.birth_date"]; ok {
		t.Fatal("encrypted answer exposed as a fact")
	}
}

func TestTargets(t *testing.T) {
	if err := (Target{Key: "people.worker", Label: "people.labels.worker"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Target{{Key: "worker", Label: "x"}, {Key: "people.worker"}, {Key: "People.worker", Label: "x"}} {
		if bad.Validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if (Target{Key: "people.worker"}).Owner() != "people" {
		t.Fatal("owner")
	}
	if !ValidAudience(Staff) || ValidAudience("anyone") {
		t.Fatal("audience")
	}
}
