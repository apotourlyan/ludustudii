// Package apitest builds the API surface for tests. Service API tests use it
// because a service must not import another service, even from its tests. It
// is apart from testkit because the services' store tests import testkit,
// which would then import them back.
package apitest

import (
	"database/sql"
	"testing"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/kit/httpkit"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/testkit/identitytest"
)

// New returns the API surface with every service built on db, the identity
// service as identitytest.New builds it, reporting handler errors to onError.
func New(t *testing.T, db *sql.DB, onError httpkit.ErrorHandler) *api.Surface {
	t.Helper()
	return NewWithIdentity(identitytest.New(t, db), db, onError)
}

// NewWithIdentity returns the API surface with the identity service id and
// every other service built on db, reporting handler errors to onError. The
// identity API tests use it to build id from a configuration of their own,
// such as one with a low login limit.
func NewWithIdentity(id *identity.Service, db *sql.DB, onError httpkit.ErrorHandler) *api.Surface {
	return api.New(id, lcards.New(db), onError)
}
