package settings_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/errs"
)

func TestValueDecodeReadsTheStoredJSONAndPreservesMetadata(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		raw  string
		into any
		want any
	}{
		{"string", `"hello"`, new(string), "hello"},
		{"integer", `42`, new(int), 42},
		{"boolean", `true`, new(bool), true},
		{"duration", `"90s"`, new(string), "90s"},
		{"enum", `"light"`, new(string), "light"},
		{"json", `{"count":2}`, new(map[string]int), map[string]int{"count": 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := settings.Value{JSON: json.RawMessage(tt.raw), Level: "tenant", Secret: true}
			if err := value.Decode(tt.into); err != nil {
				t.Fatal(err)
			}
			if got := reflect.ValueOf(tt.into).Elem().Interface(); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("decoded value = %#v, want %#v", got, tt.want)
			}
			if string(value.JSON) != tt.raw || value.Level != "tenant" || !value.Secret {
				t.Fatal("decoding changed the stored value or its metadata")
			}
		})
	}
}

func TestValueDecodeReportsSafeTypedErrorsAndRetainsTheirCause(t *testing.T) {
	t.Parallel()
	var number int
	value := settings.Value{JSON: json.RawMessage(`"private setting text"`), Secret: true}
	err := value.Decode(&number)
	var typed *errs.Error
	var cause *json.UnmarshalTypeError
	if !errors.As(err, &typed) || typed.Code != "core.settings.type_mismatch" || !errors.As(err, &cause) {
		t.Fatalf("expected typed mismatch with original JSON cause, got %v", err)
	}
	if strings.Contains(err.Error(), "private setting text") {
		t.Fatal("public error disclosed setting content")
	}
}

func TestValueDecodeRejectsInvalidJSONAndDestinations(t *testing.T) {
	t.Parallel()
	var destination any
	var nilString *string
	for _, tt := range []struct {
		name string
		raw  string
		into any
	}{
		{"empty", "", &destination},
		{"malformed", `{"`, &destination},
		{"trailing document", `1 2`, &destination},
		{"nil destination", `"value"`, nil},
		{"typed nil destination", `"value"`, nilString},
		{"nonpointer destination", `"value"`, "destination"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := (settings.Value{JSON: json.RawMessage(tt.raw)}).Decode(tt.into)
			if err == nil || errs.CodeOf(err) != "core.settings.type_mismatch" {
				t.Fatalf("error = %v, want settings type mismatch", err)
			}
		})
	}
}
