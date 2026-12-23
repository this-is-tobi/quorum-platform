// Command oidc-test-provider serves the test OIDC provider of internal/oidctest
// as a process: for the browser suite on loopback, and for the kind test, where
// it serves a certificate of the throwaway CA the deploy script makes. A helper of
// the tests and of CI: no image a release builds holds it.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
)

const usage = "usage: oidc-test-provider --client-secret-file <file> --redirect-uri <uri> " +
	"--user <subject>:<name>:<email>[:<acr>] [--user ...] [--acr <level>] [--listen <address>] [--issuer <url>] [--client-id <id>] " +
	"[--tls-cert-file <file> --tls-key-file <file>] [--ci-request-token-file <file> --ci-claims-file <file>]\n"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stderr)
	stop()
	os.Exit(code)
}

// run is main with its context, arguments and stderr passed in, so a test drives
// it as the command line does and ends it by cancelling ctx. Its result is the
// exit code: 0 stopped by its signal, 1 a failure while running, 2 a command
// line it refuses.
func run(ctx context.Context, args []string, stderr io.Writer) int {
	flags := flag.NewFlagSet("oidc-test-provider", flag.ContinueOnError)
	flags.SetOutput(stderr)
	listen := flags.String("listen", "127.0.0.1:0", "the address to listen on")
	issuerFlag := flags.String("issuer", "", "the issuer the provider names, which may carry a path (default: the address it listens on; required when that is a wildcard)")
	clientID := flags.String("client-id", "quorum-platform", "the one client the provider knows")
	secretFile := flags.String("client-secret-file", "", "the file that holds the client's secret")
	redirectURI := flags.String("redirect-uri", "", "the client's redirect URI, which the provider matches exactly")
	certFile := flags.String("tls-cert-file", "", "serve TLS with this certificate, and --tls-key-file's key")
	keyFile := flags.String("tls-key-file", "", "the key of --tls-cert-file")
	ciTokenFile := flags.String("ci-request-token-file", "", "make the provider a CI forge: the file that holds the request token a job asks for its ID token with")
	ciClaimsFile := flags.String("ci-claims-file", "", "the JSON file of the claims a CI forge's tokens carry, as the field names of oidctest.CIClaims write them")
	acr := flags.String("acr", "", "sign everyone in at this level, whatever level a client asks for, as a provider that ignores the question does")
	var userWords []string
	flags.Func("user", "a person to sign in, as "+userForm+", with the strongest level they can reach when a client asks for it; repeatable, the first is the default", func(word string) error {
		userWords = append(userWords, word)
		return nil
	})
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

	var problems []string
	secret, problem := readSecret("--client-secret-file", "secret", *secretFile)
	problems = appendProblem(problems, problem)
	ciToken, ciClaims, ciProblems := loadCI(*ciTokenFile, *ciClaimsFile)
	problems = append(problems, ciProblems...)
	problems = appendProblem(problems, checkAddress("--redirect-uri", *redirectURI, true))
	if *issuerFlag != "" {
		problems = appendProblem(problems, checkAddress("--issuer", *issuerFlag, false))
	}
	if *issuerFlag == "" {
		problems = appendProblem(problems, checkListenNamesAnIssuer(*listen))
	}
	people, userProblems := parseUsers(userWords)
	problems = append(problems, userProblems...)
	pair, problem := loadPair(*certFile, *keyFile)
	problems = appendProblem(problems, problem)
	if len(problems) > 0 {
		for _, problem := range problems {
			fmt.Fprintln(stderr, problem)
		}
		return 2
	}

	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", *listen)
	if err != nil {
		fmt.Fprintf(stderr, "oidc-test-provider: %v\n", err)
		return 1
	}
	defer func() { _ = listener.Close() }()
	issuer := *issuerFlag
	if issuer == "" {
		issuer = "http://" + listener.Addr().String()
		if pair != nil {
			issuer = "https://" + listener.Addr().String()
		}
	}
	provider, err := oidctest.NewProvider(issuer, oidctest.Options{
		ClientID: *clientID, ClientSecret: secret, RedirectURI: *redirectURI, Users: people,
		CIRequestToken: ciToken, CIDefaults: ciClaims, Hostile: oidctest.Hostile{OtherACR: *acr},
	})
	if err != nil {
		fmt.Fprintf(stderr, "oidc-test-provider: %v\n", err)
		return 2
	}

	// The log names the issuer and the people and never the secret, which nothing
	// here holds but the provider's options.
	logger := slog.New(slog.NewJSONHandler(stderr, nil))
	for _, user := range people {
		logger.Info("a user the provider signs in", "subject", user.Subject, "name", user.Name, "email", user.Email)
	}
	logger.Info("serving the test OIDC provider",
		"issuer", provider.URL(), "listen", listener.Addr().String(), "tls", pair != nil,
		"client_id", *clientID, "redirect_uri", *redirectURI, "ci_forge", ciToken != "")

	unused := &unusedConns{conns: map[net.Conn]struct{}{}}
	server := &http.Server{Handler: provider.Handler(), ReadHeaderTimeout: 10 * time.Second, ConnState: unused.track}
	server.RegisterOnShutdown(unused.close)
	served := make(chan error, 1)
	if pair != nil {
		server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{*pair}, MinVersion: tls.VersionTLS12}
		go func() { served <- server.ServeTLS(listener, "", "") }()
	} else {
		go func() { served <- server.Serve(listener) }()
	}
	select {
	case err := <-served:
		fmt.Fprintf(stderr, "oidc-test-provider: %v\n", err)
		return 1
	case <-ctx.Done():
		stopped, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(stopped); err != nil {
			fmt.Fprintf(stderr, "oidc-test-provider: %v\n", err)
			return 1
		}
		return 0
	}
}

