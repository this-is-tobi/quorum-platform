// Command quorum-platform serves the platform that reads the results of
// quorum, the code-review CLI. Its subcommands: serve, which runs the api role;
// openapi, which prints the API's document; and version.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

// Both are set by the linker, `-ldflags "-X main.version=<v> -X main.commit=<sha>"`:
// the Makefile's build and the Dockerfile's say the same two things, so a binary
// reports what it was built from wherever it was built.
var (
	version = "dev"
	commit  = ""
)

// drainDelay is how long a server that was told to stop keeps answering with
// /readyz at 503, so that what routes to it stops first. A test shortens it.
var drainDelay = 5 * time.Second

const usage = "usage: quorum-platform serve [--role api] | openapi | version\n"

func main() {
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

// run is main with its environment, streams and arguments passed in, so a test
// drives it as the command line does. Its result is the exit code: 0 done, 1 a
// failure while running, 2 a command line or a setting it refuses.
func run(args []string, env func(string) (string, bool), stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "version":
			if len(args) == 1 {
				return printVersion(stdout)
			}
		case "openapi":
			if len(args) == 1 {
				return printOpenAPI(stdout, stderr)
			}
		case "serve":
			return serve(args[1:], env, stderr)
		}
	}
	fmt.Fprint(stderr, usage)
	return 2
}

func printVersion(stdout io.Writer) int {
	if commit == "" {
		fmt.Fprintf(stdout, "quorum-platform %s\n", version)
	} else {
		fmt.Fprintf(stdout, "quorum-platform %s (%s)\n", version, commit)
	}
	return 0
}

func printOpenAPI(stdout, stderr io.Writer) int {
	document, err := server.OpenAPI()
	if err != nil {
		fmt.Fprintf(stderr, "openapi: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(document); err != nil {
		fmt.Fprintf(stderr, "openapi: %v\n", err)
		return 1
	}
	return 0
}

// serve runs the api role. It lists every setting it refuses, each with its fix,
// before it binds a port, and exits 2; once running it logs to stderr, in the
// format the configuration chose.
func serve(args []string, env func(string) (string, bool), stderr io.Writer) int {
	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(stderr)
	role := flags.String("role", "", "the role to serve; this release serves api alone (default api, or QUORUM_PLATFORM_ROLE)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	if *role != "" {
		if code := refuseRole(*role, stderr); code != 0 {
			return code
		}
		// The flag outranks the variable, as a flag does.
		fromEnv := env
		env = func(name string) (string, bool) {
			if name == "QUORUM_PLATFORM_ROLE" {
				return *role, true
			}
			return fromEnv(name)
		}
	}

	cfg, problems := config.Load(env, config.CheckFile, config.ReadFile)
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(stderr, p)
		}
		return 2
	}

	ctx := context.Background()
	shutdownTracing, err := obs.Tracing(ctx, env)
	if err != nil {
		fmt.Fprintf(stderr, "serve: traces: %v\n", err)
		return 1
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(flush)
	}()

	logger := obs.Logger(cfg, stderr)
	err = server.Run(ctx, cfg, server.Deps{Logger: logger, Version: version, DrainDelay: drainDelay})
	var problem config.Problem
	switch {
	case err == nil:
		return 0
	case errors.As(err, &problem):
		fmt.Fprintln(stderr, problem)
		return 2
	default:
		fmt.Fprintf(stderr, "serve: %v\n", err)
		return 1
	}
}

// refuseRole answers --role: the api role is served, the roles later releases
// bring are named with when, and any other is no role.
func refuseRole(role string, stderr io.Writer) int {
	if role == "api" {
		return 0
	}
	if when, later := config.LaterRole(role); later {
		fmt.Fprintf(stderr, "--role %s: %s\n", role, when)
		return 2
	}
	fmt.Fprintf(stderr, "--role %s: is no role of the binary; this release serves the role api alone\n", role)
	return 2
}
