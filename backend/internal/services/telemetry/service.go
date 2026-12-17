// Package telemetry takes what the client app reports about itself, such as
// its failures (ADR 0057), and writes it to the server's log. app.Run builds
// the service with New from its logger and Config, and routes.go registers its
// endpoints. Each endpoint lives in its own subpackage with a Handler; none
// has a Store, since nothing is stored. The limits they share are in domain.
package telemetry

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
	"github.com/apotourlyan/ludustudii/internal/services/telemetry/clienterrors"
)

// Config is what the service is configured with.
type Config struct {
	ClientErrorsUserLimit   ratelimit.Limit
	ClientErrorsIPLimit     ratelimit.Limit
	ClientErrorsServerLimit ratelimit.Limit
}

// Service holds the dependencies the telemetry endpoints share.
type Service struct {
	log                *slog.Logger
	clientErrorsClient ratelimit.Pick[*http.Request]
	clientErrorsServer *ratelimit.Global
}

// New builds the service, which writes the reports to log, from cfg: the
// limiters of client error reports (ADR 0057): each client's own, by user,
// which applies cfg.ClientErrorsUserLimit, or by client IP, which applies
// cfg.ClientErrorsIPLimit (clienterrors.ByClient), and the server-wide one,
// which applies cfg.ClientErrorsServerLimit and logs its episodes of
// refusals to log (clienterrors.ServerEpisodes). It reports each limiter
// that can't be built, joined when several fail. It panics when log is nil:
// that's a wiring error, not configuration.
func New(log *slog.Logger, cfg Config) (*Service, error) {
	if log == nil {
		panic("telemetry.New: log is nil")
	}
	var errs []error
	user, err := ratelimit.NewKeyed(cfg.ClientErrorsUserLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors user limiter: %w", err))
	}
	ip, err := ratelimit.NewKeyed(cfg.ClientErrorsIPLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors IP limiter: %w", err))
	}
	server, err := ratelimit.NewGlobal(cfg.ClientErrorsServerLimit, clienterrors.ServerEpisodes(log))
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors server limiter: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{
		log:                log,
		clientErrorsClient: clienterrors.ByClient(user, ip),
		clientErrorsServer: server,
	}, nil
}
