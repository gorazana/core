package manifest

import "encoding/json"

// CorePackage is the package path of the only manifest whose key is "core".
const CorePackage = "github.com/gorazana/core"

// Manifest describes a module without loading it. Optional declarations may be
// omitted; their zero values mean no declaration, not a deployment default.
type Manifest struct {
	Schema    int           `json:"schema"`
	Key       string        `json:"key" check:"key"`
	Package   string        `json:"package"`
	Version   string        `json:"version" check:"version"`
	Core      string        `json:"core" check:"range"`
	Title     string        `json:"title"`
	Summary   string        `json:"summary"`
	Kind      string        `json:"kind,omitzero"`
	Protected bool          `json:"protected,omitempty"`
	Provides  []Capability  `json:"provides,omitzero" unique:"Capability"`
	Requires  []Requirement `json:"requires,omitzero" unique:"Capability"`
	Conflicts []conflict    `json:"conflicts,omitzero" unique:"Capability"`
	Storage   storage       `json:"storage,omitzero"`
	Env       []environment `json:"env,omitzero" unique:"Name"`
	UI        ui            `json:"ui,omitzero"`
	Sync      sync          `json:"sync,omitzero"`
	Target    *target       `json:"target,omitzero"`
	Licences  []string      `json:"licences,omitzero" items:"path" unique:"true"`
}

// Capability names the interface and major.minor version supplied by a module.
// Its namespace belongs to the interface owner, which may differ from the provider.
type Capability struct {
	Capability string     `json:"capability" check:"capability"`
	Version    APIVersion `json:"version"`
}

// Requirement names an interface version range. Optional false requires a
// provider; selecting and checking that provider belongs to the module registry.
type Requirement struct {
	Capability string `json:"capability" check:"capability"`
	Range      string `json:"range" check:"range"`
	Optional   bool   `json:"optional,omitempty"`
}

type conflict struct {
	Capability string `json:"capability" check:"capability"`
}

type storage struct {
	Scoped       []string `json:"scoped,omitzero" unique:"true"`
	Installation []string `json:"installation,omitzero" unique:"true"`
}

type environment struct {
	Name    string          `json:"name" check:"environment"`
	Default json.RawMessage `json:"default,omitempty"`
	Secret  bool            `json:"secret,omitempty"`
}

type ui struct {
	Pages   bool                `json:"pages,omitempty"`
	Special map[string][]string `json:"special,omitzero" keys:"kit"`
}

type sync struct {
	Events []string `json:"events,omitzero" unique:"true"`
}
