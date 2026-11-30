package ui_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/gorazana/core/ui"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type safeCredentials struct {
	Email string `json:"email"`
}
type safeLoginData struct {
	Input safeCredentials `json:"input"`
}
type unsafeLoginData struct {
	Input credentials `json:"input"`
}
type secretOptions struct {
	Purpose string `json:"purpose" ui:"enum=current_password|new_password"`
}

func secretApplication(t *testing.T, echoSecret bool) ui.Application {
	t.Helper()
	secret := ui.DefineType(ui.TypeSpec[secretOptions]{Ref: ui.TypeRef{ID: "kit.field.secret", Version: 1}, Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.StringValue}, Secret: true})
	input := ui.ModelID("access.authentication.input")
	page := ui.Page{ID: "access.authentication.login", Resource: "access.authentication", Kind: ui.FormKind, Title: ui.Message{Key: "access.sign_in"}, Layout: ui.PublicLayout, Form: &ui.FormPage{Mode: ui.CommandForm, Input: input, Content: ui.Content{Sections: []ui.Section{{ID: "credentials", Fields: []ui.Field{ui.NewField(secret, ui.FieldSpec{ID: "password", Label: ui.Message{Key: "access.password"}, Input: &ui.Binding{Model: input, Property: "password"}, Required: true}, secretOptions{Purpose: "current_password"})}}}}}}
	pageSpec := ui.PageSpec{Page: page, Route: "access.login", Policy: ui.Policy{PublicPolicy: "access.public.login"}}
	properties := []ui.Property{{ID: "email", Kind: ui.StringValue}, {ID: "password", Kind: ui.StringValue}}
	model := ui.DefineInputModel[credentials, safeCredentials](input, properties...)
	declaration := ui.DefinePage[safeLoginData](pageSpec, ui.ModelSlot{Model: input, Slot: "input", Cardinality: ui.OneObject})
	if echoSecret {
		model = ui.DefineInputModel[credentials, credentials](input, properties...)
		declaration = ui.DefinePage[unsafeLoginData](pageSpec, ui.ModelSlot{Model: input, Slot: "input", Cardinality: ui.OneObject})
	}
	app := ui.Application{KitID: "fixture.kit", BuildID: "1", Types: []ui.TypeDefinition{secret.Definition()}, Routes: []ui.RouteDefinition{{Name: "access.login", Owner: "access", Method: "GET", Exposed: true}}, PublicPolicies: []ui.PublicPolicyDefinition{{ID: "access.public.login", Pages: []ui.PageID{page.ID}, Routes: []ui.RouteName{"access.login"}}}, Modules: []ui.Module{{ID: "access", Version: "1", Resources: []ui.Resource{{ID: "access.authentication", Owner: "access", Models: []ui.Model{model}, Pages: []ui.PageDeclaration{declaration}}}}}}
	newManifest(t, &app)
	return app
}

func TestSecretInputAndEchoedValuesHaveDifferentConcreteContracts(t *testing.T) {
	registry := compileRegistry(t, secretApplication(t, false))
	page, _ := registry.Page("access.authentication.login")
	model := page.Models()[0]
	if model.InputType == model.ValuesType || model.InputType.NumField() != 2 || model.ValuesType.NumField() != 1 {
		t.Fatal("submitted secret and safe values DTOs were conflated")
	}
	if registry, err := ui.Compile(secretApplication(t, true)); registry != nil || !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("secret-containing values DTO was accepted: %v", err)
	}
	app := secretApplication(t, false)
	app.PublicPolicies[0].Routes = []ui.RouteName{"access.some_other_endpoint"}
	if _, err := ui.Compile(app); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("broad or unrelated public policy accepted: %v", err)
	}
}

type collectionMember struct {
	Key  string   `json:"member_key"`
	Name []string `json:"name"`
}
type collectionData struct {
	Rows []collectionMember `json:"rows"`
}
type extendedMemberData struct {
	Rows  []member `json:"rows"`
	Total uint64   `json:"total"`
}

func TestScalarRendererCannotBindACollectionAndDTOChangesInvalidateSchemas(t *testing.T) {
	app := basicApplication(t)
	registry := compileRegistry(t, app)
	base := document(t, registry, "access.members.index", ui.SchemaV2)
	pageSpec := ui.PageSpec{Page: base.Schema().Page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}}
	slot := ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects}
	app.Modules[0].Resources[0].Models = []ui.Model{ui.DefineReadModel[collectionMember]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue, Many: true})}
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[collectionData](pageSpec, slot)}
	if _, err := ui.Compile(app); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("scalar renderer accepted collection property: %v", err)
	}
	app = basicApplication(t)
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[extendedMemberData](pageSpec, slot)}
	changed := compileRegistry(t, app)
	if document(t, changed, "access.members.index", ui.SchemaV2).Ref() == base.Ref() {
		t.Fatal("concrete response DTO changed without changing schema identity")
	}
}

