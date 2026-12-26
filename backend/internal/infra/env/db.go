package env

import (
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"time"

	"github.com/apotourlyan/ludustudii/internal/infra/rdb"
	"github.com/apotourlyan/ludustudii/internal/kit/check"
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
	var errs []error
	v := DBVars{
		DBConnectionString: required(&errs, EnvDBConnectionString,
			parseString, postgresURL, rdb.CheckConnectionString),
		DBMaxOpenConns: optional(&errs, EnvDBMaxOpenConns, DefaultDBMaxOpenConns,
			strconv.Atoi, check.AtLeast(1)),
		DBMaxIdleConns: optional(&errs, EnvDBMaxIdleConns, DefaultDBMaxIdleConns,
			strconv.Atoi, check.AtLeast(1)),
		DBConnMaxLifetime: optional(&errs, EnvDBConnMaxLifetime, DefaultDBConnMaxLifetime,
			time.ParseDuration, check.Positive),
		DBConnMaxIdleTime: optional(&errs, EnvDBConnMaxIdleTime, DefaultDBConnMaxIdleTime,
			time.ParseDuration, check.Positive),
		DBStatementTimeout: optional(&errs, EnvDBStatementTimeout, DefaultDBStatementTimeout,
			time.ParseDuration, check.ZeroOrAtLeast(time.Millisecond)),
	}
	return v, errs
}

// postgresURL checks that a string is a postgres:// or postgresql:// URL. Its
// error quotes none of the string, which can hold a password.
func postgresURL(val string) error {
	u, err := url.Parse(val)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return errors.New("must be a postgres:// or postgresql:// URL")
	}
	return nil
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
