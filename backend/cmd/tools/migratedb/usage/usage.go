// Package usage has the error of arguments migratedb can't use.
package usage

// Error is the error of arguments that can't be used: what is wrong with them,
// and the usage text that says what to give. Neither may repeat an argument,
// which can be a connection string, even in the wrong place.
type Error struct {
	Problem string
	Usage   string
}

func (e *Error) Error() string {
	return e.Problem + "\n" + e.Usage
}
