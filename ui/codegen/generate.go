// Package codegen emits concrete application wire contracts from an already
// validated UI registry. It does not load ORM structs or guess module files.
package codegen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"go/token"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/gorazana/core/ui"
)

type Spec struct {
	Package       string
	RuntimeImport string
	Registry      *ui.Registry
	// ResponseNames may override a page's generated, qualified response name.
	ResponseNames map[ui.PageID]string
}

type Output struct {
	Go         []byte
	TypeScript []byte
	Manifest   []byte
}

type shape struct {
	Kind      string           `json:"kind"`
	Name      string           `json:"name,omitempty"`
	Value     any              `json:"value,omitempty"`
	Fields    map[string]shape `json:"fields,omitempty"`
	Optional  []string         `json:"optional,omitempty"`
	Item      *shape           `json:"item,omitempty"`
	Members   []shape          `json:"members,omitempty"`
	Enum      []string         `json:"enum,omitempty"`
	Pattern   string           `json:"pattern,omitempty"`
	Integer   bool             `json:"integer,omitempty"`
	Unsigned  bool             `json:"unsigned,omitempty"`
	Minimum   *float64         `json:"minimum,omitempty"`
	Maximum   *float64         `json:"maximum,omitempty"`
	MinLength *uint64          `json:"minLength,omitempty"`
	MaxLength *uint64          `json:"maxLength,omitempty"`
	Length    *int             `json:"length,omitempty"`
}

func (s shape) MarshalJSON() ([]byte, error) {
	type plain shape
	data, err := json.Marshal(plain(s))
	if err != nil {
		return nil, err
	}
	var members map[string]json.RawMessage
	if err := json.Unmarshal(data, &members); err != nil {
		return nil, err
	}
	if s.Kind == "object" {
		if s.Fields == nil {
			s.Fields = map[string]shape{}
		}
		members["fields"], err = json.Marshal(s.Fields)
	}
	if s.Kind == "union" {
		if s.Members == nil {
			s.Members = []shape{}
		}
		members["members"], err = json.Marshal(s.Members)
	}
	if s.Kind == "literal" {
		members["value"], err = json.Marshal(s.Value)
	}
	if err != nil {
		return nil, err
	}
	return json.Marshal(members)
}

type field struct {
	name, goName string
	typ          reflect.Type
	optional     bool
	tag          reflect.StructTag
}

type generator struct {
	types        []ui.TypeDefinition
	names        map[reflect.Type]string
	owners       map[string]reflect.Type
	definitions  map[string]shape
	declarations map[string]string
	imports      map[string]string
	variants     []string
	guards       []string
	symbols      map[string]string
}

