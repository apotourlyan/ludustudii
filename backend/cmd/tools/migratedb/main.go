// Command migratedb applies the migrations embedded in it to a PostgreSQL
// database, rolls them back and lists them, and prints the database's version.
// It also creates migration files, which needs no database. Its errors never
// repeat an argument, which can be a connection string with a password.
//
// Usage, from the backend folder:
//
//	go run ./cmd/tools/migratedb <command> <flags>
//
// Without a command it lists them, and a command without flags shows its own.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/commands"
	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/flags"
)

func main() {
	text, err := commands.Run(context.Background(), os.Args[1:])
	fmt.Fprint(os.Stdout, text)
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "migratedb:", err)
	if _, ok := errors.AsType[*flags.UsageError](err); ok {
		os.Exit(2)
	}
	os.Exit(1)
}
