##@ Database
# Migrations, recreating the development database and a psql session on it
# (DB_CONNECTION).

# Runs the command that applies and creates migrations, from the backend folder.
MIGRATEDB := go -C $(BACKEND_DIR) run ./cmd/tools/migratedb

.PHONY: require-db db-migration-new db-migrate-up db-migrate-down db-migrate-status db-migrate-version

require-db:
	@[ -n "$(DB_CONNECTION)" ] || { echo "Error: DB_CONNECTION is not set"; exit 1; }

db-migrate-up db-migrate-down db-migrate-status db-migrate-version db-recreate db-shell: require-db

## db-migration-new: Creates a new database migration file with the given NAME
## ---- Usage: make db-migration-new NAME=migration_name
db-migration-new:
	@if [ -z '$(NAME)' ]; then echo "Error: NAME is required (e.g., make db-migration-new NAME=add_users)"; exit 1; fi
	@$(MIGRATEDB) create -dir migrations -name '$(NAME)'

## db-migrate-up: Applies all pending database migrations
db-migrate-up:
	@$(MIGRATEDB) up -connection "$(DB_CONNECTION)"

## db-migrate-down: Rolls back the most recently applied database migration (down by one)
db-migrate-down:
	@$(MIGRATEDB) down -connection "$(DB_CONNECTION)"

## db-migrate-status: Shows the status of all database migrations
db-migrate-status:
	@$(MIGRATEDB) status -connection "$(DB_CONNECTION)"

## db-migrate-version: Shows the database's version, that of its latest migration, or 0 when it has none
db-migrate-version:
	@$(MIGRATEDB) version -connection "$(DB_CONNECTION)"

.PHONY: db-recreate

## db-recreate: Deletes everything in the development database and applies all migrations again, for when an existing one was edited
## ---- Refuses unless DB_CONNECTION's host is the devcontainer's database (db); doesn't ask first
# MAKE_COMMAND rather than MAKE: make runs a line that names $(MAKE) even
# under make -n, so a dry run would delete the data.
db-recreate:
	@MAKE='$(MAKE_COMMAND)' scripts/db-recreate.sh

.PHONY: db-shell

## db-shell: Connects to the PostgreSQL database using DB_CONNECTION environment variable
db-shell:
	@echo "==> Connecting to PostgreSQL..."
	@psql "$(DB_CONNECTION)"