var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]*$`)

// Generate is deterministic: registry registration order and map iteration do
// not change output. A type it cannot represent is an error, never a fallback.
func Generate(spec Spec) (Output, error) {
	if spec.Registry == nil || !token.IsIdentifier(spec.Package) || token.Lookup(spec.Package).IsKeyword() {
		return Output{}, fmt.Errorf("codegen: registry and valid Go package are required")
	}
	if spec.RuntimeImport == "" || strings.ContainsAny(spec.RuntimeImport, "\n\r") {
		return Output{}, fmt.Errorf("codegen: TypeScript runtime import is required")
	}
	g := &generator{types: spec.Registry.Types(), names: map[reflect.Type]string{}, owners: map[string]reflect.Type{}, definitions: map[string]shape{}, declarations: map[string]string{}, imports: map[string]string{}}
	if err := g.claim("Definitions", "runtime import"); err != nil {
		return Output{}, err
	}
	sort.Slice(g.types, func(i, j int) bool {
		a, b := g.types[i].Ref(), g.types[j].Ref()
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Version < b.Version
	})
	for _, t := range []reflect.Type{reflect.TypeFor[ui.PageSchema](), reflect.TypeFor[ui.Controls](), reflect.TypeFor[ui.FieldError](), reflect.TypeFor[ui.SchemaRef]()} {
		if _, _, err := g.typeOf(t); err != nil {
			return Output{}, err
		}
	}
	var responses bytes.Buffer
	responseNames := map[string]bool{}
	for _, page := range spec.Registry.Pages() {
		name := spec.ResponseNames[page.ID()]
		if name == "" {
			name = identifier(string(page.ID())) + "Response"
		}
		if !namePattern.MatchString(name) || !token.IsExported(name) {
			return Output{}, fmt.Errorf("codegen: invalid or duplicate response name %q", name)
		}
		if err := g.claim(name, "response for "+string(page.ID())); err != nil {
			return Output{}, err
		}
		responseNames[name] = true
		data, dataShape, err := g.typeOf(page.DataType())
		if err != nil {
			return Output{}, fmt.Errorf("codegen: page %s: %w", page.ID(), err)
		}
		g.declarations[name] = "export interface " + name + " {\n  schemaRef: SchemaRef\n  data: " + data + "\n  controls: Controls\n  fieldErrors: FieldError[]\n}\n"
		item := shape{Kind: "ref", Name: "FieldError"}
		arr := shape{Kind: "array", Item: &item}
		g.definitions[name] = shape{Kind: "object", Fields: map[string]shape{"schemaRef": {Kind: "ref", Name: "SchemaRef"}, "data": dataShape, "controls": {Kind: "ref", Name: "Controls"}, "fieldErrors": arr}}
		goData, err := g.goType(page.DataType())
		if err != nil {
			return Output{}, err
		}
		core := g.importPath("github.com/gorazana/core/ui")
		fmt.Fprintf(&responses, "type %s struct {\nSchemaRef %s.SchemaRef `json:\"schemaRef\"`\nData %s `json:\"data\"`\nControls %s.Controls `json:\"controls\"`\nFieldErrors []%s.FieldError `json:\"fieldErrors\"`\n}\n\n", name, core, goData, core, core)
		// Explicit request and safe-value projections are also generated; no
		// domain/ORM types are discovered beyond this allowlist.
		for _, model := range page.Models() {
			for _, t := range []reflect.Type{model.ReadType, model.InputType, model.ValuesType} {
				if t != nil {
					if _, _, err := g.typeOf(t); err != nil {
						return Output{}, err
					}
				}
			}
		}
	}
	if err := g.legacySchema(); err != nil {
		return Output{}, err
	}
	var ts bytes.Buffer
	fmt.Fprintf(&ts, "// Code generated by gorazana/core/ui/codegen. DO NOT EDIT.\nimport { decodeValue, parseStrictJSON, type Definitions } from %s\n\n", strconv.Quote(spec.RuntimeImport))
	names := make([]string, 0, len(g.declarations))
	for name := range g.declarations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		ts.WriteString(g.declarations[name])
		ts.WriteByte('\n')
	}
	// Marshal an empty object as {}, rather than omitted metadata. TypeScript
	// consumes this exact generated table, never a hand-maintained validator.
	encoded, err := json.MarshalIndent(g.definitions, "", "  ")
	if err != nil {
		return Output{}, err
	}
	fmt.Fprintf(&ts, "const definitions = %s satisfies Definitions\n\n", encoded)
	for _, name := range names {
		if name == "PageSchema" {
			continue
		}
		if responseNames[name] {
			fmt.Fprintf(&ts, "export function decode%s(raw: string): %s {\n  const value = decodeValue(raw, %s, definitions) as %s\n  checkResponseVersion(value.schemaRef, value.controls)\n  return value\n}\n\n", name, name, strconv.Quote(name), name)
		} else {
			fmt.Fprintf(&ts, "export function decode%s(raw: string): %s {\n  return decodeValue(raw, %s, definitions) as %s\n}\n\n", name, name, strconv.Quote(name), name)
		}
	}
	for _, guard := range g.guards {
		ts.WriteString(guard)
	}
	manifest, err := json.MarshalIndent(spec.Registry.Manifest(), "", "  ")
	if err != nil {
		return Output{}, err
	}
	manifest = append(manifest, '\n')
	fmt.Fprintf(&ts, "export const clientManifest = %s as const\n", bytes.TrimSpace(manifest))
	ts.WriteString(schemaAdapter)
	var goSource bytes.Buffer
	fmt.Fprintf(&goSource, "// Code generated by gorazana/core/ui/codegen. DO NOT EDIT.\npackage %s\n\n", spec.Package)
	paths := make([]string, 0, len(g.imports))
	for path := range g.imports {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	goSource.WriteString("import (\n")
	for _, path := range paths {
		fmt.Fprintf(&goSource, "%s %q\n", g.imports[path], path)
	}
	goSource.WriteString(")\n\n")
	goSource.Write(responses.Bytes())
	for _, variant := range g.variants {
		goSource.WriteString(variant)
	}
	formatted, err := format.Source(goSource.Bytes())
	if err != nil {
		return Output{}, fmt.Errorf("codegen: format concrete Go DTOs: %w", err)
	}
	return Output{Go: formatted, TypeScript: ts.Bytes(), Manifest: manifest}, nil
}

