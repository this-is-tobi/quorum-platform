package main

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	clientID     = "quorum-platform"
	clientSecret = "command-test-client-secret"
	redirectURI  = "https://platform.example.com/auth/callback"
)

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// validArgs is a command line the command serves: loopback, a free port, one
// client, two users.
func validArgs(t *testing.T) []string {
	t.Helper()
	return []string{
		"--listen", "127.0.0.1:0",
		"--client-id", clientID,
		"--client-secret-file", writeFile(t, "client-secret", clientSecret+"\n"),
		"--redirect-uri", redirectURI,
		"--user", "user-alice:Alice Example:alice@example.com",
		"--user", "user-bob:Bob Example:bob@example.com",
	}
}

// serve runs the command and returns the issuer it logged, its log and a stop
// that sends it its signal and returns its exit code. The test ends it if it has
// not, and fails if the command does not exit 0.
func serve(t *testing.T, args []string) (issuer string, log *platformtest.LockedBuffer, stop func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	log = &platformtest.LockedBuffer{}
	done := make(chan int, 1)
	go func() { done <- run(ctx, args, log) }()
	var once sync.Once
	var exit int
	stop = func() int {
		once.Do(func() {
			cancel()
			select {
			case exit = <-done:
			case <-time.After(10 * time.Second):
				t.Error("the command did not stop within 10 seconds of its signal")
				exit = -1
			}
		})
		return exit
	}
	t.Cleanup(func() {
		if code := stop(); code != 0 {
			t.Errorf("the command exited %d after its signal, want 0; its log:\n%s", code, log)
		}
	})

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case code := <-done:
			t.Fatalf("the command exited %d before it served; its log:\n%s", code, log)
		default:
		}
		scanner := bufio.NewScanner(strings.NewReader(log.String()))
		for scanner.Scan() {
			var line struct {
				Msg    string `json:"msg"`
				Issuer string `json:"issuer"`
			}
			if json.Unmarshal(scanner.Bytes(), &line) == nil && line.Msg == "serving the test OIDC provider" {
				return line.Issuer, log, stop
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the command did not log that it serves within 10 seconds; its log:\n%s", log)
	return "", nil, nil
}

func discovery(t *testing.T, client *http.Client, issuer string) map[string]any {
	t.Helper()
	response, err := client.Get(issuer + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatalf("discovery: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("discovery answered %d, want 200", response.StatusCode)
	}
	var document map[string]any
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatalf("discovery: %v", err)
	}
	return document
}

func TestTheCommandServesTheSameProvider(t *testing.T) {
	issuer, log, _ := serve(t, validArgs(t))
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	document := discovery(t, client, issuer)

	if document["issuer"] != issuer {
		t.Errorf("the discovery issuer is %v, want the logged %s", document["issuer"], issuer)
	}
	if methods, _ := document["code_challenge_methods_supported"].([]any); len(methods) != 1 || methods[0] != "S256" {
		t.Errorf("code_challenge_methods_supported is %v, want [S256]", document["code_challenge_methods_supported"])
	}

	// A whole sign-in as the second user, with the secret the file holds.
	verifier := strings.Repeat("v", 43)
	digest := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"openid profile email"},
		"state":                 {"state-1"},
		"nonce":                 {"nonce-1"},
		"login_hint":            {"user-bob"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest[:])},
		"code_challenge_method": {"S256"},
	}
	redirect, err := client.Get(document["authorization_endpoint"].(string) + "?" + query.Encode())
	if err != nil {
		t.Fatal(err)
	}
	redirect.Body.Close()
	callback, err := url.Parse(redirect.Header.Get("Location"))
	if err != nil || redirect.StatusCode != http.StatusFound {
		t.Fatalf("the authorization endpoint answered %d to %q (%v), want 302 to the redirect URI", redirect.StatusCode, redirect.Header.Get("Location"), err)
	}
	if callback.Query().Get("iss") != issuer || callback.Query().Get("state") != "state-1" || callback.Query().Get("code") == "" {
		t.Fatalf("the callback is %s, want a code, the state and the issuer", callback)
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {callback.Query().Get("code")},
		"redirect_uri": {redirectURI}, "code_verifier": {verifier},
	}
	request, err := http.NewRequest(http.MethodPost, document["token_endpoint"].(string), strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(clientID, clientSecret)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var tokens struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&tokens); err != nil || response.StatusCode != http.StatusOK {
		t.Fatalf("the token endpoint answered %d (%v), want 200 and tokens", response.StatusCode, err)
	}
	parts := strings.Split(tokens.IDToken, ".")
	if len(parts) != 3 {
		t.Fatalf("the ID token %q is no compact JWT", tokens.IDToken)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims struct{ Sub string }
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Sub != "user-bob" {
		t.Errorf("the ID token's claims are %s, want the subject user-bob", payload)
	}

	if strings.Contains(log.String(), clientSecret) {
		t.Errorf("the log holds the client secret:\n%s", log)
	}
	for _, word := range []string{issuer, "user-alice", "alice@example.com", "user-bob", "bob@example.com"} {
		if !strings.Contains(log.String(), word) {
			t.Errorf("the log does not name %q:\n%s", word, log)
		}
	}
}

