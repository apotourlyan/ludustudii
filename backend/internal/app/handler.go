package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/pipeline"
	"github.com/apotourlyan/ludustudii/internal/infra/apidocs"
	"github.com/apotourlyan/ludustudii/internal/infra/health"
	"github.com/apotourlyan/ludustudii/internal/infra/spa"
	"github.com/apotourlyan/ludustudii/internal/services/events"
	"github.com/apotourlyan/ludustudii/internal/services/identity"
	"github.com/apotourlyan/ludustudii/internal/services/lcards"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry"
)

// parts are what this binary serves. Run loads them from the environment;
// tests build them directly.
type parts struct {
	identity  *identity.Service
	lcards    *lcards.Service
	telemetry *telemetry.Service
	events    *events.Service
	readiness *health.State
	clientApp *spa.ClientApp
	docs      *apidocs.Docs // nil when the API reference is disabled
	// operationTimeout is how long an API request may take (ADR 0077).
	operationTimeout time.Duration
}

// newHandler builds each surface and mounts it on the request pipeline.
// Each surface owns its patterns and depends only on its own parts:
//
//	/livez, /readyz   probes (health), readiness state only
//	/api, /api/...    JSON API (api), built services only
//	GET /docs/...     API reference (apidocs), only when enabled
//	/                 client app catch-all (spa), embedded files only
//
// Middleware errors use the JSON error shape on every surface.
func newHandler(log *slog.Logger, p parts) http.Handler {
	onError := pipeline.ErrorHandler(log)
	surfaces := []pipeline.Surface{
		health.NewProbes(p.readiness, onError),
		api.New(p.identity, p.lcards, p.telemetry, p.events, p.operationTimeout, onError),
	}
	if p.docs != nil {
		surfaces = append(surfaces, apidocs.NewHandler(p.docs))
	}
	surfaces = append(surfaces, spa.NewHandler(p.clientApp, onError))
	return pipeline.New(log, onError, surfaces...)
}
