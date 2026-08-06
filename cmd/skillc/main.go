// Command skillc compiles Claude Code skill templates into project instances.
package main

import (
	"errors"
	"fmt"
	"os"
)

// exitError carries a specific process exit code out of a command. Commands
// meant to gate a pre-commit hook or a CI job need to distinguish "this is
// wrong" from "this is untidy", which a bare error cannot express.
type exitError struct {
	code int
}

func (e *exitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }

func main() {
	err := newRootCmd().Execute()
	if err == nil {
		return
	}

	// An exitError means the command already reported everything the user
	// needs; only the status code is left to deliver.
	var exit *exitError
	if errors.As(err, &exit) {
		os.Exit(exit.code)
	}
	fmt.Fprintln(os.Stderr, "skillc:", err)
	os.Exit(1)
}
