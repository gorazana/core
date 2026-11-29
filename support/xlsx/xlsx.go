// Package xlsx writes an Office Open XML workbook from a table of
// cells. Text cells are inline strings and numeric cells are numbers: no
// cell is ever a formula, so exported text cannot run in a spreadsheet. A
// text cell longer than a spreadsheet holds (MaxCellText) is cut and ends
// with the visible marker Truncated, rather than refusing the whole file.
// It is the writer Reports introduced, shared from core so Data exports
// produce the same files (Reports may delegate to it unchanged).
package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// MediaType is the workbook's content type.
const MediaType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

// MaxCellText is the most characters a spreadsheet cell holds; Excel
// repairs a workbook with a longer cell.
const MaxCellText = 32767

// Truncated ends a text cell that was cut at MaxCellText, so the cut is
// visible in the spreadsheet.
const Truncated = "… [truncated]"

// fit cuts text longer than MaxCellText (counted in UTF-16 units, as
// spreadsheets count) and ends it with Truncated.
func fit(text string) string {
	if len(text) <= MaxCellText/3 {
		return text // at most 3 bytes per UTF-16 unit
	}
	units := 0
	for _, r := range text {
		units += utf16Len(r)
	}
	if units <= MaxCellText {
		return text
	}
	limit := MaxCellText - len([]rune(Truncated))
	units = 0
	for i, r := range text {
		if units+utf16Len(r) > limit {
			return text[:i] + Truncated
		}
		units += utf16Len(r)
	}
	return text
}

func utf16Len(r rune) int {
	if r >= 0x10000 {
		return 2
	}
	return 1
}

// Cell is one value. A Numeric cell whose Value parses as a finite number
// is written as a number; every other cell is text.
type Cell struct {
	Value   string
	Numeric bool
}

// Text returns a row of text cells.
func Text(values ...string) []Cell {
	row := make([]Cell, len(values))
	for i, v := range values {
		row[i] = Cell{Value: v}
	}
	return row
}

// SheetName cleans a sheet name: characters a workbook refuses are removed
// and it is cut to 31 characters; empty, it is fallback.
func SheetName(name, fallback string) string {
	name = strings.TrimSpace(strings.NewReplacer("[", "", "]", "", ":", "", "*", "", "?", "", "/", "", `\`, "").Replace(name))
	if name == "" {
		name = fallback
	}
	if r := []rune(name); len(r) > 31 {
		name = string(r[:31])
	}
	return name
}

func number(v string) (float64, bool) {
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}

// ColumnName is the column letter of a zero-based index (0 → A, 26 → AA).
func ColumnName(i int) string {
	name := ""
	for i++; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name
}

func escape(v string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(v))
	return b.String()
}

// Sheet is one named worksheet. All cells are values, never formulas.
type Sheet struct {
	Name string
	Rows [][]Cell
}

// Write preserves the single-sheet writer API.
func Write(sheet string, rows [][]Cell) ([]byte, error) {
	return WriteSheets([]Sheet{{Name: sheet, Rows: rows}})
}

// WriteSheets writes a workbook of independently named worksheets.
func WriteSheets(sheets []Sheet) ([]byte, error) {
	if len(sheets) == 0 || len(sheets) > 100 {
		return nil, fmt.Errorf("invalid worksheet count")
	}
	const declaration = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	const mainNS = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	const relNS = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	const packageNS = "http://schemas.openxmlformats.org/package/2006/relationships"
	type part struct{ name, body string }
	files := []part{{"_rels/.rels", declaration + `<Relationships xmlns="` + packageNS + `"><Relationship Id="rId1" Type="` + relNS + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`}}
	var types, book, relations strings.Builder
	types.WriteString(declaration + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	book.WriteString(declaration + `<workbook xmlns="` + mainNS + `" xmlns:r="` + relNS + `"><sheets>`)
	relations.WriteString(declaration + `<Relationships xmlns="` + packageNS + `">`)
	seen := map[string]bool{}
	for i, sheet := range sheets {
		n := i + 1
		name := SheetName(sheet.Name, "Sheet"+strconv.Itoa(n))
		if seen[strings.ToLower(name)] {
			return nil, fmt.Errorf("duplicate worksheet name")
		}
		seen[strings.ToLower(name)] = true
		fmt.Fprintf(&types, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, n)
		fmt.Fprintf(&book, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escape(name), n, n)
		fmt.Fprintf(&relations, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, n, relNS, n)
		var data strings.Builder
		data.WriteString(declaration + `<worksheet xmlns="` + mainNS + `"><sheetData>`)
		for r, row := range sheet.Rows {
			fmt.Fprintf(&data, `<row r="%d">`, r+1)
			for c, cell := range row {
				ref := ColumnName(c) + strconv.Itoa(r+1)
				if f, ok := number(cell.Value); ok && cell.Numeric {
					fmt.Fprintf(&data, `<c r="%s"><v>%s</v></c>`, ref, strconv.FormatFloat(f, 'f', -1, 64))
					continue
				}
				fmt.Fprintf(&data, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, escape(fit(cell.Value)))
			}
			data.WriteString("</row>")
		}
		data.WriteString("</sheetData></worksheet>")
		files = append(files, part{fmt.Sprintf("xl/worksheets/sheet%d.xml", n), data.String()})
	}
	types.WriteString("</Types>")
	book.WriteString("</sheets></workbook>")
	relations.WriteString("</Relationships>")
	files = append(files, part{"[Content_Types].xml", types.String()}, part{"xl/workbook.xml", book.String()}, part{"xl/_rels/workbook.xml.rels", relations.String()})
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for _, f := range files {
		w, err := archive.Create(f.name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(f.body)); err != nil {
			return nil, err
		}
	}
	if err := archive.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
