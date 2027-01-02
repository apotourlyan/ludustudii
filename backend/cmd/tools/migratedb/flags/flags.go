// Package flags parses the flags of migratedb's commands. Every flag is
// required, and a command takes nothing but flags. No error repeats an
// argument, which can be a connection string, even in the wrong place.
package flags

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/apotourlyan/ludustudii/cmd/tools/migratedb/usage"
)

// ParseConnection returns the connection string in args, the arguments of a
// command whose only flag is -connection.
func ParseConnection(command string, args []string) (string, error) {
	set := flag.NewFlagSet(command, flag.ContinueOnError)
	connection := set.String("connection", "", "the database's connection string")
	if err := parse(set, args); err != nil {
		return "", err
	}
	return *connection, nil
}

// ParseDirAndName returns the folder and the migration's name in args, the
// arguments of a command whose flags are -dir and -name.
func ParseDirAndName(command string, args []string) (dir, name string, err error) {
	set := flag.NewFlagSet(command, flag.ContinueOnError)
	set.StringVar(&dir, "dir", "", "the folder to write the file to")
	set.StringVar(&name, "name", "", "the migration's name, such as add_users")
	if err := parse(set, args); err != nil {
		return "", "", err
	}
	return dir, name, nil
}

// parse parses args into set, which has the command's name. Its error is a
// usage.Error that shows the flags, and never one of flag's own, which repeat
// an argument and which flag would also print.
func parse(set *flag.FlagSet, args []string) error {
	set.SetOutput(io.Discard)
	if err := set.Parse(args); err != nil {
		return &usage.Error{Problem: "a flag is unknown or has no value", Usage: flagsUsage(set)}
	}
	if set.NArg() > 0 {
		return &usage.Error{Problem: "an argument isn't a flag", Usage: flagsUsage(set)}
	}
	var missing []string
	set.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			missing = append(missing, "-"+f.Name)
		}
	})
	if len(missing) > 0 {
		return &usage.Error{Problem: "missing " + strings.Join(missing, ", "), Usage: flagsUsage(set)}
	}
	return nil
}

// flagsUsage returns the usage text that lists a command's flags.
func flagsUsage(set *flag.FlagSet) string {
	var text strings.Builder
	fmt.Fprintf(&text, "usage: migratedb %s <flags>\n", set.Name())
	set.SetOutput(&text)
	set.PrintDefaults()
	return strings.TrimSuffix(text.String(), "\n")
}
