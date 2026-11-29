package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
)

// ErrInvalidWorkbook is returned for unsupported or unsafe workbook content.
var ErrInvalidWorkbook = errors.New("invalid spreadsheet workbook")

// ReadLimits bounds expanded XML, physical cells and rows before conversion.
type ReadLimits struct {
	Rows, Columns, CellBytes int
}
type ReadRow struct {
	Number int
	Values []string
}

const maxArchiveExpanded = 32 << 20

type richText struct {
	Text string `xml:"t"`
	Runs []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t richText) value() string {
	var out strings.Builder
	out.WriteString(t.Text)
	for _, run := range t.Runs {
		out.WriteString(run.Text)
	}
	return out.String()
}

type workbookXML struct {
	Sheets []struct {
		ID string `xml:"id,attr"`
	} `xml:"sheets>sheet"`
}
type relationshipsXML struct {
	Relationships []struct {
		ID         string `xml:"Id,attr"`
		Type       string `xml:"Type,attr"`
		Target     string `xml:"Target,attr"`
		TargetMode string `xml:"TargetMode,attr"`
	} `xml:"Relationship"`
}

func checkedXML(raw []byte, out any) error {
	upper := bytes.ToUpper(raw)
	if bytes.Contains(upper, []byte("<!DOCTYPE")) || bytes.Contains(upper, []byte("<!ENTITY")) {
		return ErrInvalidWorkbook
	}
	if err := xml.Unmarshal(raw, out); err != nil {
		return ErrInvalidWorkbook
	}
	return nil
}

