package env

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"time"
)

// Names of the DB_ environment variables.
const (
	EnvDBConnectionString = "DB_CONNECTION"
	EnvDBMaxOpenConns     = "DB_MAX_OPEN_CONNS"
	EnvDBMaxIdleConns     = "DB_MAX_IDLE_CONNS"
	EnvDBConnMaxLifetime  = "DB_CONN_MAX_LIFETIME"
	EnvDBConnMaxIdleTime  = "DB_CONN_MAX_IDLE_TIME"
	EnvDBStatementTimeout = "DB_STATEMENT_TIMEOUT"
)

// Values Load uses for optional DB_ variables that are unset or empty.
const (
	DefaultDBMaxOpenConns    = 10
	DefaultDBMaxIdleConns    = 5
	DefaultDBConnMaxLifetime = 30 * time.Minute
	DefaultDBConnMaxIdleTime = 10 * time.Minute
	// DefaultDBStatementTimeout stays below DefaultAppWriteTimeout: a request
	// whose statement is cancelled must still be able to write its 500
	// before the write deadline, or its client gets a dropped connection.
	DefaultDBStatementTimeout = 5 * time.Second
)

// DBVars holds the DB_ variables. DB_CONNECTION is required and must be a
// postgres:// or postgresql:// URL. The others are optional: the pool sizes
// are decimal integers, and the lifetimes and the statement timeout use
// time.ParseDuration syntax. DB_STATEMENT_TIMEOUT must be 0 or at least 1ms.
type DBVars struct {
	DBConnectionString string
	DBMaxOpenConns     int
	DBMaxIdleConns     int
	DBConnMaxLifetime  time.Duration
	DBConnMaxIdleTime  time.Duration
	DBStatementTimeout time.Duration
}

// loadDB reads the DB_ variables and reports every invalid or missing one,
// joined into one error.
func loadDB() (DBVars, error) {
	var v DBVars
	var errs []error

	v.DBConnectionString = os.Getenv(EnvDBConnectionString)
	if v.DBConnectionString == "" {
		errs = append(errs, fmt.Errorf("get env %s: not set", EnvDBConnectionString))
	}

	dbURL, err := url.Parse(v.DBConnectionString)
	if err == nil && dbURL.Scheme != "postgres" && dbURL.Scheme != "postgresql" {
		err = fmt.Errorf("want scheme 'postgres://', got scheme %q", dbURL.Scheme)
	}
	if err != nil {
		errs = append(errs, fmt.Errorf("parse env %s: %w", EnvDBConnectionString, err))
	}

	v.DBMaxOpenConns, err = getEnvInt(EnvDBMaxOpenConns, DefaultDBMaxOpenConns)
	errs = append(errs, err)

	v.DBMaxIdleConns, err = getEnvInt(EnvDBMaxIdleConns, DefaultDBMaxIdleConns)
	errs = append(errs, err)

	v.DBConnMaxLifetime, err = getEnvDuration(EnvDBConnMaxLifetime, DefaultDBConnMaxLifetime)
	errs = append(errs, err)

	v.DBConnMaxIdleTime, err = getEnvDuration(EnvDBConnMaxIdleTime, DefaultDBConnMaxIdleTime)
	errs = append(errs, err)

	v.DBStatementTimeout, err = getEnvDuration(EnvDBStatementTimeout, DefaultDBStatementTimeout)
	if err == nil && (v.DBStatementTimeout < 0 ||
		v.DBStatementTimeout > 0 && v.DBStatementTimeout < time.Millisecond) {
		err = fmt.Errorf("parse env %s: must be 0 or at least 1ms", EnvDBStatementTimeout)
	}
	errs = append(errs, err)

	return v, errors.Join(errs...)
}

// logAttrs returns the DB_ values as log attrs. The database password is
// redacted, whether it is in the URL's user info or in a "password" query
// parameter.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *DBVars) logAttrs() []slog.Attr {
	dbConnectionString := v.DBConnectionString
	if dbURL, err := url.Parse(dbConnectionString); err == nil {
		if q := dbURL.Query(); q.Has("password") {
			q.Set("password", "xxxxx")
			dbURL.RawQuery = q.Encode()
		}
		dbConnectionString = dbURL.Redacted()
	}
	return []slog.Attr{
		slog.String(EnvDBConnectionString, dbConnectionString),
		slog.Int(EnvDBMaxOpenConns, v.DBMaxOpenConns),
		slog.Int(EnvDBMaxIdleConns, v.DBMaxIdleConns),
		slog.Duration(EnvDBConnMaxLifetime, v.DBConnMaxLifetime),
		slog.Duration(EnvDBConnMaxIdleTime, v.DBConnMaxIdleTime),
		slog.Duration(EnvDBStatementTimeout, v.DBStatementTimeout),
	}
}
