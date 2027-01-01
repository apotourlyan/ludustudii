#!/usr/bin/env bash
# Recreates the development database (make db-recreate): drops the public schema
# with everything in it, creates it again and applies every migration. It
# doesn't use the migrations' Down steps, which may not fit the database once a
# migration was edited (ADR 0017).
#
# It refuses, before it connects, any database but the devcontainer's. Only a
# URL whose one host is exactly db passes. A parameter can name another host
# too (host, hostaddr), so a parameter with "host" in its name, or with an
# escape that could hide it, is refused as well. The refusal doesn't quote the
# URL, which holds a password.
#
# Environment: DB_CONNECTION (a postgres:// or postgresql:// URL) and MAKE (the
# make that runs db-migrate-up; default: make).
set -euo pipefail

dev_db_pattern='^postgres(ql)?://([^@/?#]*@)?db(:[0-9]+)?(/[^?#]*)?(\?[^#]*)?$'
host_parameter_pattern='[?&][^=&]*(host|%)[^=&]*='

if [[ ! ${DB_CONNECTION-} =~ $dev_db_pattern || $DB_CONNECTION =~ $host_parameter_pattern ]]; then
	echo "db-recreate: refused, nothing was changed: this deletes everything in the database, so it runs only on the devcontainer's, and DB_CONNECTION isn't a URL whose host is db" >&2
	exit 1
fi

# psql would connect to this address instead of the URL's host.
unset PGHOSTADDR

echo "==> Dropping everything in the development database..."
psql "$DB_CONNECTION" -X -q -w -v ON_ERROR_STOP=1 --single-transaction \
	-c 'DROP SCHEMA public CASCADE' \
	-c 'CREATE SCHEMA public'
echo "==> Applying the migrations..."
"${MAKE:-make}" --no-print-directory db-migrate-up
