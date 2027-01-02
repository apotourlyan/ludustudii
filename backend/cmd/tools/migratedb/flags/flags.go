// Package flags parses the flags of migratedb's commands. Every flag is
// required, and a command takes nothing but flags. No error repeats an
// argument, which can be a connection string, even in the wrong place.
package flags

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// UsageError is the error of arguments that can't be used: what is wrong with
// them, and the usage text that says what to give. Neither may repeat an
// argument.
type UsageError struct {
	Problem string
	Usage   string
}

func (e *UsageError) Error() string {
	return e.Problem + "\n" + e.Usage
}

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
// UsageError that shows the flags, and never one of flag's own, which repeat
// an argument and which flag would also print.
func parse(set *flag.FlagSet, args []string) error {
	set.SetOutput(io.Discard)
	if err := set.Parse(args); err != nil {
		return &UsageError{Problem: "a flag is unknown or has no value", Usage: usage(set)}
	}
	if set.NArg() > 0 {
		return &UsageError{Problem: "an argument isn't a flag", Usage: usage(set)}
	}
	var missing []string
	set.VisitAll(func(f *flag.Flag) {
		if f.Value.String() == "" {
			missing = append(missing, "-"+f.Name)
		}
	})
	if len(missing) > 0 {
		return &UsageError{Problem: "missing " + strings.Join(missing, ", "), Usage: usage(set)}
	}
	return nil
}

// usage returns the usage text that lists a command's flags.
func usage(set *flag.FlagSet) string {
	var text strings.Builder
	fmt.Fprintf(&text, "usage: migratedb %s <flags>\n", set.Name())
	set.SetOutput(&text)
	set.PrintDefaults()
	return strings.TrimSuffix(text.String(), "\n")
}