func identifier(value string) string {
	var result strings.Builder
	upper := true
	for _, r := range value {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			upper = true
			continue
		}
		if upper {
			r = unicode.ToUpper(r)
			upper = false
		}
		result.WriteRune(r)
	}
	return result.String()
}

func fields(t reflect.Type) ([]field, error) {
	var out []field
	seen := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		raw := f.Tag.Get("json")
		if raw == "-" {
			continue
		}
		parts := strings.Split(raw, ",")
		name := parts[0]
		if f.Anonymous || name == "" || !namePattern.MatchString(name) || name == "__proto__" || name == "prototype" || name == "constructor" {
			return nil, fmt.Errorf("codegen: %s.%s needs an explicit safe JSON name and cannot be embedded", t, f.Name)
		}
		if seen[name] {
			return nil, fmt.Errorf("codegen: duplicate JSON property %s.%s", t, name)
		}
		seen[name] = true
		optional := false
		for _, option := range parts[1:] {
			if option == "omitempty" || option == "omitzero" {
				optional = true
			} else if option != "" {
				return nil, fmt.Errorf("codegen: unsupported JSON option %q on %s.%s", option, t, f.Name)
			}
		}
		out = append(out, field{name: name, goName: f.Name, typ: f.Type, optional: optional, tag: f.Tag})
	}
	return out, nil
}

func (g *generator) typeOf(t reflect.Type) (string, shape, error) {
	if t == nil {
		return "", shape{}, fmt.Errorf("codegen: missing concrete type")
	}
	if t == reflect.TypeFor[ui.Options]() {
		return "", shape{}, fmt.Errorf("codegen: opaque options must occur inside a selected typed node")
	}
	if t.Name() != "" && t.PkgPath() != "" {
		if name, ok := g.names[t]; ok {
			return name, shape{Kind: "ref", Name: name}, nil
		}
		name := t.Name()
		if !namePattern.MatchString(name) || !token.IsExported(name) {
			return "", shape{}, fmt.Errorf("codegen: unnamed/constrained generic DTO %s is not a concrete export", t)
		}
		if owner, ok := g.owners[name]; ok && owner != t {
			return "", shape{}, fmt.Errorf("codegen: DTO name collision %s between %s and %s", name, owner.PkgPath(), t.PkgPath())
		}
		if err := g.claim(name, "DTO "+t.PkgPath()+"."+name); err != nil {
			return "", shape{}, err
		}
		g.names[t] = name
		g.owners[name] = t
		if family, ok := nodeFamily(t); ok {
			if err := g.node(t, name, family); err != nil {
				return "", shape{}, err
			}
			return name, shape{Kind: "ref", Name: name}, nil
		}
		if t == reflect.TypeFor[ui.Page]() {
			if err := g.page(t, name); err != nil {
				return "", shape{}, err
			}
			return name, shape{Kind: "ref", Name: name}, nil
		}
		if values := enumValues(t); values != nil {
			literals := make([]string, len(values))
			for i, v := range values {
				literals[i] = strconv.Quote(v)
			}
			g.declarations[name] = "export type " + name + " = " + strings.Join(literals, " | ") + "\n"
			g.definitions[name] = shape{Kind: "string", Enum: values}
			return name, shape{Kind: "ref", Name: name}, nil
		}
		body, s, err := g.underlying(t)
		if err != nil {
			return "", shape{}, err
		}
		g.declarations[name] = "export type " + name + " = " + body + "\n"
		g.definitions[name] = s
		return name, shape{Kind: "ref", Name: name}, nil
	}
	return g.underlying(t)
}

