package module

import (
	"encoding/json"
	"errors"
	"fmt"
	corecontracts "github.com/gorazana/core/contracts"
	"net/http"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// APIOperation describes an actual JSON endpoint. Request and Response accept a
// Go value (including a typed nil pointer) or reflect.Type. Nil Request means no
// payload. GET/HEAD requests become query parameters; other requests are JSON.
// Status defaults to 200; only 204 may omit Response. Ability never replaces
// the owning route's Gate check. For bearer credentials it is also the
// admission rule (core/http BearerCSRF): a token reaches only a non-public
// operation whose Ability its scope currently allows, or one marked
// AnyPrincipal. Identity-only operations stay session-only.
type APIOperation struct {
	Method, Path, OperationID, Summary string
	Request, Response                  any
	Ability                            string
	// AnyPrincipal admits every authenticated principal, including a bearer
	// credential without a matching scope (non-personal, read-only data).
	AnyPrincipal bool
	Errors       []APIError
	Status       int
	Parameters   []APIParameter
	Public       bool
	Responses    []APIResponse
}

// APIResponse documents an additional successful branch, such as a 202
// second-factor challenge alongside the ordinary 200 sign-in response.
type APIResponse struct {
	Status      int
	Description string
	Response    any
}

// APIError uses the shared message/errors envelope unless Response is supplied.
type APIError struct {
	Status      int
	Description string
	Response    any
}

// APIParameter describes a non-body input. Path parameters are inferred as
// required strings unless explicitly supplied. Type accepts a Go value or type.
type APIParameter struct {
	Name, In, Description string
	Type                  any
	Required              bool
	Identifier            bool
}

// APIRoute is the method and path from the live router, without middleware data.
type APIRoute struct{ Method, Path string }

// APIOperations registers module-owned, code-first endpoint metadata.
func APIOperations(owner string, operations ...APIOperation) {
	current.APIOperations(owner, operations...)
}

func (r *Registry) APIOperations(owner string, operations ...APIOperation) {
	if !r.owner(owner) {
		return
	}
	for _, operation := range operations {
		operation.Method = strings.ToUpper(operation.Method)
		r.apiOperations = append(r.apiOperations, entry[APIOperation]{owner: owner, value: copyAPIOperation(operation)})
	}
}

// APIOperationFor returns the operation registered for a live route pattern,
// written with Gin (":name") or OpenAPI ("{name}") parameters. HEAD falls back
// to its GET, as the router does. The registry is immutable after boot.
func APIOperationFor(method, pattern string) (APIOperation, bool) {
	return current.APIOperationFor(method, pattern)
}

func (r *Registry) APIOperationFor(method, pattern string) (APIOperation, bool) {
	pattern = apiGinParameter.ReplaceAllString(pattern, "{$1}")
	methods := []string{strings.ToUpper(method)}
	if methods[0] == "HEAD" {
		methods = append(methods, "GET")
	}
	for _, m := range methods {
		for _, e := range r.apiOperations {
			if e.value.Method == m && e.value.Path == pattern {
				return copyAPIOperation(e.value), true
			}
		}
	}
	return APIOperation{}, false
}

var apiGinParameter = regexp.MustCompile(`:([A-Za-z_][A-Za-z0-9_]*)`)

func copyAPIOperation(operation APIOperation) APIOperation {
	operation.Errors = append([]APIError(nil), operation.Errors...)
	operation.Parameters = append([]APIParameter(nil), operation.Parameters...)
	operation.Responses = append([]APIResponse(nil), operation.Responses...)
	return operation
}

var apiPathParameter = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)\}`)
var apiOperationID = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

func apiRouteKey(method, path string) string { return strings.ToUpper(method) + " " + path }
func apiStatus(operation APIOperation) int {
	if operation.Status == 0 {
		return http.StatusOK
	}
	return operation.Status
}

func (r *Registry) validateAPIOperations() error {
	var problems []error
	ids, routes := map[string]bool{}, map[string]bool{}
	for _, item := range r.apiOperations {
		o := item.value
		key := apiRouteKey(o.Method, o.Path)
		if !strings.HasPrefix(o.Path, "/api/") || strings.ContainsAny(o.Path, "?# ") || strings.Contains(o.Path, "//") || strings.ContainsAny(apiPathParameter.ReplaceAllString(o.Path, ""), "{}") {
			problems = append(problems, fmt.Errorf("invalid API path %q", o.Path))
		}
		switch o.Method {
		case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE":
		default:
			problems = append(problems, fmt.Errorf("invalid API method %q", o.Method))
		}
		if !apiOperationID.MatchString(o.OperationID) || strings.TrimSpace(o.Summary) == "" {
			problems = append(problems, fmt.Errorf("missing or invalid API metadata for %s", key))
		}
		if o.AnyPrincipal && (o.Public || o.Ability != "") {
			problems = append(problems, fmt.Errorf("AnyPrincipal excludes Public and Ability for %s", key))
		}
		if ids[o.OperationID] {
			problems = append(problems, fmt.Errorf("duplicate API operation ID %q", o.OperationID))
		}
		ids[o.OperationID] = true
		if routes[key] {
			problems = append(problems, fmt.Errorf("duplicate API metadata for %s", key))
		}
		routes[key] = true
		status := apiStatus(o)
		if status < 200 || status > 299 || (status != 204 && apiType(o.Response) == nil) || (status == 204 && apiType(o.Response) != nil) {
			problems = append(problems, fmt.Errorf("invalid response metadata for %s", key))
		}
		errors := map[int]bool{}
		successes := map[int]bool{status: true}
		for _, response := range o.Responses {
			if response.Status < 200 || response.Status > 299 || successes[response.Status] || strings.TrimSpace(response.Description) == "" || (response.Status != 204 && apiType(response.Response) == nil) || (response.Status == 204 && apiType(response.Response) != nil) {
				problems = append(problems, fmt.Errorf("invalid or duplicate success response %d for %s", response.Status, key))
			}
			successes[response.Status] = true
		}
		for _, e := range o.Errors {
			if e.Status < 400 || e.Status > 599 || strings.TrimSpace(e.Description) == "" || errors[e.Status] {
				problems = append(problems, fmt.Errorf("invalid or duplicate API error %d for %s", e.Status, key))
			}
			errors[e.Status] = true
		}
		parameters := map[string]bool{}
		for _, p := range o.Parameters {
			pk := p.In + " " + p.Name
			if p.Name == "" || apiType(p.Type) == nil || parameters[pk] {
				problems = append(problems, fmt.Errorf("invalid or duplicate API parameter %q for %s", pk, key))
			}
			switch p.In {
			case "path":
				if !p.Required || !strings.Contains(o.Path, "{"+p.Name+"}") {
					problems = append(problems, fmt.Errorf("invalid path parameter %q", p.Name))
				}
			case "query", "header", "cookie":
			default:
				problems = append(problems, fmt.Errorf("invalid parameter location %q", p.In))
			}
			parameters[pk] = true
		}
	}
	return errors.Join(problems...)
}

// APIOperationList returns a defensive snapshot, sorted by path and method.
func (r *Registry) APIOperationList() ([]APIOperation, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	out := make([]APIOperation, 0, len(r.apiOperations))
	for _, e := range r.apiOperations {
		out = append(out, copyAPIOperation(e.value))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path == out[j].Path {
			return out[i].Method < out[j].Method
		}
		return out[i].Path < out[j].Path
	})
	return out, nil
}

// ValidateAPIRoutes compares metadata with the live router in both directions.
// Non-API routes are ignored. Supply the complete router list, including routes
// from disabled/optional module compositions only when they are registered.
func (r *Registry) ValidateAPIRoutes(routes []APIRoute) error {
	operations, err := r.APIOperationList()
	if err != nil {
		return err
	}
	actual := map[string]bool{}
	for _, route := range routes {
		if !strings.HasPrefix(route.Path, "/api/") {
			continue
		}
		key := apiRouteKey(route.Method, route.Path)
		if actual[key] {
			return fmt.Errorf("duplicate API router route %s", key)
		}
		actual[key] = true
	}
	for _, o := range operations {
		key := apiRouteKey(o.Method, o.Path)
		if !actual[key] {
			return fmt.Errorf("API metadata for unregistered route %s", key)
		}
		delete(actual, key)
	}
	// Gin's Get registration also registers HEAD. Its contract is derived from
	// that GET's Go types, unless a module explicitly annotated HEAD itself.
	for _, o := range operations {
		if o.Method == "GET" {
			delete(actual, apiRouteKey("HEAD", o.Path))
		}
	}
	missing := make([]string, 0, len(actual))
	for key := range actual {
		missing = append(missing, key)
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return fmt.Errorf("missing API metadata for %s", strings.Join(missing, ", "))
	}
	return nil
}

// OpenAPI generates deterministic OpenAPI 3.0.3 JSON only after coverage passes.
// Schemas are reflected from Go JSON types. Existing numeric identifiers retain
// their wire type and carry a JavaScript precision warning and an ID marker.
func (r *Registry) OpenAPI(title, version string, routes []APIRoute) ([]byte, error) {
	if strings.TrimSpace(title) == "" || strings.TrimSpace(version) == "" {
		return nil, fmt.Errorf("OpenAPI title and version are required")
	}
	if err := r.ValidateAPIRoutes(routes); err != nil {
		return nil, err
	}
	operations, _ := r.APIOperationList()
	registered, annotated, ids := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, route := range routes {
		registered[apiRouteKey(route.Method, route.Path)] = true
	}
	for _, operation := range operations {
		annotated[apiRouteKey(operation.Method, operation.Path)] = true
		ids[operation.OperationID] = true
	}
	for _, operation := range append([]APIOperation(nil), operations...) {
		if operation.Method == "GET" && registered[apiRouteKey("HEAD", operation.Path)] && !annotated[apiRouteKey("HEAD", operation.Path)] {
			operation.Method = "HEAD"
			operation.OperationID += ".head"
			if ids[operation.OperationID] {
				return nil, fmt.Errorf("duplicate implicit HEAD operation ID %q", operation.OperationID)
			}
			ids[operation.OperationID] = true
			operations = append(operations, operation)
		}
	}
	b := apiSchemaBuilder{schemas: map[string]any{}, building: map[reflect.Type]bool{}}
	paths := map[string]any{}
	for _, o := range operations {
		operation, err := b.operation(o)
		if err != nil {
			return nil, fmt.Errorf("OpenAPI %s: %w", o.OperationID, err)
		}
		if paths[o.Path] == nil {
			paths[o.Path] = map[string]any{}
		}
		paths[o.Path].(map[string]any)[strings.ToLower(o.Method)] = operation
	}
	document := map[string]any{"openapi": "3.0.3", "info": map[string]any{"title": title, "version": version}, "paths": paths, "components": map[string]any{"schemas": b.schemas, "securitySchemes": apiSecuritySchemes}}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// apiCSRFHeader is the header VerifyCsrfToken reads for JSON session requests.
const apiCSRFHeader = "X-CSRF-TOKEN"

// apiSecuritySchemes describes both credentials. The session cookie name is
// deployment configuration, so the scheme names a placeholder and says so.
var apiSecuritySchemes = map[string]any{
	"bearerAuth": map[string]any{"type": "http", "scheme": "bearer",
		"description": "Scoped API token. Admitted only by operations that list bearerAuth: those with an x-ability its scope currently allows, or open to any principal. Bearer requests need no CSRF token."},
	"sessionCookie": map[string]any{"type": "apiKey", "in": "cookie", "name": "session",
		"description": "Signed-in browser session. The cookie name is deployment configuration (SESSION_COOKIE; by default the snake-case application name followed by _session, with the __Host- prefix on HTTPS). State-changing session requests must send the session's CSRF token in the " + apiCSRFHeader + " header (see x-csrf-header)."},
}

// apiSecurity mirrors bearer admission (core/http BearerCSRF): public
// operations need no credential; an operation with an Ability or marked
// AnyPrincipal accepts a scoped token or a session; every other operation is
// session-only and refuses bearer credentials.
func apiSecurity(o APIOperation) []any {
	switch {
	case o.Public:
		return []any{}
	case o.Ability != "" || o.AnyPrincipal:
		return []any{map[string]any{"bearerAuth": []string{}}, map[string]any{"sessionCookie": []string{}}}
	default:
		return []any{map[string]any{"sessionCookie": []string{}}}
	}
}

func apiStateChanging(method string) bool {
	switch strings.ToUpper(method) {
	case "GET", "HEAD", "OPTIONS", "TRACE":
		return false
	}
	return true
}

func apiType(value any) reflect.Type {
	if t, ok := value.(reflect.Type); ok {
		return t
	}
	return reflect.TypeOf(value)
}

type apiSchemaBuilder struct {
	schemas  map[string]any
	building map[reflect.Type]bool
}

func (b *apiSchemaBuilder) operation(o APIOperation) (map[string]any, error) {
	operation := map[string]any{"operationId": o.OperationID, "summary": o.Summary, "security": apiSecurity(o)}
	if apiStateChanging(o.Method) {
		// Every state-changing browser request, public sign-in included, must
		// echo the session's CSRF token; bearer requests are exempt.
		operation["x-csrf-header"] = apiCSRFHeader
	}
	if o.Ability != "" {
		operation["x-ability"] = o.Ability
	}
	parameters := []any{}
	seen := map[string]bool{}
	for _, p := range o.Parameters {
		schema, err := b.schema(apiType(p.Type))
		if err != nil {
			return nil, err
		}
		if p.Identifier {
			apiMarkIdentifier(schema)
		}
		parameter := map[string]any{"name": p.Name, "in": p.In, "required": p.Required, "schema": schema}
		if p.Description != "" {
			parameter["description"] = p.Description
		}
		parameters = append(parameters, parameter)
		seen[p.In+" "+p.Name] = true
	}
	for _, match := range apiPathParameter.FindAllStringSubmatch(o.Path, -1) {
		if seen["path "+match[1]] {
			continue
		}
		schema := map[string]any{"type": "string"}
		if apiIdentifier(match[1], match[1]) {
			apiMarkIdentifier(schema)
		}
		parameters = append(parameters, map[string]any{"name": match[1], "in": "path", "required": true, "schema": schema})
		seen["path "+match[1]] = true
	}
	if t := apiType(o.Request); t != nil {
		schema, err := b.schema(t)
		if err != nil {
			return nil, err
		}
		if o.Method == "GET" || o.Method == "HEAD" {
			object := b.resolve(schema)
			if object["type"] != "object" {
				return nil, fmt.Errorf("query request must be a struct")
			}
			required := map[string]bool{}
			if names, ok := object["required"].([]string); ok {
				for _, name := range names {
					required[name] = true
				}
			}
			props, ok := object["properties"].(map[string]any)
			if !ok {
				return nil, fmt.Errorf("query request must have typed fields")
			}
			names := make([]string, 0, len(props))
			for name := range props {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if seen["query "+name] {
					return nil, fmt.Errorf("duplicate query parameter %q", name)
				}
				parameters = append(parameters, map[string]any{"name": name, "in": "query", "required": required[name], "schema": props[name]})
			}
		} else {
			operation["requestBody"] = map[string]any{"required": true, "content": apiJSONContent(schema)}
		}
	}
	if len(parameters) > 0 {
		operation["parameters"] = parameters
	}
	responses := map[string]any{}
	response := map[string]any{"description": http.StatusText(apiStatus(o))}
	if apiStatus(o) != 204 {
		schema, err := b.schema(apiType(o.Response))
		if err != nil {
			return nil, err
		}
		response["content"] = apiJSONContent(schema)
	}
	responses[strconv.Itoa(apiStatus(o))] = response
	for _, additional := range o.Responses {
		variant := map[string]any{"description": additional.Description}
		if additional.Status != 204 {
			schema, err := b.schema(apiType(additional.Response))
			if err != nil {
				return nil, err
			}
			variant["content"] = apiJSONContent(schema)
		}
		responses[strconv.Itoa(additional.Status)] = variant
	}
	for _, e := range o.Errors {
		var schema map[string]any
		var err error
		if t := apiType(e.Response); t != nil {
			schema, err = b.schema(t)
		} else {
			schema, err = b.schema(reflect.TypeFor[corecontracts.APIErrorResponse]())
		}
		if err != nil {
			return nil, err
		}
		responses[strconv.Itoa(e.Status)] = map[string]any{"description": e.Description, "content": apiJSONContent(schema)}
	}
	operation["responses"] = responses
	return operation, nil
}

func apiJSONContent(schema map[string]any) map[string]any {
	return map[string]any{"application/json": map[string]any{"schema": schema}}
}
func (b *apiSchemaBuilder) resolve(schema map[string]any) map[string]any {
	if alternatives, ok := schema["anyOf"].([]any); ok && len(alternatives) > 0 {
		if first, ok := alternatives[0].(map[string]any); ok {
			if _, referenced := first["$ref"]; referenced {
				return b.resolve(first)
			}
		}
	}
	if all, ok := schema["allOf"].([]any); ok {
		return b.resolve(all[0].(map[string]any))
	}
	if ref, ok := schema["$ref"].(string); ok {
		return b.schemas[strings.TrimPrefix(ref, "#/components/schemas/")].(map[string]any)
	}
	return schema
}

func (b *apiSchemaBuilder) schema(t reflect.Type) (map[string]any, error) {
	if t == nil {
		return nil, fmt.Errorf("missing Go schema type")
	}
	if t.Kind() == reflect.Pointer {
		s, err := b.schema(t.Elem())
		if err != nil {
			return nil, err
		}
		if _, ok := s["$ref"]; ok {
			// In OpenAPI 3.0, nullable only extends a type declared in the same
			// schema and cannot relax a referenced component through allOf.
			// Keep the component non-null and provide a null-only alternative.
			return map[string]any{"anyOf": []any{s, map[string]any{"type": "object", "nullable": true, "enum": []any{nil}}}}, nil
		}
		s["nullable"] = true
		return s, nil
	}
	if t == reflect.TypeFor[time.Time]() {
		return map[string]any{"type": "string", "format": "date-time"}, nil
	}
	if t == reflect.TypeFor[json.RawMessage]() {
		return map[string]any{}, nil
	}
	s := map[string]any{}
	switch t.Kind() {
	case reflect.String:
		s["type"] = "string"
	case reflect.Bool:
		s["type"] = "boolean"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		s["type"] = "integer"
	case reflect.Float32, reflect.Float64:
		s["type"] = "number"
	case reflect.Slice, reflect.Array:
		if t.Kind() == reflect.Slice && t.Elem().Kind() == reflect.Uint8 {
			return map[string]any{"type": "string", "format": "byte", "nullable": true}, nil
		}
		items, err := b.schema(t.Elem())
		if err != nil {
			return nil, err
		}
		s["type"] = "array"
		s["items"] = items
		if t.Kind() == reflect.Slice {
			s["nullable"] = true
		} else {
			s["minItems"] = t.Len()
			s["maxItems"] = t.Len()
		}
	case reflect.Map:
		if t.Key().Kind() != reflect.String {
			return nil, fmt.Errorf("map key must be a string: %s", t)
		}
		items, err := b.schema(t.Elem())
		if err != nil {
			return nil, err
		}
		s["type"] = "object"
		s["additionalProperties"] = items
		s["nullable"] = true
	case reflect.Interface:
		if t.NumMethod() != 0 {
			return nil, fmt.Errorf("unsupported interface %s", t)
		}
	case reflect.Struct:
		if t.Name() != "" {
			name := strings.NewReplacer("/", ".", "[", "_", "]", "_", "*", "_", ",", "_").Replace(t.PkgPath() + "." + t.Name())
			ref := map[string]any{"$ref": "#/components/schemas/" + name}
			if _, ok := b.schemas[name]; ok {
				return ref, nil
			}
			b.schemas[name] = map[string]any{"type": "object"}
			object, err := b.structSchema(t)
			if err != nil {
				return nil, err
			}
			b.schemas[name] = object
			return ref, nil
		}
		return b.structSchema(t)
	default:
		return nil, fmt.Errorf("unsupported JSON type %s", t)
	}
	return s, nil
}

func (b *apiSchemaBuilder) structSchema(t reflect.Type) (map[string]any, error) {
	if b.building[t] {
		return nil, fmt.Errorf("recursive anonymous embedding %s", t)
	}
	b.building[t] = true
	defer delete(b.building, t)
	properties := map[string]any{}
	required := []string{}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		tag := strings.Split(field.Tag.Get("json"), ",")
		if tag[0] == "-" {
			continue
		}
		ft := field.Type
		for ft.Kind() == reflect.Pointer {
			ft = ft.Elem()
		}
		if field.PkgPath != "" && (!field.Anonymous || ft.Kind() != reflect.Struct) {
			continue
		}
		if field.Anonymous && tag[0] == "" && ft.Kind() == reflect.Struct && ft != reflect.TypeFor[time.Time]() {
			embedded, err := b.structSchema(ft)
			if err != nil {
				return nil, err
			}
			for name, prop := range embedded["properties"].(map[string]any) {
				if _, exists := properties[name]; exists {
					return nil, fmt.Errorf("ambiguous embedded JSON field %q in %s", name, t)
				}
				properties[name] = prop
			}
			if field.Type.Kind() != reflect.Pointer {
				if names, ok := embedded["required"].([]string); ok {
					required = append(required, names...)
				}
			}
			continue
		}
		name := tag[0]
		if name == "" {
			name = field.Name
		}
		if _, exists := properties[name]; exists {
			return nil, fmt.Errorf("ambiguous JSON field %q in %s", name, t)
		}
		optional, quoted := false, false
		for _, option := range tag[1:] {
			if option == "omitempty" || option == "omitzero" {
				optional = true
			}
			if option == "string" {
				quoted = true
			}
		}
		schema, err := b.schema(field.Type)
		if err != nil {
			return nil, fmt.Errorf("%s.%s: %w", t, field.Name, err)
		}
		if quoted && (ft.Kind() == reflect.Bool || ft.Kind() == reflect.String || (ft.Kind() >= reflect.Int && ft.Kind() <= reflect.Float64)) {
			schema = map[string]any{"type": "string"}
			if field.Type.Kind() == reflect.Pointer {
				schema["nullable"] = true
			}
		}
		auditActorID := (name == "created_by" || name == "updated_by" || field.Name == "CreatedBy" || field.Name == "UpdatedBy") && ft.Kind() >= reflect.Int && ft.Kind() <= reflect.Uint64
		if apiIdentifier(name, field.Name) || field.Tag.Get("openapi") == "id" || auditActorID {
			apiMarkIdentifier(schema)
		}
		properties[name] = schema
		if !optional {
			required = append(required, name)
		}
	}
	sort.Strings(required)
	// Keep required as a Go slice for embedding; omit it from JSON when empty.
	object := map[string]any{"type": "object", "properties": properties, "required": required}
	if len(required) == 0 {
		delete(object, "required")
	}
	return object, nil
}

func apiIdentifier(jsonName, goName string) bool {
	name := strings.ToLower(jsonName)
	return name == "id" || name == "ids" || strings.HasSuffix(name, "_id") || strings.HasSuffix(name, "_ids") || strings.HasSuffix(goName, "ID") || strings.HasSuffix(goName, "IDs") || strings.HasSuffix(goName, "Id") || strings.HasSuffix(goName, "Ids")
}

func apiMarkIdentifier(schema map[string]any) {
	schema["x-starter-id"] = true
	if schema["type"] == "integer" {
		schema["format"] = "int64"
		schema["description"] = "Identifiers may exceed JavaScript's safe integer range (2^53 - 1); JavaScript clients must not parse these IDs as Number."
	}
	if schema["type"] == "array" {
		if items, ok := schema["items"].(map[string]any); ok {
			apiMarkIdentifier(items)
		}
	}
}
