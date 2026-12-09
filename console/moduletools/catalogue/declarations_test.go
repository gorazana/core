package catalogue

import (
	"bytes"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

const declarationFixture = `{"schema":2,"key":"sample","package":"example.test/sample","version":"1.2.0","core":"^0.9.0","title":"Sample","summary":"Declared package","provides":[{"capability":"shared.reader","version":"1.2"}],"requires":[{"capability":"optional.reader","range":"^1","optional":true}],"storage":{"installation":["sample_state"],"scoped":["sample_items"]},"env":[{"name":"SAMPLE_ZERO","default":0},{"name":"SAMPLE_FALSE","default":false},{"name":"SAMPLE_NULL","default":null},{"name":"SAMPLE_EMPTY","default":""}],"ui":{"pages":true,"special":{"react":["Index"]}}}`

func TestDeclarationsReadActualSchemaTwoWithoutChangingBytes(t *testing.T) {
	input := []byte("[\n" + declarationFixture + "\n]")
	before := bytes.Clone(input)
	got, err := DecodeDescriptions(bytes.NewReader(input))
	if err != nil || len(got) != 1 {
		t.Fatalf("schema-2 declarations: %#v, %v", got, err)
	}
	want, err := manifest.Decode(strings.NewReader(declarationFixture))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("description differs from the authoritative decoder: %#v, want %#v", got[0], want)
	}
	if !bytes.Equal(input, before) {
		t.Fatal("reading descriptions changed the source bytes")
	}
}

func TestDeclarationsRejectAmbiguousOrLegacyMetadata(t *testing.T) {
	for name, input := range map[string]string{
		"schema one":                  strings.Replace(declarationFixture, `"schema":2`, `"schema":1`, 1),
		"missing package identity":    strings.Replace(declarationFixture, `"package":"example.test/sample",`, "", 1),
		"empty package identity":      strings.Replace(declarationFixture, `"package":"example.test/sample"`, `"package":""`, 1),
		"duplicate field":             strings.Replace(declarationFixture, `"key":"sample"`, `"key":"sample","key":"sample"`, 1),
		"escaped duplicate field":     strings.Replace(declarationFixture, `"key":"sample"`, `"key":"sample","k\u0065y":"sample"`, 1),
		"incorrect case":              strings.Replace(declarationFixture, `"package":`, `"Package":`, 1),
		"unknown field":               strings.Replace(declarationFixture, `"schema":2`, `"schema":2,"unexpected":true`, 1),
		"removed registrations":       strings.Replace(declarationFixture, `"schema":2`, `"schema":2,"permissions":[]`, 1),
		"removed placement":           strings.Replace(declarationFixture, `"schema":2`, `"schema":2,"defaultGroup":"records"`, 1),
		"duplicate capability":        strings.Replace(declarationFixture, `"provides":[`, `"provides":[{"capability":"shared.reader","version":"2.0"},`, 1),
		"nested wrong case":           strings.Replace(declarationFixture, `"capability":"shared.reader"`, `"Capability":"shared.reader"`, 1),
		"null optional":               strings.Replace(declarationFixture, `"optional":true`, `"optional":null`, 1),
		"malformed interface version": strings.Replace(declarationFixture, `"version":"1.2"`, `"version":"1.2.0"`, 1),
		"negative interface version":  strings.Replace(declarationFixture, `"version":"1.2"`, `"version":"-1.2"`, 1),
		"invalid range":               strings.Replace(declarationFixture, `"range":"^1"`, `"range":"*"`, 1),
		"array default":               strings.Replace(declarationFixture, `"default":0`, `"default":[]`, 1),
		"nested duplicate":            strings.Replace(declarationFixture, `"pages":true`, `"pages":true,"pages":false`, 1),
		"null item":                   "null",
		"two documents":               declarationFixture + " {}",
	} {
		t.Run(name, func(t *testing.T) {
			got, err := DecodeDescriptions(strings.NewReader("[" + input + "]"))
			if err == nil || got != nil {
				t.Fatalf("accepted invalid declarations or returned partial metadata: %#v, %v", got, err)
			}
		})
	}
}

func TestDeclarationsRejectArrayAmbiguityAndPreserveReaderFailure(t *testing.T) {
	if got, err := DecodeDescriptions(nil); err == nil || got != nil {
		t.Fatalf("nil reader returned declarations: %#v, %v", got, err)
	}
	for name, input := range map[string]string{
		"null": "null", "object": declarationFixture, "trailing document": "[] []",
		"duplicate module": "[" + declarationFixture + "," + declarationFixture + "]",
		"bad later item":   "[" + declarationFixture + ",{\"schema\":1}]",
		"invalid UTF-8":    "[" + strings.Replace(declarationFixture, "Declared package", string([]byte{255}), 1) + "]",
	} {
		t.Run(name, func(t *testing.T) {
			if got, err := DecodeDescriptions(strings.NewReader(input)); err == nil || got != nil {
				t.Fatalf("accepted ambiguous array or partial metadata: %#v, %v", got, err)
			}
		})
	}
	if got, err := DecodeDescriptions(strings.NewReader("[]")); err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty declaration list must remain an array: %#v, %v", got, err)
	}
	cause := errors.New("source read failed")
	for _, input := range []string{"[" + declarationFixture + "]", "[]"} {
		got, err := DecodeDescriptions(&declarationFailingReader{data: []byte(input), err: cause})
		if !errors.Is(err, cause) || got != nil {
			t.Fatalf("source failure lost or partial metadata returned: %#v, %v", got, err)
		}
	}
}

type declarationFailingReader struct {
	data []byte
	err  error
}

func (r *declarationFailingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	if len(r.data) == 0 {
		return n, r.err
	}
	return n, nil
}
