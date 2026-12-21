//go:build integration

package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/apotourlyan/ludustudii/internal/app/api"
	"github.com/apotourlyan/ludustudii/internal/app/router"
	"github.com/apotourlyan/ludustudii/internal/infra/env"
	"github.com/apotourlyan/ludustudii/internal/testkit"
	"github.com/apotourlyan/ludustudii/internal/testkit/apitest"
)

// An open event stream never goes idle, so the server ends the streams as
// it shuts down: Shutdown returns once they've ended, rather than waiting
// for its timeout (ADR 0065).
func TestNewServer_ShutdownEndsEventStreams(t *testing.T) {
	t.Parallel()
	log := discardLogger()
	onError := router.ErrorHandler(log)
	s := apitest.Build(t, testkit.NewDB(t), apitest.Services{})
	surface := api.New(s.Identity, s.Lcards, s.Telemetry, s.Events, onError)

	srv := httptest.NewUnstartedServer(nil)
	srv.Config = newServer(&env.AppVars{
		AppReadTimeout:  env.DefaultAppReadTimeout,
		AppWriteTimeout: env.DefaultAppWriteTimeout,
		AppIdleTimeout:  env.DefaultAppIdleTimeout,
	}, router.New(log, onError, surface), s.Events.Close)
	srv.Start()
	t.Cleanup(srv.Close)

	u := apitest.NewUser(t, srv)
	stream := testkit.OpenStream(t, srv, testkit.DoOpts{
		Method: http.MethodGet, Path: "/api/events", Cookies: []*http.Cookie{u.Cookie},
	})
	stream.Next(t) // The heartbeat it starts with.

	const timeout = 10 * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	start := time.Now()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v, after %v", err, time.Since(start))
	}
	if elapsed := time.Since(start); elapsed > timeout/2 {
		t.Errorf("Shutdown took %v, want it prompt", elapsed)
	}
	stream.AssertEnds(t)
}