func (g *generator) underlying(t reflect.Type) (string, shape, error) {
	switch t.Kind() {
	case reflect.String:
		return "string", shape{Kind: "string"}, nil
	case reflect.Bool:
		return "boolean", shape{Kind: "boolean"}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		s := shape{Kind: "number", Integer: true}
		minimum, maximum := -float64(ui.MaxCorrelation), float64(ui.MaxCorrelation)
		if t.Kind() >= reflect.Uint && t.Kind() <= reflect.Uint64 {
			s.Unsigned = true
			minimum = 0
			if t.Bits() < 53 {
				maximum = math.Exp2(float64(t.Bits())) - 1
			}
		} else if t.Bits() < 54 {
			minimum, maximum = -math.Exp2(float64(t.Bits()-1)), math.Exp2(float64(t.Bits()-1))-1
		}
		s.Minimum, s.Maximum = &minimum, &maximum
		return "number", s, nil
	case reflect.Float32:
		return "", shape{}, fmt.Errorf("codegen: float32 wire values are unsupported; use float64 or a semantic string")
	case reflect.Float64:
		return "number", shape{Kind: "number"}, nil
	case reflect.Pointer:
		name, item, err := g.typeOf(t.Elem())
		return "(" + name + " | null)", shape{Kind: "nullable", Item: &item}, err
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return "", shape{}, fmt.Errorf("codegen: byte encodings need an explicit string DTO")
		}
		name, item, err := g.typeOf(t.Elem())
		if err != nil {
			return "", shape{}, err
		}
		s := shape{Kind: "array", Item: &item}
		ts := "Array<" + name + ">"
		if t.Kind() == reflect.Array {
			length := t.Len()
			s.Length = &length
			return ts, s, nil
		}
		return "(" + ts + " | null)", shape{Kind: "nullable", Item: &s}, nil
	case reflect.Struct:
		fs, err := fields(t)
		if err != nil {
			return "", shape{}, err
		}
		var replacements map[string]replacement
		if t == reflect.TypeFor[ui.Controls]() || t == reflect.TypeFor[ui.RecordControls]() {
			replacements = map[string]replacement{}
			for _, field := range fs {
				if field.typ.Kind() == reflect.Slice {
					name, item, err := g.typeOf(field.typ.Elem())
					if err != nil {
						return "", shape{}, err
					}
					replacements[field.name] = replacement{ts: "Array<" + name + ">", shape: shape{Kind: "array", Item: &item}}
				}
			}
		}
		return g.object(fs, replacements)
	default:
		return "", shape{}, fmt.Errorf("codegen: unsupported open or non-JSON type %s", t)
	}
}

type replacement struct {
	ts    string
	shape shape
}

