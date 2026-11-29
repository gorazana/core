package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
)

func rewritePart(t *testing.T, data []byte, name, content string) []byte {
	t.Helper()
	src, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	z := zip.NewWriter(&dst)
	for _, f := range src.File {
		w, err := z.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == name {
			if _, err := io.WriteString(w, content); err != nil {
				t.Fatal(err)
			}
		} else {
			r, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			_, err = io.Copy(w, r)
			r.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return dst.Bytes()
}

func TestReadFirstSheetAndRejectFormula(t *testing.T) {
	book, err := WriteSheets([]Sheet{
		{Name: "Data", Rows: [][]Cell{Text("Name *", "Email"), Text("Example", "person@example.test"), {}, Text("Ada", "ada@example.test")}},
		{Name: "Instructions", Rows: [][]Cell{Text("Only read Data")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(part(t, book, "xl/workbook.xml"), "Instructions") {
		t.Fatal("missing instructions sheet")
	}
	limits := ReadLimits{Rows: 3, Columns: 2, CellBytes: 80}
	got, err := ReadFirst(book, limits)
	want := []ReadRow{{1, []string{"Name *", "Email"}}, {2, []string{"Example", "person@example.test"}}, {4, []string{"Ada", "ada@example.test"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("rows = %+v, %v", got, err)
	}
	for _, limit := range []ReadLimits{{2, 2, 80}, {3, 1, 80}, {3, 2, 4}} {
		if _, err := ReadFirst(book, limit); !errors.Is(err, ErrInvalidWorkbook) {
			t.Fatalf("limit %+v accepted: %v", limit, err)
		}
	}
	sheet := part(t, book, "xl/worksheets/sheet1.xml")
	formula := strings.Replace(sheet, `<c r="A2" t="inlineStr"><is><t xml:space="preserve">Example</t></is></c>`, `<c r="A2"><f>1+1</f><v>2</v></c>`, 1)
	if formula == sheet {
		t.Fatal("fixture formula not inserted")
	}
	if _, err := ReadFirst(rewritePart(t, book, "xl/worksheets/sheet1.xml", formula), limits); !errors.Is(err, ErrInvalidWorkbook) {
		t.Fatalf("formula accepted: %v", err)
	}
}
