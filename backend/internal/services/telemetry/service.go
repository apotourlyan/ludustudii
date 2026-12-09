// Package telemetry takes what the client app reports about itself, such as
// its failures (ADR 0057), and writes it to the server's log. app.Run builds
// the service with New from its Config, and routes.go registers its
// endpoints. Each endpoint lives in its own subpackage with a Handler; none
// has a Store, since nothing is stored. The limits they share are in domain.
package telemetry

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/apotourlyan/ludustudii/internal/kit/ratelimit"
)

// Config is what the service is configured with.
type Config struct {
	// Log receives the reports.
	Log                     *slog.Logger
	ClientErrorsUserLimit   ratelimit.Limit
	ClientErrorsIPLimit     ratelimit.Limit
	ClientErrorsServerLimit ratelimit.Limit
}

// Service holds the dependencies the telemetry endpoints share.
type Service struct {
	log                *slog.Logger
	clientErrorsUser   *ratelimit.Keyed
	clientErrorsIP     *ratelimit.Keyed
	clientErrorsServer *ratelimit.Keyed
}

// New builds the service from cfg: its logger, cfg.Log, and the limiters of
// client error reports (ADR 0057): per user, which applies
// cfg.ClientErrorsUserLimit, per client IP, which applies
// cfg.ClientErrorsIPLimit, and for the whole server, which applies
// cfg.ClientErrorsServerLimit. It reports a nil logger and each limiter that
// can't be built, joined when several fail.
func New(cfg Config) (*Service, error) {
	var errs []error
	if cfg.Log == nil {
		errs = append(errs, errors.New("logger is nil"))
	}
	user, err := ratelimit.NewKeyed(cfg.ClientErrorsUserLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors user limiter: %w", err))
	}
	ip, err := ratelimit.NewKeyed(cfg.ClientErrorsIPLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors IP limiter: %w", err))
	}
	server, err := ratelimit.NewKeyed(cfg.ClientErrorsServerLimit)
	if err != nil {
		errs = append(errs, fmt.Errorf("create client errors server limiter: %w", err))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return &Service{
		log:                cfg.Log,
		clientErrorsUser:   user,
		clientErrorsIP:     ip,
		clientErrorsServer: server,
	}, nil
}
