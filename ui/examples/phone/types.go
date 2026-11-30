// Package phone demonstrates a new kit plugin which extends the application
// catalogue without adding an option arm or a dependency to core/ui.
package phone

import "github.com/gorazana/core/ui"

// RegionOptions exercises collection constraints in the selected plugin's
// generated client contract, including optional and pointer-nullable fields.
type RegionOptions struct {
	Supported []string  `json:"supported" ui:"minlen=1"`
	Suggested *[]string `json:"suggested" ui:"minlen=1"`
	Excluded  []string  `json:"excluded" ui:"minlen=0"`
	Recent    []string  `json:"recent"`
	Preferred []string  `json:"preferred,omitempty" ui:"minlen=1"`
}

type PhoneOptions struct {
	Region        string         `json:"region" ui:"pattern=^[A-Z]{2}$;minlen=2;maxlen=2"`
	International bool           `json:"international"`
	Regions       *RegionOptions `json:"regions,omitempty"`
}

var Field = ui.DefineType(ui.TypeSpec[PhoneOptions]{
	Ref:     ui.TypeRef{ID: "example.phone.field", Version: 1},
	Family:  ui.FieldFamily,
	Accepts: []ui.ValueKind{ui.StringValue},
})
