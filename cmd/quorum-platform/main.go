// Command quorum-platform serves the platform that reads the results of
// quorum, the code-review CLI. Its subcommands: serve, which runs the api role;
// migrate, which brings the database's schema to this build's; openapi, which
// prints the API's document; and version.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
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

const usage = "usage: quorum-platform serve [--role api] | migrate [down-to <version>] | openapi | version\n"

func main() {
	os.Exit(run(os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

// run is main with its environment, streams and arguments passed in, so a test
// drives it as the command line does. Its result is the exit code: 0 done, 1 a
// failure while running, 2 a command line or a setting it refuses.
func run(args []string, env func(string) (string, bool), stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "migrate":
			return migrate(args[1:], env, stdout, stderr)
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

// migrate brings the database's schema to this build's, as the owner, and writes
// the organization the settings name. `migrate down-to <version>` rolls the
// schema back to a version, by hand. It reads the database's settings and the
// organization's name alone, the ones an init container holds, and lists every one
// it refuses before it touches the database. It waits for a database that is not
// there yet, which a signal ends.
func migrate(args []string, env func(string) (string, bool), stdout, stderr io.Writer) int {
	downTo, ok := downToVersion(args, stderr)
	if !ok {
		return 2
	}

	cfg, problems := config.LoadMigrator(env, config.CheckFile)
	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(stderr, p)
		}
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	var err error
	if downTo >= 0 {
		err = store.MigrateDown(ctx, cfg.Database, downTo, stdout)
	} else {
		err = store.Migrate(ctx, cfg.Database, cfg.Organization, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "migrate: %v\n", err)
		return 1
	}
	return 0
}

// downToVersion reads what follows `migrate`: nothing, which is -1 and means up, or
// `down-to <version>`. Anything else is refused on stderr and is not ok.
func downToVersion(args []string, stderr io.Writer) (version int64, ok bool) {
	if len(args) == 0 {
		return -1, true
	}
	if len(args) != 2 || args[0] != "down-to" {
		fmt.Fprint(stderr, usage)
		return 0, false
	}
	word := args[len(args)-1]
	version, err := strconv.ParseInt(word, 10, 64)
	if err != nil || version < 0 {
		fmt.Fprintf(stderr, "migrate down-to: %q is no version: name a number from 0 up\n", word)
		return 0, false
	}
	return version, true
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

	// The secrets are read by the sign-in's package alone, and what is wrong with them
	// is listed with what is wrong with the settings, before a port is bound.
	cfg, problems := config.Load(env, config.CheckFile, config.ReadFile)
	secrets, secretProblems := authn.Load(cfg, config.ReadFile)
	problems = append(problems, secretProblems...)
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

	// A record made outside any request, by the platform or a library, takes the same
	// format and level as the rest.
	logger := obs.Logger(cfg, stderr)
	slog.SetDefault(logger)
	if limit, container := memoryLimit(os.ReadFile, env); limit > 0 {
		debug.SetMemoryLimit(limit)
		logger.Info("choice", "line", memoryLine(limit, container))
	}
	database, err := store.Open(ctx, cfg.Database)
	if err != nil {
		fmt.Fprintf(stderr, "serve: %v\n", err)
		return 1
	}
	defer database.Close()
	err = server.Run(ctx, cfg, server.Deps{Logger: logger, Version: version, DrainDelay: drainDelay, Store: database, Secrets: secrets, Console: stderr})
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
