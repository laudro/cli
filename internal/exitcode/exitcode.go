// Package exitcode holds the process exit codes of the laudro CLI.
package exitcode

const (
	// OK means the command succeeded.
	OK = 0
	// Failed means any other error.
	Failed = 1
	// Usage means an unknown command, a bad flag or a bad argument.
	Usage = 2
	// Auth means the user is not signed in or the token was refused.
	Auth = 3
	// Limit means a demo limit or a rate limit was hit.
	Limit = 4
)