func (g *generator) object(fs []field, replace map[string]replacement) (string, shape, error) {
	s := shape{Kind: "object", Fields: map[string]shape{}}
	var ts strings.Builder
	ts.WriteString("{\n")
	for _, f := range fs {
		var name string
		var member shape
		var err error
		if r, ok := replace[f.name]; ok {
			name, member = r.ts, r.shape
		} else {
			name, member, err = g.typeOf(f.typ)
		}
		if err != nil {
			return "", shape{}, err
		}
		member, err = g.constrained(member, f.tag.Get("ui"), f.typ)
		if err != nil {
			return "", shape{}, fmt.Errorf("codegen: %s: %w", f.name, err)
		}
		if f.typ.Kind() == reflect.Slice && member.Kind == "array" {
			// A direct slice with a positive minimum cannot encode null.
			// Narrow the declaration along with its runtime validator, even
			// when the underlying slice has a separately declared Go name.
			element, _, err := g.typeOf(f.typ.Elem())
			if err != nil {
				return "", shape{}, err
			}
			name = "Array<" + element + ">"
		}
		// String enum tags narrow both the compile-time type and runtime decoder.
		if len(member.Enum) > 0 {
			parts := make([]string, len(member.Enum))
			for i, v := range member.Enum {
				parts[i] = strconv.Quote(v)
			}
			name = strings.Join(parts, " | ")
		}
		optional := ""
		if f.optional {
			optional = "?"
			s.Optional = append(s.Optional, f.name)
		}
		fmt.Fprintf(&ts, "  %s%s: %s\n", f.name, optional, name)
		s.Fields[f.name] = member
	}
	ts.WriteString("}")
	return ts.String(), s, nil
}

func nodeFamily(t reflect.Type) (ui.TypeFamily, bool) {
	switch t {
	case reflect.TypeFor[ui.Field]():
		return ui.FieldFamily, true
	case reflect.TypeFor[ui.Column]():
		return ui.ColumnFamily, true
	case reflect.TypeFor[ui.Filter]():
		return ui.FilterFamily, true
	case reflect.TypeFor[ui.Widget]():
		return ui.WidgetFamily, true
	case reflect.TypeFor[ui.ActionControl]():
		return ui.ActionFamily, true
	case reflect.TypeFor[ui.SpecialPage]():
		return ui.PageFamily, true
	}
	return "", false
}

func (g *generator) node(t reflect.Type, name string, family ui.TypeFamily) error {
	fs, err := fields(t)
	if err != nil {
		return err
	}
	var variants []string
	union := shape{Kind: "union", Members: []shape{}}
	for _, definition := range g.types {
		if definition.Family() != family {
			continue
		}
		ref := definition.Ref()
		variant := name + identifier(ref.ID) + "V" + strconv.Itoa(int(ref.Version))
		if err := g.claim(variant, "selected renderer "+ref.ID); err != nil {
			return err
		}
		option, optionShape, err := g.typeOf(definition.OptionsType())
		if err != nil {
			return err
		}
		typeShape := shape{Kind: "object", Fields: map[string]shape{"id": {Kind: "literal", Value: ref.ID}, "version": {Kind: "literal", Value: ref.Version}}}
		body, s, err := g.object(fs, map[string]replacement{"type": {ts: fmt.Sprintf("{ id: %q; version: %d }", ref.ID, ref.Version), shape: typeShape}, "options": {ts: option, shape: optionShape}})
		if err != nil {
			return err
		}
		if _, exists := g.declarations[variant]; exists {
			return fmt.Errorf("codegen: plugin wire-name collision %s", variant)
		}
		g.declarations[variant] = "export type " + variant + " = " + body + "\n"
		g.definitions[variant] = s
		variants = append(variants, variant)
		union.Members = append(union.Members, shape{Kind: "ref", Name: variant})
		var goVariant strings.Builder
		fmt.Fprintf(&goVariant, "type %s struct {\n", variant)
		for _, f := range fs {
			ft := f.typ
			if f.name == "options" {
				ft = definition.OptionsType()
			}
			goType, err := g.goType(ft)
			if err != nil {
				return err
			}
			fmt.Fprintf(&goVariant, "%s %s `%s`\n", f.goName, goType, string(f.tag))
		}
		goVariant.WriteString("}\n\n")
		g.variants = append(g.variants, goVariant.String())
		g.guards = append(g.guards, fmt.Sprintf("export function is%s(value: %s): value is %s {\n  return value.type.id === %q && value.type.version === %d\n}\n\n", variant, name, variant, ref.ID, ref.Version))
	}
	unionType := "never"
	if len(variants) > 0 {
		unionType = strings.Join(variants, " | ")
	}
	g.declarations[name] = "export type " + name + " = " + unionType + "\n"
	g.definitions[name] = union
	return nil
}