type openOptions struct {
	Extra map[string]string `json:"extra"`
}
type styleOptions struct {
	ClassName string `json:"className"`
}
type interfaceOptions struct {
	Data any `json:"data"`
}
type codecOptions struct {
	Purpose string `json:"purpose"`
}

func (codecOptions) MarshalJSON() ([]byte, error) { return []byte(`{"unreported":"escape"}`), nil }

func TestSelectedTypeContractHasNoOpenDataOrStyleEscapeHatches(t *testing.T) {
	definitions := map[string]ui.TypeDefinition{
		"map":               ui.DefineType(ui.TypeSpec[openOptions]{Ref: ui.TypeRef{ID: "kit.field.open", Version: 1}, Family: ui.FieldFamily}).Definition(),
		"interface":         ui.DefineType(ui.TypeSpec[interfaceOptions]{Ref: ui.TypeRef{ID: "kit.field.open", Version: 1}, Family: ui.FieldFamily}).Definition(),
		"module style":      ui.DefineType(ui.TypeSpec[styleOptions]{Ref: ui.TypeRef{ID: "kit.field.open", Version: 1}, Family: ui.FieldFamily}).Definition(),
		"custom serializer": ui.DefineType(ui.TypeSpec[codecOptions]{Ref: ui.TypeRef{ID: "kit.field.open", Version: 1}, Family: ui.FieldFamily}).Definition(),
		"nil type":          ui.DefineType(ui.TypeSpec[any]{Ref: ui.TypeRef{ID: "kit.field.open", Version: 1}, Family: ui.FieldFamily}).Definition(),
	}
	for name, definition := range definitions {
		t.Run(name, func(t *testing.T) {
			if _, err := ui.BuildManifest("fixture.kit", "1", []ui.TypeDefinition{definition}); !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("escape contract accepted: %v", err)
			}
		})
	}
}

func TestVariantsRetainIndependentSchemaAndPolicies(t *testing.T) {
	app := basicApplication(t)
	baseRegistry := compileRegistry(t, app)
	page := document(t, baseRegistry, "access.members.index", ui.SchemaV2).Schema().Page
	admin := page
	admin.Title = ui.Message{Key: "access.members.admin_title"}
	app.Permissions = append(app.Permissions, "access.members.admin")
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}, Variants: []ui.VariantSpec{{ID: "admin", Page: admin, Policy: ui.Policy{Permission: "access.members.admin"}}}}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	registry := compileRegistry(t, app)
	compiled, _ := registry.Page(page.ID)
	policies, err := compiled.Policies("admin")
	if err != nil || len(policies) != 2 || policies[1].Permission != "access.members.admin" {
		t.Fatalf("variant lost independent policy: %v %v", policies, err)
	}
	base, _ := compiled.Schema("", ui.SchemaV2)
	variant, _ := compiled.Schema("admin", ui.SchemaV2)
	if base.Ref() == variant.Ref() {
		t.Fatal("distinct variant has same schema identity")
	}
	response := ui.Response[memberData]{SchemaRef: base.Ref(), Data: memberData{Rows: []member{}}, Controls: emptyControls(), FieldErrors: []ui.FieldError{}}
	encoded, _ := json.Marshal(response)
	if err := compiled.ValidateResponseJSON("admin", encoded); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("response for other variant accepted: %v", err)
	}
	response.SchemaRef = variant.Ref()
	encoded, _ = json.Marshal(response)
	if err := compiled.ValidateResponseJSON("admin", encoded); err != nil {
		t.Fatal(err)
	}
}

type optionalOptions struct {
	Limit   uint8 `json:"limit,omitempty" ui:"min=1;max=5"`
	Enabled bool  `json:"enabled"`
}

func TestOptionalConstraintsAllowOmissionButRejectExplicitInvalidZero(t *testing.T) {
	app := basicApplication(t)
	base := compileRegistry(t, app)
	page := document(t, base, "access.members.index", ui.SchemaV2).Schema().Page
	column := ui.DefineType(ui.TypeSpec[optionalOptions]{Ref: ui.TypeRef{ID: "kit.column.optional", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.StringValue}})
	page.List.Columns = []ui.Column{ui.NewColumn(column, ui.ColumnSpec{ID: "name", Label: ui.Message{Key: "access.members.name"}, Value: ui.Binding{Model: "access.members.record", Property: "name"}}, optionalOptions{})}
	app.Types = []ui.TypeDefinition{column.Definition()}
	newManifest(t, &app)
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	registry := compileRegistry(t, app)
	doc := document(t, registry, page.ID, ui.SchemaV2)
	if _, err := registry.DecodeSchema(doc.Bytes()); err != nil {
		t.Fatalf("omitted optional option rejected: %v", err)
	}
	encoded := mutatedJSON(t, doc.Bytes(), func(object map[string]any) {
		object["page"].(map[string]any)["list"].(map[string]any)["columns"].([]any)[0].(map[string]any)["options"].(map[string]any)["limit"] = 0
	})
	if _, err := registry.DecodeSchema(encoded); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("explicit out-of-range zero accepted: %v", err)
	}
}
