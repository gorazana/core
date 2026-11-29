package http

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// legacyMerge is the algorithm mergeProps replaced: encode the props,
// decode them into maps, and copy the top-level keys.
func legacyMerge(merged map[string]any, props any) {
	if props == nil {
		return
	}
	if propMap, ok := props.(map[string]any); ok {
		for k, v := range propMap {
			merged[k] = v
		}
		return
	}
	marshaled, err := json.Marshal(props)
	if err == nil {
		var structMap map[string]any
		if err := json.Unmarshal(marshaled, &structMap); err == nil {
			for k, v := range structMap {
				merged[k] = v
			}
		}
	}
}

type propsCustom struct{ v string }

func (c propsCustom) MarshalJSON() ([]byte, error) { return json.Marshal("custom:" + c.v) }

type propsEmbedded struct {
	Shared string `json:"shared"`
}

type propsRow struct {
	ID    uint     `json:"id"`
	Label string   `json:"label"`
	Tags  []string `json:"tags"`
}

type propsPage struct {
	propsEmbedded
	Rows     []propsRow     `json:"rows"`
	Nested   propsRow       `json:"nested"`
	Map      map[string]int `json:"map"`
	Empty    string         `json:"empty,omitempty"`
	Hidden   string         `json:"-"`
	Pointer  *propsRow      `json:"pointer"`
	At       time.Time      `json:"at"`
	Custom   propsCustom    `json:"custom"`
	Text     string         `json:"text"`
	Floating float64        `json:"floating"`
}

func samplePage() propsPage {
	return propsPage{
		propsEmbedded: propsEmbedded{Shared: "embedded"},
		Rows:          []propsRow{{ID: 1, Label: "one", Tags: []string{"a"}}, {ID: 2, Label: "two"}},
		Nested:        propsRow{ID: 3, Label: "three", Tags: []string{}},
		Map:           map[string]int{"b": 2, "a": 1},
		Hidden:        "never",
		At:            time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
		Custom:        propsCustom{v: "x"},
		Text:          "<a&b>",
		Floating:      1.5,
	}
}

// decodeNumbers encodes v and decodes it with UseNumber, for comparison.
func decodeNumbers(t *testing.T, v any) any {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var out any
	if err := decoder.Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func baseProps() map[string]any {
	return map[string]any{"title": "Base", "errors": map[string]any{}, "csrf_token": "token"}
}

// PERF-F15c (PA-24): the page sent to the browser is the same JSON as with
// the old encode-decode-encode round trip.
func TestMergePropsMatchesLegacyJSON(t *testing.T) {
	legacy, current := baseProps(), baseProps()
	legacyMerge(legacy, samplePage())
	mergeProps(current, samplePage())
	if got, want := decodeNumbers(t, current), decodeNumbers(t, legacy); !reflect.DeepEqual(got, want) {
		t.Fatalf("merged props differ:\n got %v\nwant %v", got, want)
	}
	if _, ok := current["Hidden"]; ok {
		t.Fatal("a json:\"-\" field was sent")
	}
	if _, ok := current["empty"]; ok {
		t.Fatal("an empty omitempty field was sent")
	}
}

// Integers above 2^53 stay exact (the old round trip made them floats).
func TestMergePropsKeepsLargeIntegersExact(t *testing.T) {
	merged := map[string]any{}
	mergeProps(merged, struct {
		Big uint64 `json:"big"`
	}{Big: 1<<60 + 1})
	encoded, _ := json.Marshal(merged)
	if string(encoded) != `{"big":1152921504606846977}` {
		t.Fatalf("encoded %s", encoded)
	}
}

// The document template renders Props.title before React mounts. Keeping an
// encoded byte slice here prints its byte values in the browser's tab title.
func TestMergePropsTitleRemainsPlainTextForDocument(t *testing.T) {
	merged := baseProps()
	mergeProps(merged, struct {
		Title string `json:"title"`
	}{Title: "People & teams"})
	title, ok := merged["title"].(string)
	if !ok || title != "People & teams" {
		t.Fatalf("document title must be text, got %#v", merged["title"])
	}
}

func TestMergePropsPageFieldOverridesSharedProp(t *testing.T) {
	merged := baseProps()
	mergeProps(merged, struct {
		Title string `json:"title"`
	}{Title: "Page"})
	encoded, _ := json.Marshal(merged["title"])
	if string(encoded) != `"Page"` {
		t.Fatalf("title = %s", encoded)
	}
}

// The adapter adds flashed context errors to props["errors"] only when it is
// a map[string]any, so a page's own errors field stays one.
func TestMergePropsDecodesErrorsIntoMap(t *testing.T) {
	merged := baseProps()
	mergeProps(merged, struct {
		Errors map[string]string `json:"errors"`
	}{Errors: map[string]string{"name": "required"}})
	errors, ok := merged["errors"].(map[string]any)
	if !ok || errors["name"] != "required" {
		t.Fatalf("errors = %#v", merged["errors"])
	}
}

// Values that are not JSON objects, or cannot be encoded, add nothing.
func TestMergePropsIgnoresNonObjects(t *testing.T) {
	for _, props := range []any{
		[]string{"a"},
		(*propsPage)(nil),
		"text",
		struct {
			C chan int `json:"c"`
		}{C: make(chan int)},
	} {
		merged := baseProps()
		mergeProps(merged, props)
		if !reflect.DeepEqual(merged, baseProps()) {
			t.Errorf("%T changed the props: %v", props, merged)
		}
	}
	merged := baseProps()
	mergeProps(merged, nil)
	if !reflect.DeepEqual(merged, baseProps()) {
		t.Fatal("nil changed the props")
	}
}

// A map is copied as it is, values untouched.
func TestMergePropsCopiesMaps(t *testing.T) {
	row := &propsRow{ID: 9}
	merged := baseProps()
	mergeProps(merged, map[string]any{"row": row, "title": "Map"})
	if merged["row"] != row || merged["title"] != "Map" {
		t.Fatalf("merged = %v", merged)
	}
}

func BenchmarkMergeProps(b *testing.B) {
	page := samplePage()
	for i := range 200 {
		page.Rows = append(page.Rows, propsRow{ID: uint(i), Label: "row", Tags: []string{"x", "y"}})
	}
	b.Run("current", func(b *testing.B) {
		for range b.N {
			merged := baseProps()
			mergeProps(merged, page)
			json.Marshal(merged)
		}
	})
	b.Run("legacy", func(b *testing.B) {
		for range b.N {
			merged := baseProps()
			legacyMerge(merged, page)
			json.Marshal(merged)
		}
	})
}

func TestPagerClearsOmittedOptionalPropsWithoutChangingFreshProjection(t *testing.T) {
	props := map[string]any{"rows": []string{"current"}, "shell": "fresh", "urls": "manifest"}
	clearMissingPagerProps(props, "rows,shell,urls,drawer,oneTimeReveal,person_columns,__proto__,bad.path,constructor")
	for _, key := range []string{"drawer", "oneTimeReveal", "person_columns"} {
		if value, ok := props[key]; !ok || value != nil {
			t.Fatalf("%s not cleared: %#v", key, props)
		}
	}
	if props["shell"] != "fresh" || props["urls"] != "manifest" {
		t.Fatal(props)
	}
	for _, key := range []string{"__proto__", "bad.path", "constructor"} {
		if _, ok := props[key]; ok {
			t.Fatal("invalid key accepted", key)
		}
	}
}
