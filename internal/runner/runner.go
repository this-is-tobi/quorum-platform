// Package runner is quorum-runner: the command a CI job runs to submit the result of a review to the platform. It
// reads the token the job's CI gives it, exchanges that token at the platform for one that uploads to one project,
// uploads the result file and prints what the platform made of it, in lines a person reads in the job's log. A person at
// a terminal, with no CI token, signs in as themselves instead: the platform gives a code, which the person types on the
// project's page and allows, and the token that results is theirs.
//
// It links the standard library alone, and the runner of a job is where the platform's words, a project's name, a
// refusal's title, a result's note, arrive as text from outside: each line it prints is passed whole through
// inert.Line. No token is ever printed, logged, put in an address or in an error: the lines are written from fixed
// words, the platform's own, and the counts it sent.
package runner

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/inert"
)

// The exits of the command, as Decision 12 gives them: the result is a run of the project, the command could not
// finish, or the command or the platform refused.
const (
	ExitDone     = 0
	ExitCouldNot = 1
	ExitRefused  = 2
)

const (
	usage = "usage: quorum-runner submit --url <platform> --project <slug> [--timeout <duration>] <result.json>\n" +
		"       quorum-runner version\n"

	// noCIToken is the refusal of a command that has no CI token and no person to sign in: not at a terminal, or in a CI job, which
	// never waits for a person.
	noCIToken = "refused: no CI token here: run it in a GitHub Actions job whose permissions hold id-token: write, " +
		"or on a terminal to sign in as yourself"

	// unsafeCIAddress is the refusal of an address the job's CI token is asked for at that would carry the request token
	// in the clear or to nowhere: it names neither the address nor the token.
	unsafeCIAddress = "ACTIONS_ID_TOKEN_REQUEST_URL must be https, or http on this machine's loopback"

	defaultTimeout = 5 * time.Minute

	// stepSummaryVariable names the file GitHub Actions gives a step to write its summary to.
	stepSummaryVariable = "GITHUB_STEP_SUMMARY"
)

// Env reads the environment: the value of a variable and whether it is set.
type Env func(key string) (string, bool)

// Deps are the seams of the command, and the zero value of each is the real thing.
type Deps struct {
	// Client sends every request, as the command's own limits shape it: a copy of it, with a limit of 30 seconds a
	// request and no redirect followed, whatever it was given. Default: the standard library's.
	Client *http.Client
	// Terminal says whether stderr is a person's terminal, where the device sign-in shows its code. A job's CI token is
	// read whatever it says, and a command with neither the token nor a terminal refuses. Default: whether stderr is a
	// character device other than the null device.
	Terminal func() bool
	// Clock tells the time that a Retry-After given as a date is waited until. Default: the system's.
	Clock func() time.Time
	// Sleep waits between two attempts, and ends at once with the context's error when the context ends. Default: a
	// timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// Version and Commit are what the build was made of, which `version` prints and a request's User-Agent names.
	Version, Commit string
}

func (d Deps) clock() time.Time {
	if d.Clock != nil {
		return d.Clock()
	}
	return time.Now()
}

