package module

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestAPIOperationValidationCollectsIndependentProblems(t *testing.T) {
	r := New("items")
	first := apiTestOperation()
	first.Method = "BROKEN"
	first.Summary = ""
	first.Responses = []APIResponse{{Status: 201, Response: apiTestItem{}}, {Status: 202, Response: apiTestItem{}}}
	first.Errors = []APIError{{Status: 100, Description: "First"}, {Status: 101, Description: "Second"}}
	first.Parameters = []APIParameter{{Name: "id", In: "path", Type: ""}, {Name: "payload", In: "body", Type: ""}}
	second := apiTestOperation()
	second.Path = "/items"
	second.OperationID = "items.other"
	r.APIOperations("items", first, second)
	want := strings.Join([]string{
		`invalid API method "BROKEN"`,
		"missing or invalid API metadata for BROKEN /api/items/{id}",
		"invalid or duplicate success response 201 for BROKEN /api/items/{id}",
		"invalid or duplicate success response 202 for BROKEN /api/items/{id}",
		"invalid or duplicate API error 100 for BROKEN /api/items/{id}",
		"invalid or duplicate API error 101 for BROKEN /api/items/{id}",
		`invalid path parameter "id"`,
		`invalid parameter location "body"`,
		`invalid API path "/items"`,
	}, "\n")
	for range 3 {
		if err := r.validateAPIOperations(); err == nil || err.Error() != want {
			t.Fatalf("API errors = %v; want %s", err, want)
		}
	}
	if len(r.errors) != 0 {
		t.Fatal("validation added errors to registration state")
	}
}

func TestAPIOperationValidationKeepsSingleProblemDiagnostic(t *testing.T) {
	r := New("items")
	operation := apiTestOperation()
	operation.Summary = ""
	r.APIOperations("items", operation)
	want := "missing or invalid API metadata for POST /api/items/{id}"
	if err := r.validateAPIOperations(); err == nil || err.Error() != want {
		t.Fatalf("single API error = %v; want %s", err, want)
	}
}

type apiTestItem struct {
	ID       string         `json:"id"`
	Name     string         `json:"name"`
	Optional *string        `json:"optional,omitempty"`
	Hidden   string         `json:"-"`
	Created  time.Time      `json:"created"`
	Children []*apiTestItem `json:"children"`
}
type apiTestRequest struct {
	Name   string   `json:"name"`
	Labels []string `json:"labels,omitempty"`
}
type apiTestList struct {
	Data  []apiTestItem `json:"data"`
	Total int           `json:"total"`
	Page  int           `json:"page"`
}

type apiTestNullableResult struct {
	ID       string                   `json:"id"`
	Total    int                      `json:"total"`
	Children []*apiTestNullableResult `json:"children"`
}

// apiSchemaAccepts models only the OpenAPI 3.0 schema keywords used below.
// nullable adds null to an explicit type; allOf/anyOf and enum still apply.
func apiSchemaAccepts(document, schema map[string]any, value any) bool {
	if reference, ok := schema["$ref"].(string); ok {
		definitions := document["components"].(map[string]any)["schemas"].(map[string]any)
		return apiSchemaAccepts(document, definitions[strings.TrimPrefix(reference, "#/components/schemas/")].(map[string]any), value)
	}
	if values, ok := schema["enum"].([]any); ok {
		matched := false
		for _, allowed := range values {
			matched = matched || reflect.DeepEqual(value, allowed)
		}
		if !matched {
			return false
		}
	}
	if alternatives, ok := schema["anyOf"].([]any); ok {
		matched := false
		for _, alternative := range alternatives {
			matched = matched || apiSchemaAccepts(document, alternative.(map[string]any), value)
		}
		if !matched {
			return false
		}
	}
	if constraints, ok := schema["allOf"].([]any); ok {
		for _, constraint := range constraints {
			if !apiSchemaAccepts(document, constraint.(map[string]any), value) {
				return false
			}
		}
	}
	if kind, ok := schema["type"].(string); ok {
		if value == nil {
			return schema["nullable"] == true
		}
		switch kind {
		case "object":
			object, ok := value.(map[string]any)
			if !ok {
				return false
			}
			if required, ok := schema["required"].([]any); ok {
				for _, name := range required {
					if _, exists := object[name.(string)]; !exists {
						return false
					}
				}
			}
			if properties, ok := schema["properties"].(map[string]any); ok {
				for name, property := range properties {
					if child, exists := object[name]; exists && !apiSchemaAccepts(document, property.(map[string]any), child) {
						return false
					}
				}
			}
		case "array":
			items, ok := value.([]any)
			if !ok {
				return false
			}
			for _, item := range items {
				if !apiSchemaAccepts(document, schema["items"].(map[string]any), item) {
					return false
				}
			}
		case "string":
			if _, ok := value.(string); !ok {
				return false
			}
		case "integer":
			if number, ok := value.(float64); !ok || number != float64(int64(number)) {
				return false
			}
		default:
			panic("test evaluator does not support type " + kind)
		}
	}
	return true
}

