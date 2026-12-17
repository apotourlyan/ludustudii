//go:build unit

package apispec_test

import (
	"fmt"
	"testing"

	"github.com/apotourlyan/ludustudii/apispec"
	"github.com/getkin/kin-openapi/openapi3"
)

func TestLoad(t *testing.T) {
	t.Parallel()

	doc, err := apispec.Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}
	for _, p := range []string{"/api/library/cards", "/api/library/cards/{id}", "/api/users", "/api/users/current", "/api/sessions", "/api/sessions/current", "/api/client-errors", "/api/events", "/livez", "/readyz"} {
		if doc.Paths.Value(p) == nil {
			t.Errorf("path %s not documented", p)
		}
	}
}

// Every operation has a unique operationId, every GET has a documented HEAD,
// object schemas reachable from responses and request bodies are closed.
func TestContractConventions(t *testing.T) {
	t.Parallel()
	doc, err := apispec.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := make(map[string]string)
	for path, item := range doc.Paths.Map() {
		// ServeMux GET patterns exposes HEAD for every GET operation.
		if item.Get != nil && item.Head == nil {
			t.Errorf("%s has GET but no documented HEAD", path)
		}
		for method, op := range item.Operations() {
			if op.OperationID == "" {
				t.Errorf("%s %s missing operationId", method, path)
				continue
			}
			if previous, exists := ids[op.OperationID]; exists {
				t.Errorf("duplicate operationId %q: %s and %s %s", op.OperationID, previous, method, path)
			}
			ids[op.OperationID] = method + " " + path
		}
	}

	inputs := make(map[*openapi3.Schema]bool)
	outputs := make(map[*openapi3.Schema]bool)
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			if op.RequestBody != nil {
				for mediaType, media := range op.RequestBody.Value.Content {
					where := fmt.Sprintf("%s %s request %s", method, path, mediaType)
					walkObjects(where, media.Schema, inputs, func(where string, s *openapi3.Schema) {
						if !closed(s) {
							t.Errorf("%s must declare additionalProperties: false", where)
						}
					})
				}
			}
			for status, resp := range op.Responses.Map() {
				for mediaType, media := range resp.Value.Content {
					where := fmt.Sprintf("%s %s %s %s", method, path, status, mediaType)
					walkObjects(where, media.Schema, outputs, func(where string, s *openapi3.Schema) {
						if !closed(s) {
							t.Errorf("%s must declare additionalProperties: false", where)
						}
					})
				}
			}
		}
	}
}

// closed reports whether the object schema s accepts no property it doesn't
// declare: additionalProperties: false. A map, an object without properties
// whose additionalProperties is the schema of its values, has no fields to
// close; walkObjects checks its values on their own. Its value schema must
// declare a type, so a free-form object, additionalProperties: {}, isn't
// taken for a map.
func closed(s *openapi3.Schema) bool {
	ap := s.AdditionalProperties
	if len(s.Properties) == 0 && ap.Schema != nil {
		v := ap.Schema.Value
		return v != nil && v.Type != nil && len(*v.Type) > 0
	}
	return ap.Has != nil && !*ap.Has && ap.Schema == nil
}

func TestClosed(t *testing.T) {
	t.Parallel()
	no, yes := false, true
	props := openapi3.Schemas{"id": openapi3.NewStringSchema().NewRef()}
	for _, tc := range []struct {
		name string
		s    *openapi3.Schema
		want bool
	}{
		{"additionalProperties false", &openapi3.Schema{Properties: props, AdditionalProperties: openapi3.AdditionalProperties{Has: &no}}, true},
		{"additionalProperties true", &openapi3.Schema{Properties: props, AdditionalProperties: openapi3.AdditionalProperties{Has: &yes}}, false},
		{"additionalProperties unset", &openapi3.Schema{Properties: props}, false},
		{"map of strings", &openapi3.Schema{AdditionalProperties: openapi3.AdditionalProperties{Schema: openapi3.NewStringSchema().NewRef()}}, true},
		{"free-form map", &openapi3.Schema{AdditionalProperties: openapi3.AdditionalProperties{Schema: openapi3.NewSchema().NewRef()}}, false},
		{"properties and a value schema", &openapi3.Schema{Properties: props, AdditionalProperties: openapi3.AdditionalProperties{Schema: openapi3.NewStringSchema().NewRef()}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := closed(tc.s); got != tc.want {
				t.Errorf("closed: got %v, want %v", got, tc.want)
			}
		})
	}
}

// walkObjects calls check once for every object schema reachable from ref,
// labelling each with the property path that first reached it. seen guards
// against cycles. The loader resolves each file reference separately, so a
// shared schema can still be reported once per operation that uses it.
func walkObjects(where string, ref *openapi3.SchemaRef, seen map[*openapi3.Schema]bool, check func(string, *openapi3.Schema)) {
	if ref == nil || ref.Value == nil || seen[ref.Value] {
		return
	}
	s := ref.Value
	seen[s] = true
	if s.Type.Is(openapi3.TypeObject) {
		check(where, s)
	}
	for name, prop := range s.Properties {
		walkObjects(where+"."+name, prop, seen, check)
	}
	walkObjects(where+"[]", s.Items, seen, check)
	walkObjects(where+"{}", s.AdditionalProperties.Schema, seen, check)
	walkObjects(where+" not", s.Not, seen, check)
	for _, refs := range []openapi3.SchemaRefs{s.AllOf, s.AnyOf, s.OneOf} {
		for _, sub := range refs {
			walkObjects(where, sub, seen, check)
		}
	}
}

func TestPaginationCursorsAreOpaque(t *testing.T) {
	t.Parallel()
	doc, err := apispec.Load()
	if err != nil {
		t.Fatal(err)
	}
	list := doc.Paths.Value("/api/library/cards").Get
	page := list.Responses.Value("200").Value.Content["application/json"].Schema.Value
	schemas := map[string]*openapi3.Schema{
		"next_cursor": page.Properties["next_cursor"].Value,
	}
	for _, param := range list.Parameters {
		if param.Value.Name == "cursor" {
			schemas["cursor"] = param.Value.Schema.Value
		}
	}
	if len(schemas) != 2 {
		t.Fatal("missing cursor parameter")
	}
	for name, schema := range schemas {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if !schema.Type.Is(openapi3.TypeString) || schema.Format != "" || schema.Pattern != "" {
				t.Fatal("cursor schema must be a string without a format or pattern")
			}
			if err := schema.VisitJSON("opaque:page-token"); err != nil {
				t.Fatalf("schema rejects an opaque token: %v", err)
			}
			if err := schema.VisitJSON(123); err == nil {
				t.Fatal("schema accepts a non-string token")
			}
		})
	}
	if err := schemas["next_cursor"].VisitJSON(nil); err != nil {
		t.Fatalf("final page cursor must allow null: %v", err)
	}
}
