// Command quorum-runner submits the result of a quorum review from a CI job to the platform: `quorum-runner submit`
// reads the token the job's CI gives it, exchanges it for one that uploads to one project, uploads the result file
// and prints what the platform made of it. `quorum-runner version` says what the build was made of. It links the
// standard library and the platform's own runner package alone.
package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

// Both are set by the linker, `-ldflags "-X main.version=<v> -X main.commit=<sha>"`, as the platform's are, so a
// binary reports what it was built from wherever it was built. A build that was told no version reads `dev`, which
// the runner package says.
var (
	version string
	commit  string
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	code := run(ctx, os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

// run is main with its environment, streams and arguments passed in, so that a test drives it as the command line
// does. Its result is the exit code: 0 for a result that is a run of the project, 1 for a submission that could not
// finish, 2 for a command line, a platform or a CI that refused.
func run(ctx context.Context, args []string, env func(string) (string, bool), stdout, stderr io.Writer) int {
	return runner.Main(ctx, args, env, stdout, stderr, runner.Deps{Version: version, Commit: commit})
}
