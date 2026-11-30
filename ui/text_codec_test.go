package ui_test

import (
	"errors"
	"testing"

	"github.com/gorazana/core/ui"
)

type textMarshalValue int

func (textMarshalValue) MarshalText() ([]byte, error) { return []byte("encoded"), nil }

type textMarshalPointer int

func (*textMarshalPointer) MarshalText() ([]byte, error) { return []byte("encoded"), nil }

type textUnmarshalValue int

func (textUnmarshalValue) UnmarshalText([]byte) error { return nil }

type textUnmarshalPointer int

func (*textUnmarshalPointer) UnmarshalText([]byte) error { return nil }

type ordinaryInteger int

type nestedTextCodec[T any] struct {
	Values []T `json:"values"`
}
type textCodecOptions[T any] struct {
	Nested *nestedTextCodec[T] `json:"nested"`
}
type textCodecData[T any] struct {
	Rows   []member            `json:"rows"`
	Nested *nestedTextCodec[T] `json:"nested"`
}

func checkTextCodecAdmission[T any](t *testing.T, rejected bool) {
	t.Helper()
	definition := ui.DefineType(ui.TypeSpec[textCodecOptions[T]]{Ref: ui.TypeRef{ID: "kit.field.codec", Version: 1}, Family: ui.FieldFamily})
	_, optionErr := ui.BuildManifest("fixture.kit", "1", []ui.TypeDefinition{definition.Definition()})
	app := basicApplication(t)
	base := compileRegistry(t, app)
	page := document(t, base, "access.members.index", ui.SchemaV2).Schema().Page
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[textCodecData[T]](ui.PageSpec{
		Page: page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"},
	}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	_, dataErr := ui.Compile(app)
	for path, err := range map[string]error{"nested options": optionErr, "nested response DTO": dataErr} {
		if rejected && !errors.Is(err, ui.ErrInvalid) {
			t.Errorf("%s: text codec was admitted: %v", path, err)
		}
		if !rejected && err != nil {
			t.Errorf("%s: ordinary DTO was rejected: %v", path, err)
		}
	}
}

func TestContractRejectsNestedTextCodecs(t *testing.T) {
	t.Run("value marshaler/value field", func(t *testing.T) { checkTextCodecAdmission[textMarshalValue](t, true) })
	t.Run("value marshaler/pointer field", func(t *testing.T) { checkTextCodecAdmission[*textMarshalValue](t, true) })
	t.Run("pointer marshaler/value field", func(t *testing.T) { checkTextCodecAdmission[textMarshalPointer](t, true) })
	t.Run("pointer marshaler/pointer field", func(t *testing.T) { checkTextCodecAdmission[*textMarshalPointer](t, true) })
	t.Run("value unmarshaler/value field", func(t *testing.T) { checkTextCodecAdmission[textUnmarshalValue](t, true) })
	t.Run("value unmarshaler/pointer field", func(t *testing.T) { checkTextCodecAdmission[*textUnmarshalValue](t, true) })
	t.Run("pointer unmarshaler/value field", func(t *testing.T) { checkTextCodecAdmission[textUnmarshalPointer](t, true) })
	t.Run("pointer unmarshaler/pointer field", func(t *testing.T) { checkTextCodecAdmission[*textUnmarshalPointer](t, true) })
	t.Run("ordinary nested values", func(t *testing.T) { checkTextCodecAdmission[ordinaryInteger](t, false) })
	t.Run("ordinary nested pointers", func(t *testing.T) { checkTextCodecAdmission[*ordinaryInteger](t, false) })
}