func (g *generator) page(t reflect.Type, name string) error {
	fs, err := fields(t)
	if err != nil {
		return err
	}
	kinds := []string{"list", "form", "detail", "settings", "dashboard", "wizard", "special"}
	bodies := map[string]field{}
	var common []field
	for _, f := range fs {
		isBody := false
		for _, kind := range kinds {
			if f.name == kind {
				bodies[kind] = f
				isBody = true
				break
			}
		}
		if !isBody {
			common = append(common, f)
		}
	}
	var variants []string
	union := shape{Kind: "union", Members: []shape{}}
	for _, kind := range kinds {
		body := bodies[kind]
		body.typ = body.typ.Elem()
		body.optional = false
		fields := append(append([]field(nil), common...), body)
		variant := name + identifier(kind)
		if err := g.claim(variant, "page kind "+kind); err != nil {
			return err
		}
		text, s, err := g.object(fields, map[string]replacement{"kind": {ts: strconv.Quote(kind), shape: shape{Kind: "literal", Value: kind}}})
		if err != nil {
			return err
		}
		g.declarations[variant] = "export type " + variant + " = " + text + "\n"
		g.definitions[variant] = s
		variants = append(variants, variant)
		union.Members = append(union.Members, shape{Kind: "ref", Name: variant})
	}
	g.declarations[name] = "export type " + name + " = " + strings.Join(variants, " | ") + "\n"
	g.definitions[name] = union
	return nil
}

func (g *generator) importPath(path string) string {
	if alias, ok := g.imports[path]; ok {
		return alias
	}
	alias := "wire" + strconv.Itoa(len(g.imports)+1)
	g.imports[path] = alias
	return alias
}
func (g *generator) goType(t reflect.Type) (string, error) {
	if t.Name() != "" {
		if t.PkgPath() == "" {
			return t.Name(), nil
		}
		if !token.IsIdentifier(t.Name()) {
			return "", fmt.Errorf("codegen: unsupported Go type %s", t)
		}
		return g.importPath(t.PkgPath()) + "." + t.Name(), nil
	}
	switch t.Kind() {
	case reflect.Pointer:
		n, e := g.goType(t.Elem())
		return "*" + n, e
	case reflect.Slice:
		n, e := g.goType(t.Elem())
		return "[]" + n, e
	case reflect.Array:
		n, e := g.goType(t.Elem())
		return fmt.Sprintf("[%d]%s", t.Len(), n), e
	}
	return "", fmt.Errorf("codegen: response DTO must be a named concrete Go type: %s", t)
}