// A browser opens connections before it has a request for them, and net/http's
// Shutdown waits five seconds for a connection that has sent nothing, since it
// cannot tell it from one whose request is on its way. The command stops at once
// with such a connection open, and exits 0, so that a signal ends it as a
// suite's teardown expects.
func TestTheCommandStopsWithAConnectionThatSentNothing(t *testing.T) {
	var unused net.Conn
	t.Cleanup(func() {
		if unused != nil {
			unused.Close()
		}
	})
	issuer, _, stop := serve(t, validArgs(t))
	var err error
	if unused, err = net.Dial("tcp", strings.TrimPrefix(issuer, "http://")); err != nil {
		t.Fatal(err)
	}
	// The server accepts in turn: once it answers a request on a connection opened
	// after the first, it holds the first, and holds it as new.
	discovery(t, &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}, issuer)

	started := time.Now()
	code := stop()

	if code != 0 {
		t.Errorf("the command exited %d with a connection that sent nothing, want 0", code)
	}
	if took := time.Since(started); took > 3*time.Second {
		t.Errorf("the command took %s to stop with a connection that sent nothing, want it prompt", took)
	}
}

// Shutdown runs the hook that closes the unused connections while the server may
// still report a connection it accepted just before its listener closed: one
// reported new once the hook has run is closed at once, since the hook's look at
// the connections could not hold it.
func TestAConnectionReportedNewAfterTheStopIsClosedToo(t *testing.T) {
	unused := &unusedConns{conns: map[net.Conn]struct{}{}}
	before, beforePeer := net.Pipe()
	after, afterPeer := net.Pipe()
	t.Cleanup(func() {
		for _, conn := range []net.Conn{before, beforePeer, after, afterPeer} {
			conn.Close()
		}
	})
	unused.track(before, http.StateNew)
	unused.close()

	unused.track(after, http.StateNew)

	for name, peer := range map[string]net.Conn{"the connection new before the stop": beforePeer, "the one reported new after it": afterPeer} {
		read := make(chan error, 1)
		go func() {
			_, err := peer.Read(make([]byte, 1))
			read <- err
		}()
		select {
		case err := <-read:
			if !errors.Is(err, io.EOF) {
				t.Errorf("%s: its other end read %v, want EOF", name, err)
			}
		case <-time.After(time.Second):
			t.Errorf("%s is still open a second on", name)
		}
	}
}

