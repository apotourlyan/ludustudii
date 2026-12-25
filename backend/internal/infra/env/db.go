package env

import (
	"errors"
	"log/slog"
	"net/url"
	"os"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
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
// postgres:// or postgresql:// URL that pgx can parse, as
// rdb.CheckConnectionString checks: its port and its parameters, such as
// sslmode, included. pgx also reads the PG* environment variables, for what
// the URL leaves out, and the files its parameters name. The others are
// optional: the pool sizes are decimal integers of at least 1, and the
// lifetimes and the statement timeout use time.ParseDuration syntax. The
// lifetimes must be positive, and DB_STATEMENT_TIMEOUT 0 or at least 1ms.
// checkAcross holds the rules between these and other variables.
type DBVars struct {
	DBConnectionString string
	DBMaxOpenConns     int
	DBMaxIdleConns     int
	DBConnMaxLifetime  time.Duration
	DBConnMaxIdleTime  time.Duration
	DBStatementTimeout time.Duration
}

// loadDB reads the DB_ variables and returns an error for each invalid or
// missing one.
func loadDB() (DBVars, []error) {
	var v DBVars
	var errs []error

	v.DBConnectionString = os.Getenv(EnvDBConnectionString)
	if v.DBConnectionString == "" {
		errs = append(errs, notSetError(EnvDBConnectionString))
	} else if dbURL, err := url.Parse(v.DBConnectionString); err != nil ||
		dbURL.Scheme != "postgres" && dbURL.Scheme != "postgresql" {
		// The error names the variable and the form it must have, and
		// quotes none of its value.
		errs = append(errs, invalidError(EnvDBConnectionString,
			errors.New("must be a postgres:// or postgresql:// URL")))
	} else if err := rdb.CheckConnectionString(v.DBConnectionString); err != nil {
		errs = append(errs, invalidError(EnvDBConnectionString, err))
	}

	var err error
	v.DBMaxOpenConns, err = getEnvPositiveInt(EnvDBMaxOpenConns, DefaultDBMaxOpenConns)
	errs = append(errs, err)

	v.DBMaxIdleConns, err = getEnvPositiveInt(EnvDBMaxIdleConns, DefaultDBMaxIdleConns)
	errs = append(errs, err)

	v.DBConnMaxLifetime, err = getEnvPositiveDuration(EnvDBConnMaxLifetime, DefaultDBConnMaxLifetime)
	errs = append(errs, err)

	v.DBConnMaxIdleTime, err = getEnvPositiveDuration(EnvDBConnMaxIdleTime, DefaultDBConnMaxIdleTime)
	errs = append(errs, err)

	v.DBStatementTimeout, err = getEnvDuration(EnvDBStatementTimeout, DefaultDBStatementTimeout)
	if err == nil && (v.DBStatementTimeout < 0 ||
		v.DBStatementTimeout > 0 && v.DBStatementTimeout < time.Millisecond) {
		err = invalidError(EnvDBStatementTimeout, errors.New("must be 0 or at least 1ms"))
	}
	errs = append(errs, err)

	return v, errs
}

// logAttrs returns the DB_ values as log attrs. The database password is
// redacted, whether it is in the URL's user info or in a "password" query
// parameter, and so is an "sslpassword" query parameter.
//
//nolint:sloglint // Preserve the exact environment variable names as log keys.
func (v *DBVars) logAttrs() []slog.Attr {
	dbConnectionString := v.DBConnectionString
	if dbURL, err := url.Parse(dbConnectionString); err == nil {
		q := dbURL.Query()
		redacted := false
		for _, key := range []string{"password", "sslpassword"} {
			if q.Has(key) {
				q.Set(key, "xxxxx")
				redacted = true
			}
		}
		if redacted {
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
