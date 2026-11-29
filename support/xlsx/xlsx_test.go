package xlsx

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func part(t *testing.T, data []byte, name string) string {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range archive.File {
		if f.Name == name {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			body, err := io.ReadAll(r)
			if err != nil {
				t.Fatal(err)
			}
			return string(body)
		}
	}
	t.Fatalf("%s missing", name)
	return ""
}

func TestWriteKeepsTextAsTextAndNumbersAsNumbers(t *testing.T) {
	data, err := Write("Fees: [2026]/*?", [][]Cell{
		Text("Name", "Amount"),
		{{Value: "=HYPERLINK(\"x\")"}, {Value: "12.5", Numeric: true}},
		{{Value: "<b>&"}, {Value: "n/a", Numeric: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	sheet := part(t, data, "xl/worksheets/sheet1.xml")
	for _, want := range []string{
		`<c r="A2" t="inlineStr"><is><t xml:space="preserve">=HYPERLINK(&#34;x&#34;)</t></is></c>`,
		`<c r="B2"><v>12.5</v></c>`,
		`<c r="A3" t="inlineStr"><is><t xml:space="preserve">&lt;b&gt;&amp;</t></is></c>`,
		`<c r="B3" t="inlineStr"><is><t xml:space="preserve">n/a</t></is></c>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %s:\n%s", want, sheet)
		}
	}
	if strings.Contains(sheet, "<f>") {
		t.Fatal("a cell became a formula")
	}
	if workbook := part(t, data, "xl/workbook.xml"); !strings.Contains(workbook, `name="Fees 2026"`) {
		t.Fatalf("sheet name not cleaned: %s", workbook)
	}
}

func TestSheetNameAndColumns(t *testing.T) {
	if got := SheetName("  ", "Report"); got != "Report" {
		t.Fatalf("fallback: %q", got)
	}
	if got := SheetName(strings.Repeat("é", 40), "x"); len([]rune(got)) != 31 {
		t.Fatalf("cut: %d runes", len([]rune(got)))
	}
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA"} {
		if got := ColumnName(i); got != want {
			t.Errorf("ColumnName(%d) = %s, want %s", i, got, want)
		}
	}
}

// P3: a cell longer than a spreadsheet holds is cut with a visible marker;
// shorter cells are untouched.
func TestLongCellsAreCutVisibly(t *testing.T) {
	long := strings.Repeat("é", MaxCellText+10)
	cut := fit(long)
	if !strings.HasSuffix(cut, Truncated) || len([]rune(cut)) != MaxCellText {
		t.Fatalf("cut to %d characters", len([]rune(cut)))
	}
	emoji := strings.Repeat("😀", MaxCellText/2+1) // two UTF-16 units each
	if units := len([]rune(fit(emoji))) - len([]rune(Truncated)); units*2+len([]rune(Truncated)) > MaxCellText {
		t.Fatalf("surrogate pairs counted as one: %d", units)
	}
	exact := strings.Repeat("a", MaxCellText)
	if fit(exact) != exact {
		t.Fatal("a cell at the limit is kept")
	}
	data, err := Write("s", [][]Cell{Text(long)})
	if err != nil || !strings.Contains(part(t, data, "xl/worksheets/sheet1.xml"), Truncated) {
		t.Fatalf("the workbook keeps the long cell: %v", err)
	}
}