func constraints(s shape, tag string) (shape, error) {
	if tag == "" {
		return s, nil
	}
	for _, part := range strings.Split(tag, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			return s, fmt.Errorf("invalid ui constraint %q", part)
		}
		switch key {
		case "enum":
			if s.Kind != "string" {
				return s, fmt.Errorf("enum requires a string")
			}
			s.Enum = strings.Split(value, "|")
		case "pattern":
			if s.Kind != "string" {
				return s, fmt.Errorf("pattern requires a string")
			}
			if err := ui.ValidatePattern(value); err != nil {
				return s, err
			}
			s.Pattern = value
		case "minlen", "maxlen":
			if s.Kind != "string" && s.Kind != "array" {
				return s, fmt.Errorf("length requires a string or array")
			}
			n, err := strconv.ParseUint(value, 10, 53)
			if err != nil {
				return s, err
			}
			if key == "minlen" {
				s.MinLength = &n
			} else {
				s.MaxLength = &n
			}
		case "min", "max":
			if s.Kind != "number" {
				return s, fmt.Errorf("range requires a number")
			}
			n, err := strconv.ParseFloat(value, 64)
			if err != nil {
				return s, err
			}
			if key == "min" {
				if s.Minimum == nil || n > *s.Minimum {
					s.Minimum = &n
				}
			} else {
				if s.Maximum == nil || n < *s.Maximum {
					s.Maximum = &n
				}
			}
		default:
			return s, fmt.Errorf("unknown ui constraint %q", key)
		}
	}
	return s, nil
}

func (g *generator) constrained(s shape, tag string, t reflect.Type) (shape, error) {
	if tag == "" {
		return s, nil
	}
	if s.Kind == "ref" {
		resolved, ok := g.definitions[s.Name]
		if !ok {
			return s, fmt.Errorf("constraints reference an unfinished type %s", s.Name)
		}
		return g.constrained(resolved, tag, t)
	}
	if s.Kind == "nullable" && s.Item != nil {
		innerType := t
		if t.Kind() == reflect.Pointer {
			innerType = t.Elem()
		}
		item, err := g.constrained(*s.Item, tag, innerType)
		if err != nil {
			return s, err
		}
		if t.Kind() == reflect.Slice && item.Kind == "array" && item.MinLength != nil && *item.MinLength > 0 {
			return item, nil
		}
		s.Item = &item
		return s, nil
	}
	return constraints(s, tag)
}

func (g *generator) legacySchema() error {
	if err := g.claim("LegacyPageSchema", "previous-version schema"); err != nil {
		return err
	}
	g.declarations["LegacyPageSchema"] = "export interface LegacyPageSchema {\n  schemaId: string\n  schemaVersion: 1\n  contract: string\n  dependencies: TypeRef[] | null\n  bindings: ModelSlot[] | null\n  definition: Page\n}\n"
	current := g.definitions["PageSchema"]
	g.definitions["LegacyPageSchema"] = shape{Kind: "object", Fields: map[string]shape{
		"schemaId": {Kind: "string"}, "schemaVersion": {Kind: "literal", Value: 1}, "contract": {Kind: "string"},
		"dependencies": current.Fields["dependencies"], "bindings": current.Fields["modelSlots"], "definition": current.Fields["page"],
	}}
	return nil
}

func (g *generator) claim(name, owner string) error {
	if g.symbols == nil {
		g.symbols = map[string]string{}
	}
	if previous, exists := g.symbols[name]; exists {
		return fmt.Errorf("codegen: symbol collision %q between %s and %s", name, previous, owner)
	}
	g.symbols[name] = owner
	return nil
}

func enumValues(t reflect.Type) []string {
	if t.PkgPath() != "github.com/gorazana/core/ui" {
		return nil
	}
	switch t.Name() {
	case "Cardinality":
		return []string{"one", "many"}
	case "LayoutKind":
		return []string{"workspace", "public"}
	case "PageKind":
		return []string{"list", "form", "detail", "settings", "dashboard", "wizard", "special"}
	case "PagingMode":
		return []string{"page_number", "cursor"}
	case "SortDirection":
		return []string{"asc", "desc"}
	case "AccessoryRegion":
		return []string{"summary", "after_table"}
	case "FormMode":
		return []string{"create", "edit", "command"}
	case "Operator":
		return []string{"eq", "contains", "before", "after"}
	case "ActionScope":
		return []string{"page", "record", "bulk"}
	case "Placement":
		return []string{"page_primary", "page_menu", "row_menu", "bulk_menu"}
	case "Surface":
		return []string{"page", "drawer"}
	}
	return nil
}
