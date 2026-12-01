// Command quorum-platform serves the platform that reads the results of
// quorum, the code-review CLI. This build knows one subcommand, version; the
// server's own arrive with it.
package main

import (
	"fmt"
	"io"
	"os"
)

// Both are set by the linker, `-ldflags "-X main.version=<v> -X main.commit=<sha>"`:
// the Makefile's build and the Dockerfile's say the same two things, so a binary
// reports what it was built from wherever it was built.
var (
	version = "dev"
	commit  = ""
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main with its streams and arguments passed in, so a test drives it as
// the command line does. Its result is the exit code: 0 done, 2 for a command
// line it does not take.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "version" {
		if commit == "" {
			fmt.Fprintf(stdout, "quorum-platform %s\n", version)
		} else {
			fmt.Fprintf(stdout, "quorum-platform %s (%s)\n", version, commit)
		}
		return 0
	}
	fmt.Fprintln(stderr, "usage: quorum-platform version")
	return 2
}