func TestTheCommandServesTLSWhenGivenAPair(t *testing.T) {
	certFile, keyFile, pool := throwawayPair(t)

	issuer, _, _ := serve(t, append(validArgs(t), "--tls-cert-file", certFile, "--tls-key-file", keyFile))

	if !strings.HasPrefix(issuer, "https://127.0.0.1:") {
		t.Fatalf("the issuer is %q, want an https address of the listener", issuer)
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	if document := discovery(t, client, issuer); document["issuer"] != issuer {
		t.Errorf("the discovery issuer is %v, want %s", document["issuer"], issuer)
	}
}

// In a cluster the provider listens on every address of its pod and is reached by a Service's name:
// with --issuer it names that, and it is served.
func TestTheCommandServesOnAWildcardAddressWhenItIsToldItsIssuer(t *testing.T) {
	const issuer = "https://oidc.example.com:9443"
	certFile, keyFile, _ := throwawayPair(t)
	args := with(validArgs(t), "--listen", "0.0.0.0:0")
	args = append(args, "--issuer", issuer, "--tls-cert-file", certFile, "--tls-key-file", keyFile)

	named, _, _ := serve(t, args)

	if named != issuer {
		t.Errorf("the provider names %q, want the issuer it was given, %q", named, issuer)
	}
}

func TestTheCommandRefusesWhatItCannotServeAndSaysEachFix(t *testing.T) {
	cases := []struct {
		name   string
		change func(args []string) []string
		want   []string
	}{
		{
			name:   "no client secret file",
			change: without("--client-secret-file"),
			want:   []string{"--client-secret-file: is required"},
		},
		{
			name: "a client secret file that is missing",
			change: func(args []string) []string {
				return with(args, "--client-secret-file", filepath.Join(t.TempDir(), "absent"))
			},
			want: []string{"--client-secret-file:"},
		},
		{
			name:   "a client secret file that is empty",
			change: func(args []string) []string { return with(args, "--client-secret-file", writeFile(t, "empty", "\n")) },
			want:   []string{"--client-secret-file: holds no secret"},
		},
		{
			name:   "no redirect URI",
			change: without("--redirect-uri"),
			want:   []string{"--redirect-uri: is required"},
		},
		{
			name:   "a redirect URI that is no address",
			change: func(args []string) []string { return with(args, "--redirect-uri", "/auth/callback") },
			want:   []string{"--redirect-uri:"},
		},
		{
			name:   "no user",
			change: without("--user", "--user"),
			want:   []string{"--user: at least one is required"},
		},
		{
			name:   "a user with no name or email",
			change: func(args []string) []string { return append(args, "--user", "user-carol") },
			want:   []string{`--user "user-carol": want <subject>:<name>:<email>`},
		},
		{
			name:   "an issuer that is no address",
			change: func(args []string) []string { return with(args, "--issuer", "localhost:9000") },
			want:   []string{"--issuer:"},
		},
		{
			name:   "an IPv4 wildcard listen address with no issuer",
			change: func(args []string) []string { return with(args, "--listen", "0.0.0.0:0") },
			want:   []string{"--listen", "wildcard", "give --issuer the address people reach the provider at"},
		},
		{
			name:   "an IPv6 wildcard listen address with no issuer",
			change: func(args []string) []string { return with(args, "--listen", "[::]:0") },
			want:   []string{"--listen", "wildcard", "give --issuer the address people reach the provider at"},
		},
		{
			name:   "a listen address with no host and no issuer",
			change: func(args []string) []string { return with(args, "--listen", ":0") },
			want:   []string{"--listen", "wildcard", "give --issuer the address people reach the provider at"},
		},
		{
			name:   "a certificate with no key",
			change: func(args []string) []string { return append(args, "--tls-cert-file", "cert.pem") },
			want:   []string{"--tls-cert-file and --tls-key-file: set both or neither"},
		},
		{
			name: "a pair that is missing",
			change: func(args []string) []string {
				return append(args, "--tls-cert-file", "absent.pem", "--tls-key-file", "absent-key.pem")
			},
			want: []string{"--tls-cert-file and --tls-key-file:"},
		},
		{
			name:   "a stray word",
			change: func(args []string) []string { return append(args, "stray") },
			want:   []string{"usage: oidc-test-provider"},
		},
		{
			name: "every problem at once",
			change: func(args []string) []string {
				return without("--client-secret-file")(without("--redirect-uri")(args))
			},
			want: []string{"--client-secret-file: is required", "--redirect-uri: is required"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stderr platformtest.LockedBuffer
			// A command line that is not refused serves, so the run ends by its deadline and the test fails.
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			code := run(ctx, tc.change(validArgs(t)), &stderr)

			if code != 2 {
				t.Fatalf("exit code %d, want 2; stderr:\n%s", code, &stderr)
			}
			for _, word := range tc.want {
				if !strings.Contains(stderr.String(), word) {
					t.Errorf("stderr lacks %q:\n%s", word, &stderr)
				}
			}
			if strings.Contains(stderr.String(), clientSecret) {
				t.Errorf("stderr holds the client secret:\n%s", &stderr)
			}
		})
	}
}

// without drops each named flag, and its value, from a command line.
func without(names ...string) func([]string) []string {
	return func(args []string) []string {
		kept := slices.Clone(args)
		for _, name := range names {
			if at := slices.Index(kept, name); at >= 0 {
				kept = slices.Delete(kept, at, at+2)
			}
		}
		return kept
	}
}

// with sets a flag's value, replacing it when the command line has the flag.
func with(args []string, name, value string) []string {
	kept := slices.Clone(args)
	if at := slices.Index(kept, name); at >= 0 {
		kept[at+1] = value
		return kept
	}
	return append(kept, name, value)
}

// throwawayPair writes a certificate for 127.0.0.1 and its key, and returns them
// with the pool that trusts it.
func throwawayPair(t *testing.T) (certFile, keyFile string, pool *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "oidc-test-provider"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool = x509.NewCertPool()
	pool.AddCert(certificate)
	certFile = writeFile(t, "tls.crt", string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	keyFile = writeFile(t, "tls.key", string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})))
	return certFile, keyFile, pool
}
