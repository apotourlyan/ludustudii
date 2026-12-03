package testkit

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// SpecOperation is one operation of the OpenAPI spec in backend/apispec.
type SpecOperation struct {
	Method    string // upper case, such as "POST"
	Path      string // as the spec writes it, such as "/api/library/cards/{id}"
	Operation *openapi3.Operation
}

// SpecOperations returns every operation of the spec, sorted by method and
// path. Tests that range over it cover a new operation without editing them.
func SpecOperations(tb testing.TB) []SpecOperation {
	tb.Helper()
	spec, err := loadOpenAPI()
	if err != nil {
		tb.Fatalf("load spec: %v", err)
	}
	var ops []SpecOperation
	for path, item := range spec.doc.Paths.Map() {
		for method, op := range item.Operations() {
			ops = append(ops, SpecOperation{Method: method, Path: path, Operation: op})
		}
	}
	slices.SortFunc(ops, func(a, b SpecOperation) int {
		return strings.Compare(a.Method+" "+a.Path, b.Method+" "+b.Path)
	})
	return ops
}

// UnsafeOperations returns the spec's POST, PUT, PATCH and DELETE operations.
// It fails the test when there are none, so a test can't pass by covering
// nothing.
func UnsafeOperations(tb testing.TB) []SpecOperation {
	tb.Helper()
	unsafe := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	var ops []SpecOperation
	for _, o := range SpecOperations(tb) {
		if slices.Contains(unsafe, o.Method) {
			ops = append(ops, o)
		}
	}
	if len(ops) == 0 {
		tb.Fatal("no unsafe operation in the spec")
	}
	return ops
}

// SessionOperations returns the spec operations that require the
// sessionCookie security scheme. It fails the test when there are none, so a
// test can't pass by covering nothing.
func SessionOperations(tb testing.TB) []SpecOperation {
	tb.Helper()
	spec, err := loadOpenAPI()
	if err != nil {
		tb.Fatalf("load spec: %v", err)
	}
	var ops []SpecOperation
	for _, o := range SpecOperations(tb) {
		if requiresSession(spec.doc.Security, o.Operation) {
			ops = append(ops, o)
		}
	}
	if len(ops) == 0 {
		tb.Fatal("no operation in the spec requires sessionCookie")
	}
	return ops
}

// OpenOperations returns the /api/ operations whose effective security
// doesn't require sessionCookie, such as those that declare security: [].
// It fails the test when there are none, so a test can't pass by covering
// nothing.
func OpenOperations(tb testing.TB) []SpecOperation {
	tb.Helper()
	spec, err := loadOpenAPI()
	if err != nil {
		tb.Fatalf("load spec: %v", err)
	}
	var ops []SpecOperation
	for _, o := range SpecOperations(tb) {
		if strings.HasPrefix(o.Path, "/api/") && !requiresSession(spec.doc.Security, o.Operation) {
			ops = append(ops, o)
		}
	}
	if len(ops) == 0 {
		tb.Fatal("no /api/ operation in the spec is open")
	}
	return ops
}

// requiresSession reports whether op's effective security, its own or else
// the document's default, lists sessionCookie in every alternative, so a
// request without the cookie can't satisfy any of them.
func requiresSession(defaults openapi3.SecurityRequirements, op *openapi3.Operation) bool {
	reqs := defaults
	if op.Security != nil {
		reqs = *op.Security
	}
	if len(reqs) == 0 {
		return false
	}
	for _, alternative := range reqs {
		if _, ok := alternative["sessionCookie"]; !ok {
			return false
		}
	}
	return true
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// ConcretePath fills every parameter of a spec path with a valid UUIDv7, the
// only kind of path parameter the API has.
func ConcretePath(path string) string {
	return pathParam.ReplaceAllString(path, "019a0000-0000-7000-8000-000000000001")
}