func TestOpenAPINullableReferencesRespectOpenAPI30Semantics(t *testing.T) {
	type reportStatus struct {
		Result *apiTestNullableResult `json:"result"`
	}
	r := New("items")
	operation := apiTestOperation()
	operation.Response = reportStatus{}
	r.APIOperations("items", operation)
	data, err := r.OpenAPI("Example", "1", []APIRoute{{Method: operation.Method, Path: operation.Path}})
	if err != nil {
		t.Fatal(err)
	}
	document := decodeAPIDocument(t, data)
	op := document["paths"].(map[string]any)[operation.Path].(map[string]any)["post"].(map[string]any)
	response := op["responses"].(map[string]any)["200"].(map[string]any)
	root := response["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	for _, test := range []struct {
		json  string
		valid bool
	}{
		{`{"result":null}`, true},
		{`{"result":{"id":"one","total":1,"children":[]}}`, true},
		{`{"result":{"id":"one","total":1,"children":[null,{"id":"two","total":2,"children":[]}]}}`, true},
		{`{"result":{"id":"one","total":1,"children":null}}`, true},
		{`{"result":42}`, false}, {`{"result":"value"}`, false}, {`{"result":[]}`, false}, {`{"result":true}`, false},
		{`{}`, false}, {`{"result":{}}`, false}, {`{"result":{"total":1,"children":[]}}`, false},
		{`{"result":{"id":"one","total":1,"children":[{}]}}`, false},
	} {
		t.Run(test.json, func(t *testing.T) {
			var value any
			if err := json.Unmarshal([]byte(test.json), &value); err != nil {
				t.Fatal(err)
			}
			if accepted := apiSchemaAccepts(document, root, value); accepted != test.valid {
				t.Fatalf("schema accepts %s = %v; want %v", test.json, accepted, test.valid)
			}
		})
	}
	object := resolveAPISchema(t, document, root)
	result := object["properties"].(map[string]any)["result"].(map[string]any)
	alternatives, ok := result["anyOf"].([]any)
	if !ok || len(alternatives) != 2 {
		t.Fatalf("nullable reference must have two anyOf branches: %#v", result)
	}
	base, ok := alternatives[0].(map[string]any)["$ref"].(string)
	if !ok {
		t.Fatalf("first branch is not an unmodified reference: %#v", alternatives[0])
	}
	nullBranch := alternatives[1].(map[string]any)
	if !reflect.DeepEqual(nullBranch, map[string]any{"type": "object", "nullable": true, "enum": []any{nil}}) {
		t.Fatalf("invalid null-only branch: %#v", nullBranch)
	}
	component := document["components"].(map[string]any)["schemas"].(map[string]any)[strings.TrimPrefix(base, "#/components/schemas/")].(map[string]any)
	if apiSchemaAccepts(document, component, nil) || component["nullable"] == true {
		t.Fatal("nullable use changed the non-null component")
	}
	if component["properties"].(map[string]any)["id"].(map[string]any)["x-starter-id"] != true {
		t.Fatal("ID marker lost")
	}
}

