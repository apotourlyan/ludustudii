//go:build integration

package app

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/apotourlyan/ludustudii/apispec"
	"github.com/apotourlyan/ludustudii/internal/infra/health"
	"github.com/apotourlyan/ludustudii/internal/infra/spa"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/getkin/kin-openapi/openapi3"
)

// These tests read the operations from the spec rather than list routes, so
// a new operation is covered without editing them.

type specOperation struct {
	method, path string
	op           *openapi3.Operation
}

func specOperations(t *testing.T) []specOperation {
	t.Helper()
	doc, err := apispec.Load()
	if err != nil {
		t.Fatal(err)
	}
	var ops []specOperation
	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			ops = append(ops, specOperation{method: method, path: path, op: op})
		}
	}
	slices.SortFunc(ops, func(a, b specOperation) int {
		return strings.Compare(a.method+" "+a.path, b.method+" "+b.path)
	})
	return ops
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// concretePath fills every path parameter with a valid UUIDv7, the only kind
// of parameter the API has.
func concretePath(path string) string {
	return pathParam.ReplaceAllString(path, "019a0000-0000-7000-8000-000000000001")
}

func newSpecServer(t *testing.T) *httptest.Server {
	t.Helper()
	clientApp, err := spa.Load()
	if err != nil {
		t.Fatal(err)
	}
	log := discardLogger()
	db := testkit.NewDB(t)
	srv := httptest.NewServer(newHandler(log, parts{db: db, readiness: health.NewState(log, db), clientApp: clientApp}))
	t.Cleanup(srv.Close)
	return srv
}

func requestBody(op *openapi3.Operation) (contentType, body string) {
	if op.RequestBody == nil {
		return "", ""
	}
	return "application/json", "{}"
}

// unsafeOperations returns the spec's POST, PUT, PATCH and DELETE operations,
// the ones CrossOriginProtection checks. It fails when there are none, so the
// tests can't pass by covering nothing.
func unsafeOperations(t *testing.T) []specOperation {
	t.Helper()
	unsafe := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	var ops []specOperation
	for _, o := range specOperations(t) {
		if slices.Contains(unsafe, o.method) {
			ops = append(ops, o)
		}
	}
	if len(ops) == 0 {
		t.Fatal("no unsafe operation in the spec")
	}
	return ops
}

func TestSpec_UnsafeOperationsRejectCrossOrigin(t *testing.T) {
	t.Parallel()
	ops := unsafeOperations(t)
	srv := newSpecServer(t)

	for _, o := range ops {
		t.Run(o.method+" "+o.path, func(t *testing.T) {
			t.Parallel()
			contentType, body := requestBody(o.op)
			resp := testkit.Do(t, srv, testkit.DoOpts{
				Method: o.method, Path: concretePath(o.path), ContentType: contentType, Body: body,
				Headers: http.Header{"Sec-Fetch-Site": {"cross-site"}},
			})
			testkit.AssertStatus(t, resp, http.StatusForbidden)
			testkit.AssertJSON(t, resp.Body, `{"code":"cross_origin_request"}`)
			if got := resp.Header.Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control: got %q, want no-store", got)
			}
		})
	}
}

// The same requests from the client app's own origin pass the check.
func TestSpec_UnsafeOperationsAllowSameOrigin(t *testing.T) {
	t.Parallel()
	ops := unsafeOperations(t)
	srv := newSpecServer(t)

	for _, o := range ops {
		t.Run(o.method+" "+o.path, func(t *testing.T) {
			t.Parallel()
			contentType, body := requestBody(o.op)
			resp := testkit.Do(t, srv, testkit.DoOpts{
				Method: o.method, Path: concretePath(o.path), ContentType: contentType, Body: body,
				Headers: http.Header{"Sec-Fetch-Site": {"same-origin"}, "Origin": {srv.URL}},
			})
			if resp.StatusCode == http.StatusForbidden {
				t.Errorf("same-origin request rejected: %s", resp.Body)
			}
		})
	}
}