// unusedConns holds the connections accepted that have sent nothing yet. A
// browser opens connections ahead of its requests, and so does Go's own client
// when a request and a connection that frees up race for each other. net/http's
// Shutdown cannot tell such a connection from one whose request is on its way, so
// it counts one as busy for five seconds and gives up waiting, which would make a
// signal take five seconds to answer and the command exit 1. This provider has
// no request worth waiting for on a connection that has sent none: when it stops,
// it closes them.
type unusedConns struct {
	mu    sync.Mutex
	conns map[net.Conn]struct{}
	// stopped says close has run. Shutdown runs it while the server may still report
	// a connection it accepted just before its listener closed, which close could not
	// see: such a connection is closed as it is reported.
	stopped bool
}

// track is the server's ConnState: a connection is unused from its start until it
// is anything else, a request, a close or a hijack.
func (u *unusedConns) track(conn net.Conn, state http.ConnState) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if state == http.StateNew {
		if u.stopped {
			_ = conn.Close()
			return
		}
		u.conns[conn] = struct{}{}
		return
	}
	delete(u.conns, conn)
}

func (u *unusedConns) close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.stopped = true
	for conn := range u.conns {
		_ = conn.Close()
	}
}

func appendProblem(problems []string, problem string) []string {
	if problem == "" {
		return problems
	}
	return append(problems, problem)
}

// readSecret is a secret, the file's content without the whitespace around it, or
// the problem with the file; noun is what the file should hold. A secret is a file,
// never a value on a command line.
func readSecret(flagName, noun, path string) (secret, problem string) {
	if path == "" {
		return "", flagName + ": is required: a file that holds the client's " + noun
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return "", flagName + ": " + err.Error()
	}
	if secret = strings.TrimSpace(string(content)); secret == "" {
		return "", flagName + ": holds no " + noun + ": " + path + " is empty"
	}
	return secret, ""
}

// loadCI is what makes the provider a CI forge: the request token and the claims of its tokens, or neither, or
// the problems with the flags. Both files are given or none, since a forge with a request token and no claims
// would answer a job with a token that holds nothing.
func loadCI(tokenFile, claimsFile string) (token string, claims oidctest.CIClaims, problems []string) {
	switch {
	case tokenFile == "" && claimsFile == "":
		return "", oidctest.CIClaims{}, nil
	case claimsFile == "":
		return "", oidctest.CIClaims{}, []string{"--ci-claims-file: is required with --ci-request-token-file"}
	case tokenFile == "":
		return "", oidctest.CIClaims{}, []string{"--ci-request-token-file: is required with --ci-claims-file"}
	}
	token, problem := readSecret("--ci-request-token-file", "token", tokenFile)
	problems = appendProblem(problems, problem)
	content, err := os.ReadFile(claimsFile)
	if err != nil {
		return "", claims, appendProblem(problems, "--ci-claims-file: "+err.Error())
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&claims); err != nil {
		problems = appendProblem(problems, "--ci-claims-file: "+claimsFile+" is no JSON object of CI claims: "+err.Error())
	}
	if err := claims.Validate(); err != nil {
		problems = appendProblem(problems, "--ci-claims-file: "+err.Error())
	}
	return token, claims, problems
}

// checkAddress is the problem with a flag that must hold an absolute http or
// https address, or "".
func checkAddress(flagName, value string, required bool) string {
	if value == "" {
		if required {
			return flagName + ": is required: an http or https address"
		}
		return ""
	}
	address, err := url.Parse(value)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return fmt.Sprintf("%s: %q is no absolute http or https address", flagName, value)
	}
	return ""
}

// checkListenNamesAnIssuer is the problem with a listen address that is a wildcard, "" when it is not. With
// no --issuer the provider names the address it listens on, and a wildcard (0.0.0.0, [::], or no host at
// all) is one nobody can reach: every discovery document would send a client to it.
func checkListenNamesAnIssuer(listen string) string {
	host, _, err := net.SplitHostPort(listen)
	if err != nil {
		return ""
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		return ""
	}
	return fmt.Sprintf("--listen %q is a wildcard address, so the issuer the provider would name is one nobody can reach: "+
		"give --issuer the address people reach the provider at", listen)
}

// userForm is how a --user names a person.
const userForm = "<subject>:<name>:<email>[:<acr>]"

func parseUsers(words []string) (people []oidctest.User, problems []string) {
	if len(words) == 0 {
		return nil, []string{"--user: at least one is required: " + userForm}
	}
	for _, word := range words {
		parts := strings.SplitN(word, ":", 4)
		if len(parts) < 3 || parts[0] == "" || (len(parts) == 4 && parts[3] == "") {
			problems = append(problems, fmt.Sprintf("--user %q: want %s", word, userForm))
			continue
		}
		user := oidctest.User{Subject: parts[0], Name: parts[1], Email: parts[2]}
		if len(parts) == 4 {
			user.ACR = parts[3]
		}
		people = append(people, user)
	}
	return people, problems
}

// loadPair is the TLS pair the flags name, nil when neither is set, or the
// problem with them.
func loadPair(certFile, keyFile string) (*tls.Certificate, string) {
	if certFile == "" && keyFile == "" {
		return nil, ""
	}
	if certFile == "" || keyFile == "" {
		return nil, "--tls-cert-file and --tls-key-file: set both or neither"
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, "--tls-cert-file and --tls-key-file: " + err.Error()
	}
	return &pair, ""
}
