// Package commands has migratedb's commands, a file for each. A command takes
// the arguments after its name, and returns its text and its error, which can
// come together. None exits, and none prints, except that goose itself logs the
// path of the file Create writes, to stderr.
package commands
