package bootstrap

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

const privateDetail = "SYNTHETIC_PRIVATE_DSN_PASSWORD"
const installationRequest = `{"installation":["present_rows","missing_rows"],"scoped":[],"scopedMigrations":[]}`

type calls struct {
	factory, inspect int
	forbidden        []string
}

func track(t *testing.T) *calls {
	t.Helper()
	count := new(calls)
	t.Cleanup(func() {
		if len(count.forbidden) != 0 {
			t.Errorf("diagnostic path invoked runtime or metadata methods: %v", count.forbidden)
		}
	})
	return count
}

type passiveModule struct {
	module.Module
	count *calls
}

func (m passiveModule) forbidden(name string) {
	m.count.forbidden = append(m.count.forbidden, name)
	panic(privateDetail)
}
func (m passiveModule) Name() string { m.forbidden("Name"); return "" }
func (m passiveModule) Manifest() manifest.Manifest {
	m.forbidden("Manifest")
	return manifest.Manifest{}
}
func (m passiveModule) Providers() []foundation.ServiceProvider { m.forbidden("Providers"); return nil }
func (m passiveModule) Configure()                              { m.forbidden("Configure") }
func (m passiveModule) Register(foundation.Application)         { m.forbidden("Register") }
func (m passiveModule) Boot(foundation.Application)             { m.forbidden("Boot") }

// Both configuration signatures are tripwires, so the fixture remains useful
// across the registry cut without aliases or a substitute Module interface.
type configuredModule struct{ passiveModule }

func (m configuredModule) Configure(config.Config) error {
	m.forbidden("Configure(config)")
	return nil
}

type owner struct {
	passiveModule
	construct func() (module.StoreInspector, error)
}

func (m *owner) StoreInspector() (module.StoreInspector, error) {
	m.count.factory++
	return m.construct()
}

type inspectFunc func(context.Context, module.TableRequest) ([]module.TableObservation, error)

func (f inspectFunc) InspectTables(ctx context.Context, request module.TableRequest) ([]module.TableObservation, error) {
	return f(ctx, request)
}

var nilFactoryCalls, nilInspectorCalls int

type nilOwner struct{ passiveModule }

func (*nilOwner) StoreInspector() (module.StoreInspector, error) {
	nilFactoryCalls++
	panic(privateDetail)
}

type nilPointerInspector struct{}

func (*nilPointerInspector) InspectTables(context.Context, module.TableRequest) ([]module.TableObservation, error) {
	nilInspectorCalls++
	return []module.TableObservation{observed()}, nil
}

type nilFunctionInspector func()

func (nilFunctionInspector) InspectTables(context.Context, module.TableRequest) ([]module.TableObservation, error) {
	nilInspectorCalls++
	return []module.TableObservation{observed()}, nil
}

type nilMapInspector map[string]string

func (nilMapInspector) InspectTables(context.Context, module.TableRequest) ([]module.TableObservation, error) {
	nilInspectorCalls++
	return []module.TableObservation{observed()}, nil
}

func observed() module.TableObservation {
	return module.TableObservation{Scope: module.InstallationStore, Connection: "central", Placement: "installation", Present: []string{"present_rows"}, Missing: []string{"missing_rows"}}
}

type wireObservation struct {
	Scope        string   `json:"scope"`
	Connection   string   `json:"connection"`
	TenantID     uint64   `json:"tenantId"`
	TenantStatus string   `json:"tenantStatus"`
	Placement    string   `json:"placement"`
	Present      []string `json:"present"`
	Missing      []string `json:"missing"`
	Recorded     []string `json:"recorded"`
	Error        string   `json:"error"`
}

type wireResponse struct {
	Observations []wireObservation `json:"observations"`
	Error        string            `json:"error"`
}

func invoke(t *testing.T, ctx context.Context, request string, modules []module.Module, public bool) wireResponse {
	t.Helper()
	var output bytes.Buffer
	var err error
	if public {
		selectedModules, compositionCalls = modules, 0
		defer func() { selectedModules = nil }()
		err = RunDatabaseDoctor(ctx, strings.NewReader(request), &output)
		if compositionCalls != 1 {
			t.Errorf("public entry point read composition %d times, want one", compositionCalls)
		}
	} else {
		err = runDatabaseDoctor(ctx, strings.NewReader(request), &output, modules)
	}
	if err != nil {
		t.Fatalf("doctor returned a transport error instead of an evidence envelope: %v; output %s", err, &output)
	}
	if strings.Contains(output.String(), privateDetail) {
		t.Fatalf("private construction/inspection detail escaped: %s", &output)
	}
	decoder := json.NewDecoder(&output)
	decoder.DisallowUnknownFields()
	var response wireResponse
	if err := decoder.Decode(&response); err != nil {
		t.Fatal(err)
	}
	var extra json.RawMessage
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatalf("doctor emitted more than one JSON envelope: %v", err)
	}
	if response.Observations == nil {
		t.Fatal("doctor emitted null/absent observations")
	}
	for _, observation := range response.Observations {
		if observation.Present == nil || observation.Missing == nil || observation.Recorded == nil {
			t.Fatalf("doctor emitted null/absent observation arrays: %#v", observation)
		}
	}
	return response
}

func requireCode(t *testing.T, response wireResponse, code string) {
	t.Helper()
	if response.Error != "core.module."+code || len(response.Observations) != 0 {
		t.Fatalf("diagnostic = %#v, want code core.module.%s without observations", response, code)
	}
}