// ReadFirst reads the first declared worksheet only. Text, shared strings,
// booleans and numeric values are supported; formulas and external links
// are refused, never evaluated. Styles are not interpreted (use text for
// civil dates and identifier columns). No archive entry is extracted.
func ReadFirst(data []byte, limits ReadLimits) ([]ReadRow, error) {
	if limits.Rows <= 0 || limits.Columns <= 0 || limits.CellBytes <= 0 {
		return nil, ErrInvalidWorkbook
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(archive.File) > 256 {
		return nil, ErrInvalidWorkbook
	}
	parts := map[string]*zip.File{}
	var size uint64
	for _, f := range archive.File {
		name := f.Name
		if strings.HasSuffix(name, "/") {
			continue
		}
		if name == "" || name != path.Clean(name) || strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || strings.Contains(name, "\\") || parts[name] != nil {
			return nil, ErrInvalidWorkbook
		}
		lower := strings.ToLower(name)
		if strings.Contains(lower, "vbaproject") || strings.HasPrefix(lower, "xl/externallinks/") {
			return nil, ErrInvalidWorkbook
		}
		if f.UncompressedSize64 > maxArchiveExpanded || size > maxArchiveExpanded-f.UncompressedSize64 {
			return nil, ErrInvalidWorkbook
		}
		size += f.UncompressedSize64
		parts[name] = f
	}
	read := func(name string) ([]byte, error) {
		f := parts[name]
		if f == nil {
			return nil, ErrInvalidWorkbook
		}
		r, err := f.Open()
		if err != nil {
			return nil, ErrInvalidWorkbook
		}
		defer r.Close()
		b, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
		if err != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, ErrInvalidWorkbook
		}
		return b, nil
	}
	var book workbookXML
	raw, err := read("xl/workbook.xml")
	if err != nil || checkedXML(raw, &book) != nil || len(book.Sheets) == 0 {
		return nil, ErrInvalidWorkbook
	}
	var rel relationshipsXML
	raw, err = read("xl/_rels/workbook.xml.rels")
	if err != nil || checkedXML(raw, &rel) != nil {
		return nil, ErrInvalidWorkbook
	}
	var sheet, sharedPart string
	for _, link := range rel.Relationships {
		if link.TargetMode != "" && link.TargetMode != "Internal" {
			return nil, ErrInvalidWorkbook
		}
		target := path.Clean(path.Join("xl", link.Target))
		if strings.HasPrefix(link.Target, "/") {
			target = path.Clean(strings.TrimPrefix(link.Target, "/"))
		}
		if !strings.HasPrefix(target, "xl/") || strings.Contains(link.Target, "\\") || strings.Contains(link.Target, ":") {
			return nil, ErrInvalidWorkbook
		}
		if link.ID == book.Sheets[0].ID && strings.HasSuffix(link.Type, "/worksheet") {
			sheet = target
		}
		if strings.HasSuffix(link.Type, "/sharedStrings") {
			sharedPart = target
		}
	}
	if !strings.HasPrefix(sheet, "xl/worksheets/") {
		return nil, ErrInvalidWorkbook
	}
	var shared []richText
	if sharedPart != "" {
		raw, err = read(sharedPart)
		var table struct {
			Items []richText `xml:"si"`
		}
		if err != nil || checkedXML(raw, &table) != nil || len(table.Items) > 200000 {
			return nil, ErrInvalidWorkbook
		}
		shared = table.Items
	}
	raw, err = read(sheet)
	if err != nil {
		return nil, err
	}
	upper := bytes.ToUpper(raw)
	if bytes.Contains(upper, []byte("<!DOCTYPE")) || bytes.Contains(upper, []byte("<!ENTITY")) {
		return nil, ErrInvalidWorkbook
	}
	decoder := xml.NewDecoder(bytes.NewReader(raw))
	type cellXML struct {
		Reference string   `xml:"r,attr"`
		Type      string   `xml:"t,attr"`
		Formula   *string  `xml:"f"`
		Value     string   `xml:"v"`
		Inline    richText `xml:"is"`
	}
	rows := []ReadRow{}
	last := 0
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, ErrInvalidWorkbook
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "row" {
			continue
		}
		var row struct {
			Number int       `xml:"r,attr"`
			Cells  []cellXML `xml:"c"`
		}
		if decoder.DecodeElement(&row, &start) != nil || len(row.Cells) > limits.Columns {
			return nil, ErrInvalidWorkbook
		}
		if row.Number == 0 {
			row.Number = last + 1
		}
		if row.Number <= last || row.Number > 1048576 {
			return nil, ErrInvalidWorkbook
		}
		last = row.Number
		values := make([]string, 0, limits.Columns)
		previous := -1
		for _, c := range row.Cells {
			column := previous + 1
			if c.Reference != "" {
				column = 0
				i := 0
				for i < len(c.Reference) && c.Reference[i] >= 'A' && c.Reference[i] <= 'Z' {
					column = column*26 + int(c.Reference[i]-'A'+1)
					if column > limits.Columns {
						return nil, ErrInvalidWorkbook
					}
					i++
				}
				n, err := strconv.Atoi(c.Reference[i:])
				if i == 0 || err != nil || n != row.Number {
					return nil, ErrInvalidWorkbook
				}
				column--
			}
			if column <= previous || column >= limits.Columns || c.Formula != nil {
				return nil, ErrInvalidWorkbook
			}
			previous = column
			value := c.Value
			switch c.Type {
			case "inlineStr":
				value = c.Inline.value()
			case "s":
				n, err := strconv.Atoi(c.Value)
				if err != nil || n < 0 || n >= len(shared) {
					return nil, ErrInvalidWorkbook
				}
				value = shared[n].value()
			case "", "n", "str", "b", "d":
			default:
				return nil, ErrInvalidWorkbook
			}
			if len(value) > limits.CellBytes {
				return nil, ErrInvalidWorkbook
			}
			for len(values) <= column {
				values = append(values, "")
			}
			values[column] = value
		}
		nonempty := false
		for _, value := range values {
			if strings.TrimSpace(value) != "" {
				nonempty = true
				break
			}
		}
		if !nonempty {
			continue
		}
		if len(rows) >= limits.Rows {
			return nil, ErrInvalidWorkbook
		}
		rows = append(rows, ReadRow{Number: row.Number, Values: values})
	}
	if len(rows) == 0 {
		return nil, ErrInvalidWorkbook
	}
	return rows, nil
}
