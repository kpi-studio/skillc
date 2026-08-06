// Command skillc compiles Claude Code skill templates into project instances.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "skillc:", err)
		os.Exit(1)
	}
}