func TestOpenAPIPointerQueryStructKeepsItsFields(t *testing.T) {
	type query struct {
		Page   int    `json:"page"`
		Search string `json:"search,omitempty"`
	}
	r := New("items")
	r.APIOperations("items", APIOperation{Method: "GET", Path: "/api/items", OperationID: "items.pointer_query", Summary: "List items", Request: (*query)(nil), Response: apiTestList{}})
	data, err := r.OpenAPI("Example", "1", []APIRoute{{Method: "GET", Path: "/api/items"}})
	if err != nil {
		t.Fatal(err)
	}
	document := decodeAPIDocument(t, data)
	operation := document["paths"].(map[string]any)["/api/items"].(map[string]any)["get"].(map[string]any)
	parameters := operation["parameters"].([]any)
	if len(parameters) != 2 {
		t.Fatal(parameters)
	}
	if page := parameters[0].(map[string]any); page["name"] != "page" || page["required"] != true || page["schema"].(map[string]any)["type"] != "integer" {
		t.Fatal(page)
	}
	if search := parameters[1].(map[string]any); search["name"] != "search" || search["required"] != false {
		t.Fatal(search)
	}
}

func apiTestOperation() APIOperation {
	return APIOperation{Method: "POST", Path: "/api/items/{id}", OperationID: "items.update", Summary: "Update item", Request: apiTestRequest{}, Response: (*apiTestItem)(nil), Ability: "items.records.manage", Errors: []APIError{{Status: 422, Description: "Validation failed"}}}
}
func decodeAPIDocument(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	var checkReferences func(any)
	checkReferences = func(value any) {
		switch node := value.(type) {
		case map[string]any:
			if reference, ok := node["$ref"].(string); ok {
				if !strings.HasPrefix(reference, "#/components/schemas/") {
					t.Fatalf("unexpected reference %s", reference)
				}
				definitions := v["components"].(map[string]any)["schemas"].(map[string]any)
				if _, exists := definitions[strings.TrimPrefix(reference, "#/components/schemas/")]; !exists {
					t.Fatalf("unresolved reference %s", reference)
				}
			}
			for _, child := range node {
				checkReferences(child)
			}
		case []any:
			for _, child := range node {
				checkReferences(child)
			}
		}
	}
	checkReferences(v)
	return v
}
func resolveAPISchema(t *testing.T, document map[string]any, value any) map[string]any {
	t.Helper()
	s := value.(map[string]any)
	if ref, ok := s["$ref"].(string); ok {
		return document["components"].(map[string]any)["schemas"].(map[string]any)[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	if all, ok := s["allOf"].([]any); ok {
		return resolveAPISchema(t, document, all[0])
	}
	if alternatives, ok := s["anyOf"].([]any); ok {
		return resolveAPISchema(t, document, alternatives[0])
	}
	return s
}
func TestOpenAPITypedSchemasAndDeterminism(t *testing.T) {
	r := New("items")
	r.APIOperations("items", apiTestOperation())
	routes := []APIRoute{{Method: "POST", Path: "/api/items/{id}"}, {Method: "GET", Path: "/page"}}
	b, err := r.OpenAPI("Example", "1", routes)
	if err != nil {
		t.Fatal(err)
	}
	again, err := r.OpenAPI("Example", "1", routes)
	if err != nil || !bytes.Equal(b, again) {
		t.Fatalf("non-deterministic: %v", err)
	}
	d := decodeAPIDocument(t, b)
	if d["openapi"] != "3.0.3" {
		t.Fatal(d["openapi"])
	}
	op := d["paths"].(map[string]any)["/api/items/{id}"].(map[string]any)["post"].(map[string]any)
	if op["operationId"] != "items.update" || op["x-ability"] != "items.records.manage" {
		t.Fatal(op)
	}
	params := op["parameters"].([]any)
	p := params[0].(map[string]any)
	if p["name"] != "id" || p["required"] != true || p["schema"].(map[string]any)["type"] != "string" {
		t.Fatal(p)
	}
	response := op["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"]
	s := resolveAPISchema(t, d, response)
	props := s["properties"].(map[string]any)
	if props["id"].(map[string]any)["type"] != "string" || props["created"].(map[string]any)["format"] != "date-time" {
		t.Fatal(props)
	}
	if _, ok := props["Hidden"]; ok {
		t.Fatal("hidden field exposed")
	}
	if props["optional"].(map[string]any)["nullable"] != true {
		t.Fatal(props["optional"])
	}
	for _, name := range s["required"].([]any) {
		if name == "optional" {
			t.Fatal("optional field required")
		}
	}
	children := props["children"].(map[string]any)
	if children["type"] != "array" {
		t.Fatal(children)
	}
	resolveAPISchema(t, d, children["items"])
	validation := op["responses"].(map[string]any)["422"].(map[string]any)
	es := resolveAPISchema(t, d, validation["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
	if es["properties"].(map[string]any)["message"] == nil || es["properties"].(map[string]any)["errors"] == nil {
		t.Fatal(es)
	}
	body := op["requestBody"].(map[string]any)
	if body["required"] != true {
		t.Fatal(body)
	}
}

type apiTestEmbedded struct {
	Note string `json:"note,omitempty"`
}
type apiTestEmbeddedResponse struct {
	apiTestEmbedded
	ID string `json:"id"`
}

func TestOpenAPIEmbeddedOptionalFieldsAndNoContent(t *testing.T) {
	r := New("items")
	o := apiTestOperation()
	o.Response = apiTestEmbeddedResponse{}
	r.APIOperations("items", o, APIOperation{Method: "DELETE", Path: "/api/items/{id}", OperationID: "items.delete", Summary: "Delete item", Status: 204})
	b, err := r.OpenAPI("Example", "1", []APIRoute{{"POST", "/api/items/{id}"}, {"DELETE", "/api/items/{id}"}})
	if err != nil {
		t.Fatal(err)
	}
	d := decodeAPIDocument(t, b)
	path := d["paths"].(map[string]any)["/api/items/{id}"].(map[string]any)
	deleted := path["delete"].(map[string]any)["responses"].(map[string]any)["204"].(map[string]any)
	if _, ok := deleted["content"]; ok {
		t.Fatal("204 body documented")
	}
	created := path["post"].(map[string]any)["responses"].(map[string]any)["200"].(map[string]any)
	s := resolveAPISchema(t, d, created["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
	if s["properties"].(map[string]any)["note"] == nil {
		t.Fatal("embedded field missing")
	}
	if !reflect.DeepEqual(s["required"], []any{"id"}) {
		t.Fatal(s["required"])
	}
}

func TestAPIRouteCoverage(t *testing.T) {
	for _, tc := range []struct {
		name       string
		operations []APIOperation
		routes     []APIRoute
		want       string
	}{
		{"missing", nil, []APIRoute{{"GET", "/api/items"}}, "missing"},
		{"stale", []APIOperation{apiTestOperation()}, nil, "unregistered"},
		{"duplicate", []APIOperation{apiTestOperation(), apiTestOperation()}, []APIRoute{{"POST", "/api/items/{id}"}}, "duplicate"},
		{"router duplicate", []APIOperation{apiTestOperation()}, []APIRoute{{"POST", "/api/items/{id}"}, {"POST", "/api/items/{id}"}}, "duplicate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New("items")
			r.APIOperations("items", tc.operations...)
			err := r.ValidateAPIRoutes(tc.routes)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, err)
			}
		})
	}
}
func TestAPIOperationValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*APIOperation)
	}{
		{"empty operation ID", func(o *APIOperation) { o.OperationID = "" }},
		{"empty summary", func(o *APIOperation) { o.Summary = "" }},
		{"page path", func(o *APIOperation) { o.Path = "/items" }},
		{"method", func(o *APIOperation) { o.Method = "ANY" }},
		{"missing response", func(o *APIOperation) { o.Response = nil }},
		{"bad status", func(o *APIOperation) { o.Status = 700 }},
		{"bad errors", func(o *APIOperation) { o.Errors = []APIError{{Status: 200, Description: "bad"}} }},
		{"duplicate errors", func(o *APIOperation) { o.Errors = append(o.Errors, o.Errors[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New("items")
			o := apiTestOperation()
			tc.mutate(&o)
			r.APIOperations("items", o)
			if err := r.Validate(); err == nil {
				t.Fatal("invalid operation accepted")
			}
		})
	}
	r := New("items")
	a, b := apiTestOperation(), apiTestOperation()
	b.Path = "/api/other"
	r.APIOperations("items", a, b)
	if err := r.Validate(); err == nil {
		t.Fatal("duplicate operation ID accepted")
	}
}
func TestAPIOperationOwnershipFreezeResetAndSnapshot(t *testing.T) {
	r := New("items")
	r.APIOperations("other", apiTestOperation())
	if r.Validate() == nil {
		t.Fatal("unknown owner accepted")
	}
	r = New("items")
	o := apiTestOperation()
	r.APIOperations("items", o)
	o.Errors[0].Description = "mutated"
	list, err := r.APIOperationList()
	if err != nil || list[0].Errors[0].Description != "Validation failed" {
		t.Fatalf("%v %v", list, err)
	}
	list[0].Errors[0].Description = "again"
	list, _ = r.APIOperationList()
	if list[0].Errors[0].Description != "Validation failed" {
		t.Fatal("snapshot aliases registry")
	}
	r.runtimeDone = true
	r.APIOperations("items", apiTestOperation())
	if r.Validate() == nil {
		t.Fatal("late registration accepted")
	}
	previous := Current()
	t.Cleanup(func() { current = previous })
	Reset("items")
	APIOperations("items", apiTestOperation())
	Reset("items")
	list, err = Current().APIOperationList()
	if err != nil || len(list) != 0 {
		t.Fatalf("reset retained operations: %v %v", list, err)
	}
}
func TestOpenAPIQueryPaginationAndUnsupportedTypes(t *testing.T) {
	type query struct {
		Page   int    `json:"page,omitempty"`
		Search string `json:"search"`
	}
	r := New("items")
	r.APIOperations("items", APIOperation{Method: "GET", Path: "/api/items", OperationID: "items.index", Summary: "List items", Request: reflect.TypeFor[query](), Response: apiTestList{}})
	b, err := r.OpenAPI("Example", "1", []APIRoute{{"GET", "/api/items"}})
	if err != nil {
		t.Fatal(err)
	}
	d := decodeAPIDocument(t, b)
	op := d["paths"].(map[string]any)["/api/items"].(map[string]any)["get"].(map[string]any)
	if _, ok := op["requestBody"]; ok {
		t.Fatal("GET has body")
	}
	if len(op["parameters"].([]any)) != 2 {
		t.Fatal(op)
	}
	response := op["responses"].(map[string]any)["200"].(map[string]any)
	schema := resolveAPISchema(t, d, response["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
	properties := schema["properties"].(map[string]any)
	if properties["total"].(map[string]any)["type"] != "integer" || properties["page"].(map[string]any)["type"] != "integer" || properties["data"].(map[string]any)["type"] != "array" {
		t.Fatal(properties)
	}
	for _, response := range []any{struct {
		Value chan int `json:"value"`
	}{}} {
		r := New("items")
		o := apiTestOperation()
		o.Response = response
		r.APIOperations("items", o)
		if _, err := r.OpenAPI("Example", "1", []APIRoute{{"POST", "/api/items/{id}"}}); err == nil {
			t.Fatalf("unsupported type accepted %T", response)
		}
	}
	r = New("items")
	o := apiTestOperation()
	o.Response = struct {
		ID uint `json:"id,string"`
	}{}
	r.APIOperations("items", o)
	if _, err := r.OpenAPI("Example", "1", []APIRoute{{"POST", "/api/items/{id}"}}); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAPIIdentifierWireCompatibility(t *testing.T) {
	type identifiers struct {
		ID       uint   `json:"id"`
		OwnerID  int64  `json:"owner_id"`
		TokenID  string `json:"tokenId"`
		IDs      []uint `json:"ids"`
		QuotedID uint   `json:"quoted_id,string"`
		Grid     int    `json:"grid"`
	}
	r := New("items")
	o := apiTestOperation()
	o.Response = identifiers{}
	r.APIOperations("items", o)
	b, err := r.OpenAPI("Example", "1", []APIRoute{{o.Method, o.Path}})
	if err != nil {
		t.Fatal(err)
	}
	d := decodeAPIDocument(t, b)
	op := d["paths"].(map[string]any)[o.Path].(map[string]any)["post"].(map[string]any)
	response := op["responses"].(map[string]any)["200"].(map[string]any)
	schema := resolveAPISchema(t, d, response["content"].(map[string]any)["application/json"].(map[string]any)["schema"])
	properties := schema["properties"].(map[string]any)
	for _, name := range []string{"id", "owner_id", "tokenId", "ids", "quoted_id"} {
		if properties[name].(map[string]any)["x-starter-id"] != true {
			t.Fatalf("%s missing ID marker", name)
		}
	}
	for _, name := range []string{"id", "owner_id"} {
		field := properties[name].(map[string]any)
		if field["type"] != "integer" || field["format"] != "int64" || !strings.Contains(field["description"].(string), "2^53") {
			t.Fatal(field)
		}
	}
	if properties["tokenId"].(map[string]any)["type"] != "string" || properties["quoted_id"].(map[string]any)["type"] != "string" {
		t.Fatal(properties)
	}
	items := properties["ids"].(map[string]any)["items"].(map[string]any)
	if items["type"] != "integer" || items["format"] != "int64" {
		t.Fatal(items)
	}
	if _, exists := properties["grid"].(map[string]any)["x-starter-id"]; exists {
		t.Fatal("grid mistaken for ID")
	}
	if op["parameters"].([]any)[0].(map[string]any)["schema"].(map[string]any)["x-starter-id"] != true {
		t.Fatal("path ID lacks marker")
	}
}

func TestOpenAPIIgnoresRegistrationOrder(t *testing.T) {
	first, second := apiTestOperation(), apiTestOperation()
	second.Path, second.OperationID = "/api/other/{id}", "items.other"
	routes := []APIRoute{{first.Method, first.Path}, {second.Method, second.Path}}
	a, b := New("items"), New("items")
	a.APIOperations("items", first, second)
	b.APIOperations("items", second, first)
	x, err := a.OpenAPI("Example", "1", routes)
	if err != nil {
		t.Fatal(err)
	}
	y, err := b.OpenAPI("Example", "1", routes)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(x, y) {
		t.Fatal("registration order changed OpenAPI output")
	}
}

func TestOpenAPIPublicOperationsAndAdditionalSuccess(t *testing.T) {
	r := New("access")
	r.APIOperations("access", APIOperation{Method: "POST", Path: "/api/login", OperationID: "access.login", Summary: "Sign in", Public: true, Response: struct {
		Message string `json:"message"`
	}{}, Responses: []APIResponse{{Status: 202, Description: "Two-factor verification required", Response: struct {
		TwoFactor bool `json:"two_factor"`
	}{}}}})
	data, err := r.OpenAPI("API", "0.2", []APIRoute{{Method: "POST", Path: "/api/login"}})
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	operation := document["paths"].(map[string]any)["/api/login"].(map[string]any)["post"].(map[string]any)
	if len(operation["security"].([]any)) != 0 {
		t.Fatal("public login documented as requiring bearer auth")
	}
	if operation["responses"].(map[string]any)["202"] == nil {
		t.Fatal("second-factor success shape omitted")
	}
}

func TestOpenAPIExplicitNonconventionalIdentifiers(t *testing.T) {
	r := New("reference")
	r.APIOperations("reference", APIOperation{Method: "GET", Path: "/api/reference/{holiday}", OperationID: "reference.holiday", Summary: "Read holiday", Parameters: []APIParameter{{Name: "holiday", In: "path", Type: "", Required: true, Identifier: true}}, Response: struct {
		Ref string `json:"reference" openapi:"id"`
	}{}})
	data, err := r.OpenAPI("API", "0.2", []APIRoute{{Method: "GET", Path: "/api/reference/{holiday}"}})
	if err != nil {
		t.Fatal(err)
	}
	document := decodeAPIDocument(t, data)
	operation := document["paths"].(map[string]any)["/api/reference/{holiday}"].(map[string]any)["get"].(map[string]any)
	parameter := operation["parameters"].([]any)[0].(map[string]any)
	if parameter["schema"].(map[string]any)["x-starter-id"] != true {
		t.Fatal("nonconventional path ID unmarked")
	}
	if !bytes.Contains(data, []byte(`"reference": {`)) || bytes.Count(data, []byte(`"x-starter-id": true`)) < 2 {
		t.Fatal("explicit field identifier unmarked")
	}
}

func TestOpenAPICoversNativeAutomaticHeadWithoutDuplicateTypes(t *testing.T) {
	r := New("items")
	r.APIOperations("items", APIOperation{Method: "GET", Path: "/api/items", OperationID: "items.list", Summary: "List items", Response: apiTestList{}})
	data, err := r.OpenAPI("API", "0.2", []APIRoute{{Method: "GET", Path: "/api/items"}, {Method: "HEAD", Path: "/api/items"}})
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAPIDocument(t, data)
	ops := doc["paths"].(map[string]any)["/api/items"].(map[string]any)
	if ops["get"] == nil || ops["head"] == nil {
		t.Fatal("automatic HEAD is not covered")
	}
	if ops["head"].(map[string]any)["operationId"] != "items.list.head" {
		t.Fatal("unstable HEAD operation identifier")
	}
}

func TestOpenAPIActorAuditIdentifiersCarryPrecisionMarkers(t *testing.T) {
	type audited struct {
		CreatedBy *uint `json:"created_by,omitempty"`
		UpdatedBy *uint `json:"updated_by,omitempty"`
	}
	registry := New("items")
	registry.APIOperations("items", APIOperation{Method: "GET", Path: "/api/items", OperationID: "items.audit", Summary: "Read audit metadata", Response: audited{}})
	data, err := registry.OpenAPI("API", "0.2", []APIRoute{{Method: "GET", Path: "/api/items"}})
	if err != nil {
		t.Fatal(err)
	}
	document := decodeAPIDocument(t, data)
	operation := document["paths"].(map[string]any)["/api/items"].(map[string]any)["get"].(map[string]any)
	schema := operation["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	reference := schema["$ref"].(string)
	object := document["components"].(map[string]any)["schemas"].(map[string]any)[strings.TrimPrefix(reference, "#/components/schemas/")].(map[string]any)
	for _, field := range []string{"created_by", "updated_by"} {
		value := object["properties"].(map[string]any)[field].(map[string]any)
		if value["x-starter-id"] != true || value["format"] != "int64" || value["nullable"] != true || !strings.Contains(value["description"].(string), "2^53") {
			t.Fatalf("unmarked actor ID %s: %v", field, value)
		}
	}
}

func TestAPIOperationForMatchesLiveRoutePatterns(t *testing.T) {
	r := New("demo")
	r.APIOperations("demo",
		APIOperation{Method: "get", Path: "/api/demo/{id}", OperationID: "demo.show", Summary: "Show", Response: struct{}{}, Ability: "demo.items.view"},
		APIOperation{Method: "POST", Path: "/api/demo", OperationID: "demo.create", Summary: "Create", Response: struct{}{}, Ability: "demo.items.create"},
	)
	for _, tc := range []struct {
		method, pattern, ability string
		found                    bool
	}{
		{"GET", "/api/demo/:id", "demo.items.view", true},
		{"GET", "/api/demo/{id}", "demo.items.view", true},
		{"HEAD", "/api/demo/:id", "demo.items.view", true},
		{"post", "/api/demo", "demo.items.create", true},
		{"PUT", "/api/demo/:id", "", false},
		{"GET", "/api/demo", "", false},
		{"GET", "", "", false},
	} {
		operation, found := r.APIOperationFor(tc.method, tc.pattern)
		if found != tc.found || operation.Ability != tc.ability {
			t.Fatalf("%s %s: %v %q", tc.method, tc.pattern, found, operation.Ability)
		}
	}
}

func TestAnyPrincipalExcludesPublicAndAbility(t *testing.T) {
	for _, operation := range []APIOperation{
		{Method: "GET", Path: "/api/demo", OperationID: "demo.read", Summary: "Read", Response: struct{}{}, AnyPrincipal: true, Public: true},
		{Method: "GET", Path: "/api/demo", OperationID: "demo.read", Summary: "Read", Response: struct{}{}, AnyPrincipal: true, Ability: "demo.items.view"},
	} {
		r := New("demo")
		r.APIOperations("demo", operation)
		if err := r.validateAPIOperations(); err == nil {
			t.Fatal("conflicting admission metadata accepted")
		}
	}
}

// Bearer admission (core/http BearerCSRF) and the document must agree: an
// identity-only operation is session-only, never advertised to tokens.
func TestOpenAPISecurityMatchesBearerAdmission(t *testing.T) {
	type out struct {
		OK bool `json:"ok"`
	}
	r := New("help")
	r.APIOperations("help",
		APIOperation{Method: "POST", Path: "/api/help/progress", OperationID: "help.progress", Summary: "Save own progress", Response: out{}},
		APIOperation{Method: "GET", Path: "/api/help/checklist", OperationID: "help.checklist", Summary: "Own checklist", Response: out{}},
		APIOperation{Method: "GET", Path: "/api/items", OperationID: "help.items", Summary: "Items", Ability: "help.items.view", Response: out{}},
		APIOperation{Method: "GET", Path: "/api/me", OperationID: "help.me", Summary: "Principal", AnyPrincipal: true, Response: out{}},
		APIOperation{Method: "POST", Path: "/api/login", OperationID: "help.login", Summary: "Sign in", Public: true, Response: out{}},
	)
	routes := []APIRoute{{"POST", "/api/help/progress"}, {"GET", "/api/help/checklist"}, {"GET", "/api/items"}, {"GET", "/api/me"}, {"POST", "/api/login"}}
	data, err := r.OpenAPI("API", "0.2", routes)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	paths := document["paths"].(map[string]any)
	op := func(path, method string) map[string]any { return paths[path].(map[string]any)[method].(map[string]any) }
	schemes := func(operation map[string]any) []string {
		names := []string{}
		for _, requirement := range operation["security"].([]any) {
			for name := range requirement.(map[string]any) {
				names = append(names, name)
			}
		}
		return names
	}
	for _, tc := range []struct {
		path, method string
		want         []string
		csrf         bool
	}{
		{"/api/help/progress", "post", []string{"sessionCookie"}, true},
		{"/api/help/checklist", "get", []string{"sessionCookie"}, false},
		{"/api/items", "get", []string{"bearerAuth", "sessionCookie"}, false},
		{"/api/me", "get", []string{"bearerAuth", "sessionCookie"}, false},
		{"/api/login", "post", []string{}, true},
	} {
		operation := op(tc.path, tc.method)
		if got := schemes(operation); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Fatalf("%s %s security = %v, want %v", tc.method, tc.path, got, tc.want)
		}
		if _, csrf := operation["x-csrf-header"]; csrf != tc.csrf {
			t.Fatalf("%s %s x-csrf-header present=%v", tc.method, tc.path, csrf)
		}
	}
	defined := document["components"].(map[string]any)["securitySchemes"].(map[string]any)
	cookie, ok := defined["sessionCookie"].(map[string]any)
	if !ok || cookie["type"] != "apiKey" || cookie["in"] != "cookie" || defined["bearerAuth"] == nil {
		t.Fatalf("security schemes = %v", defined)
	}
}
