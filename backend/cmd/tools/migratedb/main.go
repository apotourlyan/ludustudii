// Command migratedb applies the migrations embedded in it to the PostgreSQL
// database a connection string names, rolls them back and lists them, and
// prints the database's version. Its errors never print the connection string,
// which can hold a password. It also creates migration files, which needs no
// database.
//
// Usage, from the backend folder:
//
//	go run ./cmd/tools/migratedb up <connection string>
//	go run ./cmd/tools/migratedb down <connection string>
//	go run ./cmd/tools/migratedb status <connection string>
//	go run ./cmd/tools/migratedb version <connection string>
//	go run ./cmd/tools/migratedb create <migration name>
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
)

func main() {
	err := run(context.Background(), os.Stdout, os.Args[1:])
	if errors.Is(err, errUsage) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "migratedb:", err)
		os.Exit(1)
	}
}