func (d Deps) sleep(ctx context.Context, wait time.Duration) error {
	if d.Sleep != nil {
		return d.Sleep(ctx, wait)
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (d Deps) version() string {
	if d.Version == "" {
		return "dev"
	}
	return d.Version
}

// Main is the command: args are what follows its name, and the result is its exit code. A line on stdout says what
// was submitted, and a line on stderr why it was not.
func Main(ctx context.Context, args []string, env Env, stdout, stderr io.Writer, deps Deps) int {
	if len(args) > 0 {
		switch args[0] {
		case "submit":
			return submit(ctx, args[1:], env, stdout, stderr, deps)
		case "version":
			if len(args) == 1 {
				printVersion(stdout, deps)
				return ExitDone
			}
		case "help", "-h", "--help":
			if len(args) == 1 {
				fmt.Fprint(stdout, usage)
				return ExitDone
			}
		}
	}
	fmt.Fprint(stderr, usage)
	return ExitRefused
}

func printVersion(stdout io.Writer, deps Deps) {
	if deps.Commit == "" {
		fmt.Fprintf(stdout, "quorum-runner %s\n", deps.version())
		return
	}
	fmt.Fprintf(stdout, "quorum-runner %s (%s)\n", deps.version(), deps.Commit)
}

// stop is what ends the command without a submission: the exit, and the line that says why.
type stop struct {
	exit int
	line string
}

// Error is the line, so that a stop is what a function that fails with an error returns.
func (s *stop) Error() string { return s.line }

func refused(why string) *stop { return &stop{ExitRefused, "refused: " + why} }

func couldNot(why string) *stop { return &stop{ExitCouldNot, "could not submit: " + why} }

func cannotRead(path string) *stop { return couldNot(path + " cannot be read") }

// say writes a line, inert and whole.
func say(w io.Writer, line string) { fmt.Fprintln(w, inert.Line(line)) }

// options are what the command line asks for, once it is checked.
type options struct {
	origin  string
	project string
	file    string
	timeout time.Duration
}

func submit(ctx context.Context, args []string, env Env, stdout, stderr io.Writer, deps Deps) int {
	opts, err := parseSubmit(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return ExitDone
	}
	if err != nil {
		say(stderr, refused(err.Error()).line)
		fmt.Fprint(stderr, usage)
		return ExitRefused
	}

	s := &session{deps: deps, origin: opts.origin, project: opts.project, timeout: opts.timeout}
	if requestAddress, requestToken, found := ciRequestOf(env); found {
		return s.submitFromCI(ctx, requestAddress, requestToken, opts, env, stdout, stderr)
	}
	if !deps.atATerminal(env) {
		say(stderr, noCIToken)
		return ExitRefused
	}
	return s.submitAsAPerson(ctx, opts, env, stdout, stderr)
}

// submitFromCI is the submission of a job that holds a CI token: it is exchanged for a submit token, and the result is uploaded
// with it, the whole within the command's timeout.
func (s *session) submitFromCI(ctx context.Context, requestAddress, requestToken string, opts options, env Env, stdout, stderr io.Writer) int {
	requestURL, ok := ciAddressOf(requestAddress)
	if !ok {
		say(stderr, refused(unsafeCIAddress).line)
		return ExitRefused
	}
	// A CI token is exchanged once, so a file that cannot be read is found before one is spent.
	if err := readable(opts.file); err != nil {
		say(stderr, cannotRead(opts.file).line)
		return ExitCouldNot
	}

	ctx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()

	// Each attempt at the exchange asks the CI for a token of its own: the platform takes a CI token once.
	submitToken, ended := retrying(ctx, s, func() (string, *failure) {
		ciToken, failed := s.askCI(ctx, requestURL, requestToken)
		if failed != nil {
			return "", failed
		}
		return s.exchange(ctx, ciToken)
	})
	if ended != nil {
		say(stderr, ended.line)
		return ended.exit
	}
	return s.uploadAndReport(ctx, submitToken, opts, env, stdout, stderr)
}

// submitAsAPerson is the submission of a person at a terminal, with no CI token: the person is signed in at the platform by a
// code they allow on the project's page, and the token is theirs. A code is shown only for a file that can be sent, so that
// no one allows a code for nothing.
func (s *session) submitAsAPerson(ctx context.Context, opts options, env Env, stdout, stderr io.Writer) int {
	if err := readable(opts.file); err != nil {
		say(stderr, cannotRead(opts.file).line)
		return ExitCouldNot
	}
	submitToken, err := s.deviceToken(ctx, stderr)
	if err != nil {
		var ended *stop
		if !errors.As(err, &ended) {
			ended = couldNot(err.Error())
		}
		say(stderr, ended.line)
		return ended.exit
	}
	// The wait for the person was the code's own, and the timeout counts from the token: what is left is the submission.
	ctx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()
	return s.uploadAndReport(ctx, submitToken, opts, env, stdout, stderr)
}

// uploadAndReport sends the result with the submit token and prints what the platform made of it, as a CI job's log and a person's
// terminal read it alike.
func (s *session) uploadAndReport(ctx context.Context, submitToken string, opts options, env Env, stdout, stderr io.Writer) int {
	// The submit token lasts ten minutes and an upload of the same bytes is the run it made: an upload is attempted again
	// with the token it has.
	sent, ended := retrying(ctx, s, func() (report, *failure) { return s.upload(ctx, submitToken, opts.file) })
	if ended != nil {
		say(stderr, ended.line)
		return ended.exit
	}

	for _, line := range sent.lines {
		say(stdout, line)
	}
	if path, set := env(stepSummaryVariable); set && path != "" {
		summary := fmt.Sprintf("submitted to the platform as run #%d: %s", sent.number, runAddress(opts.origin, opts.project, sent.number))
		if err := appendLine(path, inert.Line(summary)); err != nil {
			say(stderr, "warning: the step summary could not be written")
		}
	}
	return ExitDone
}

// slugShape is the shape of a project's slug, which the platform holds every slug to.
var slugShape = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)

// parseSubmit reads and checks the command line of `submit`. Its error is the refusal, in the words after `refused: `,
// and flag.ErrHelp for a request for the usage.
func parseSubmit(args []string) (options, error) {
	flags := flag.NewFlagSet("submit", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	address := flags.String("url", "", "the platform's public URL")
	project := flags.String("project", "", "the project's slug")
	timeout := flags.Duration("timeout", defaultTimeout, "how long the whole command may take, except the wait for a person at a terminal, which the code's life bounds")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}

	var opts options
	switch {
	case *address == "":
		return opts, errors.New("--url is needed")
	case *project == "":
		return opts, errors.New("--project is needed")
	}
	origin, err := originOf(*address)
	if err != nil {
		return opts, err
	}
	if !slugShape.MatchString(*project) {
		return opts, errors.New("--project is no project's slug: lowercase letters, digits, dots, underscores and hyphens, " +
			"from 1 to 64 characters, starting and ending with a letter or a digit")
	}
	if flags.NArg() != 1 {
		return opts, errors.New("name the one result file to submit")
	}
	if *timeout <= 0 {
		return opts, errors.New("--timeout must be longer than zero")
	}
	return options{origin: origin, project: *project, file: flags.Arg(0), timeout: *timeout}, nil
}

// originOf is the platform's address in the form the platform compares an audience in: the scheme and the host, with no
// trailing slash and none of the port https implies. It is https, or http on a loopback host, and it is nothing
// more: a path, a query, a fragment or credentials in it are refused, and never repeated.
func originOf(address string) (string, error) {
	errScheme := errors.New("--url must be https, or http on this machine's loopback")
	errShape := errors.New("--url must be the platform's address alone: a scheme and a host, such as https://platform.example.com, " +
		"with no path, query, fragment or credentials")
	parsed, err := url.Parse(address)
	switch {
	case err != nil:
		return "", errShape
	case parsed.Scheme != "https" && parsed.Scheme != "http":
		return "", errScheme
	case parsed.Hostname() == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") ||
		parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || parsed.Opaque != "":
		return "", errShape
	case !carriesTokens(parsed):
		return "", errScheme
	}
	// A URL's scheme and host are no matter of case, and the audience is compared as the text it is.
	host := strings.ToLower(parsed.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := parsed.Port(); port != "" && (parsed.Scheme != "https" || port != "443") {
		host += ":" + port
	}
	return parsed.Scheme + "://" + host, nil
}

// readable says whether the file is one the command can send: a file that opens, and a regular one.
func readable(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	_ = file.Close()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("not a regular file")
	}
	return nil
}

// appendLine adds a line to the file the job's step summary is, which the job's runner made.
func appendLine(path, line string) error {
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(file, line); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// carriesTokens says whether an address is one a token may be sent to: https, or http where nothing leaves the
// machine. It is the one rule of both addresses the command sends a token to, the platform's and the CI's.
func carriesTokens(address *url.URL) bool {
	return address.Scheme == "https" || (address.Scheme == "http" && loopback(address.Hostname()))
}

// loopback says whether a host names this machine: localhost, or an address of the loopback.
func loopback(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
