//go:build e2e

// Package e2e tests the chart on a kind cluster, from outside: the pods are reached through
// port-forwards, and a client that speaks for a browser reaches the platform and the test provider
// as if their in-cluster names resolved. `make e2e-kind` builds the images, creates the cluster,
// runs ci/kind/deploy.sh and then this package; CI runs the same script and `make e2e-kind-test`.
package e2e

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// What ci/kind/deploy.sh makes: it names the namespace, the release and the files below, and
// nothing here is read back from it, so a rename is made in both.
const (
	namespace = "quorum-platform-e2e"
	release   = "quorum-platform"

	// The Service of the release, whose name the chart makes of the release's.
	service = release

	providerService = "oidc-test-provider"
	providerPort    = 443

	// The CI forge, a Deployment of its own (ci/kind/ci-test-forge.yaml) whose issuer is its Service's address: the
	// platform fetches its keys through the network policy's egress.ci, and a job asks it for a token.
	forgeService = "ci-test-forge"
	forgePort    = 8443
	appPort      = 8080
	internalPort = 9090

	// The throwaway authority's certificate, which deploy.sh hands the platform (oidc.caBundle) and
	// the Gateway's policy (tls.caConfigMap) alike.
	caConfigMap = "e2e-ca"
	caKey       = "ca.crt"

	// The address people open, whose TLS a Gateway would end. No Gateway controller runs in kind, so
	// the client speaks TLS to the pod itself, and this is the Host it sends.
	publicHost = "platform.e2e.example.com"

	// The first person the test provider signs in, and the subject the chart makes the first admin.
	adminSubject = "e2e-admin"

	makeTarget = "make e2e-kind"
)

// serviceHost is the name the pod's certificate is issued for, and the Gateway checks it against.
func serviceHost() string { return service + "." + namespace + ".svc" }

// issuerHost is the name the test provider's certificate is issued for, and the issuer's URL names.
func issuerHost() string { return providerService + "." + namespace + ".svc" }

// forgeHost is the name the CI forge's certificate is issued for, and its issuer's URL names.
func forgeHost() string { return forgeService + "." + namespace + ".svc" }

// forgeIssuer is the CI issuer the platform trusts here, which the forge names in its tokens.
func forgeIssuer() string { return "https://" + forgeHost() + ":" + strconv.Itoa(forgePort) }

// kubectlOutput runs kubectl against the cluster the kubeconfig names, which requireKind has
// checked is kind's. The returned error holds what kubectl said on its error output.
func kubectlOutput(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("kubectl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// kubectl is kubectlOutput that fails the test.
func kubectl(t *testing.T, args ...string) string {
	t.Helper()
	out, err := kubectlOutput(t.Context(), "", args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// kubectlJSON reads the object or the list kubectl prints.
func kubectlJSON(t *testing.T, into any, args ...string) {
	t.Helper()
	out := kubectl(t, append(args, "--output", "json")...)
	if err := json.Unmarshal([]byte(out), into); err != nil {
		t.Fatalf("kubectl %s printed what is no JSON of the kind this test reads: %v", strings.Join(args, " "), err)
	}
}

// requireKind is what every test starts with. It never skips: with no cluster to speak to, the
// test fails, and says how to have one. It refuses any cluster that is not kind's before it
// reads or changes anything in it, so that a wrong KUBECONFIG never tests, or makes pods in, a
// real cluster.
func requireKind(t *testing.T) {
	t.Helper()
	current, err := kubectlOutput(t.Context(), "", "config", "current-context")
	current = strings.TrimSpace(current)
	if err != nil || current == "" {
		t.Fatalf("e2e: no cluster to test: kubectl has no current context (%v). Run `%s`, which creates a kind cluster of its own, "+
			"deploys the chart and runs this test", err, makeTarget)
	}
	if !strings.HasPrefix(current, "kind-") {
		t.Fatalf("e2e: the current context is %q, which is not a kind cluster's (its name starts with kind-): this test makes pods and "+
			"deploys into the cluster it speaks to, so it stops. Run `%s`, which makes its own kubeconfig", current, makeTarget)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if _, err := kubectlOutput(ctx, "", "get", "namespace", namespace, "--request-timeout=20s"); err != nil {
		t.Fatalf("e2e: the cluster %s does not answer, or the deployment is not in it (%v). Run `%s`, which creates the cluster, "+
			"runs ci/kind/deploy.sh and then this test", current, err, makeTarget)
	}
}

var forwarding = regexp.MustCompile(`Forwarding from 127\.0\.0\.1:(\d+) -> \d+`)

// forward port-forwards a local port on the loopback to a port of target (`svc/name` or `pod/name`), for the
// test, and returns the local port.
func forward(t *testing.T, target string, remotePort int) int {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "kubectl", "port-forward", "--address", "127.0.0.1", "--namespace", namespace, target, fmt.Sprintf(":%d", remotePort))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("starting kubectl port-forward: %v", err)
	}
	t.Cleanup(func() {
		cancel()
		_ = cmd.Wait()
	})

	ports := make(chan int, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if m := forwarding.FindStringSubmatch(scanner.Text()); m != nil {
				port, _ := strconv.Atoi(m[1])
				ports <- port
				break
			}
		}
		_, _ = io.Copy(io.Discard, stdout)
	}()
	select {
	case port := <-ports:
		return port
	case <-time.After(30 * time.Second):
		t.Fatalf("kubectl port-forward %s %d did not forward within 30 seconds; it said: %s", target, remotePort, strings.TrimSpace(stderr.String()))
	}
	return 0
}

// authority is the throwaway CA's certificate, from the ConfigMap deploy.sh made of it: the only
// root the client trusts, for the platform and for the issuer alike.
func authority(t *testing.T) *x509.CertPool {
	t.Helper()
	var configMap struct {
		Data map[string]string `json:"data"`
	}
	kubectlJSON(t, &configMap, "get", "configmap", caConfigMap, "--namespace", namespace)
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM([]byte(configMap.Data[caKey])) {
		t.Fatalf("the ConfigMap %s holds no certificate under %s", caConfigMap, caKey)
	}
	return pool
}

// route is a client's three ways out: the name people open the platform at goes to the pod's
// forwarded port, over TLS, the issuer's in-cluster name goes to the test provider's, and the CI
// forge's goes to the forge's. So the platform that sends a person to the issuer, and the client
// that follows, see one issuer's URL, and a job that asks the forge for a token reaches it by the
// name its tokens carry.
type route struct {
	platform, provider, forge http.RoundTripper
}

func (r route) RoundTrip(request *http.Request) (*http.Response, error) {
	switch request.URL.Hostname() {
	case publicHost:
		return r.platform.RoundTrip(request)
	case issuerHost():
		return r.provider.RoundTrip(request)
	case forgeHost():
		return r.forge.RoundTrip(request)
	}
	return nil, fmt.Errorf("e2e: the client reaches %s, %s and %s, not %s", publicHost, issuerHost(), forgeHost(), request.URL.Host)
}

// turns sends each request through the next of its ways out, as a Gateway that sends a person's requests to one pod and then to
// another.
type turns struct {
	ways []http.RoundTripper
	sent atomic.Int64
}

func (w *turns) RoundTrip(request *http.Request) (*http.Response, error) {
	return w.ways[int(w.sent.Add(1)-1)%len(w.ways)].RoundTrip(request)
}

// throughTLS is a way out to a forwarded port, over TLS to a server of that name, which the throwaway CA vouches for. An empty name is
// the one of the address each request names.
func throughTLS(t *testing.T, pool *x509.CertPool, port int, name string) *http.Transport {
	t.Helper()
	transport := &http.Transport{
		DialContext:     dialer(port),
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: name, MinVersion: tls.VersionTLS12},
	}
	t.Cleanup(transport.CloseIdleConnections)
	return transport
}

// dialer always dials the forwarded port, whatever address the request names.
func dialer(port int) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, network, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	}
}

// browser is an HTTP client that speaks for a person's browser: it carries the session's cookie
// itself and follows no redirect, so a test reads each step of a sign-in.
type browser struct {
	*http.Client
}

// newBrowser makes a client whose requests for the public URL go to the pod's forwarded app port,
// over TLS with the Service's name as the server name (the certificate's, as the Gateway checks
// it) and the public URL's host as the Host, whose requests for the issuer go to the test
// provider's forwarded port, and whose requests for the CI forge go to the forge's. All three trust
// the throwaway CA alone.
func newBrowser(t *testing.T, pool *x509.CertPool, appForward, providerForward, forgeForward int) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{Client: &http.Client{
		Transport: route{
			platform: throughTLS(t, pool, appForward, serviceHost()),
			provider: throughTLS(t, pool, providerForward, ""),
			forge:    throughTLS(t, pool, forgeForward, ""),
		},
		Jar:           jar,
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// at is the same browser, its cookies with it, whose requests for the platform go to the pods behind these forwarded ports, each in its
// turn.
func (b *browser) at(t *testing.T, pool *x509.CertPool, pods ...int) *browser {
	t.Helper()
	way := &turns{}
	for _, port := range pods {
		way.ways = append(way.ways, throughTLS(t, pool, port, serviceHost()))
	}
	elsewhere := *b.Client
	out := elsewhere.Transport.(route)
	out.platform = way
	elsewhere.Transport = out
	return &browser{Client: &elsewhere}
}

// platformURL is an address of the platform under the public URL.
func platformURL(path string) string { return "https://" + publicHost + path }

// reply is what a test reads of a response whose body do has read and closed.
type reply struct {
	StatusCode int
	Header     http.Header
}

// do sends a request and reads the whole response. The header every mutating request carries is
// sent on each one, which a read does not mind.
func (b *browser) do(t *testing.T, method, address string, body []byte, contentType string) (reply, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	request, err := http.NewRequestWithContext(t.Context(), method, address, reader)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("X-Quorum-Platform", "1")
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := b.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", method, address, err)
	}
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: reading the response: %v", method, address, err)
	}
	return reply{StatusCode: response.StatusCode, Header: response.Header}, content
}

// signIn signs subject in as a browser does: the platform sends the client to the issuer, which
// answers at once for the person login_hint names, and the callback sets the session's cookie.
func (b *browser) signIn(t *testing.T, subject string) {
	t.Helper()
	b.throughTheIssuer(t, "/auth/login", subject)
}

// confirm has subject, who is signed in, sign in again at the strength the chart names (oidc.stepUpACR), as
// the platform asks before a change of who can do what.
func (b *browser) confirm(t *testing.T, subject string) {
	t.Helper()
	b.throughTheIssuer(t, "/auth/login?step-up=true&return=/settings/teams", subject)
}

// throughTheIssuer follows a sign-in that the path begins, to the page it ends at.
func (b *browser) throughTheIssuer(t *testing.T, path, subject string) {
	t.Helper()
	login, _ := b.do(t, http.MethodGet, platformURL(path), nil, "")
	authorize, err := url.Parse(login.Header.Get("Location"))
	if login.StatusCode != http.StatusFound || err != nil {
		t.Fatalf("GET %s answered %d with Location %q, want a 302 to the issuer", path, login.StatusCode, login.Header.Get("Location"))
	}
	if authorize.Hostname() != issuerHost() {
		t.Fatalf("the platform sends people to %s, want the issuer %s", authorize.Host, issuerHost())
	}
	query := authorize.Query()
	query.Set("login_hint", subject)
	authorize.RawQuery = query.Encode()

	back, _ := b.do(t, http.MethodGet, authorize.String(), nil, "")
	if back.StatusCode != http.StatusFound {
		t.Fatalf("the issuer answered %d to the sign-in of %s, want a 302 to the callback", back.StatusCode, subject)
	}
	done, _ := b.do(t, http.MethodGet, back.Header.Get("Location"), nil, "")
	if location := done.Header.Get("Location"); done.StatusCode != http.StatusFound || strings.Contains(location, "/sign-in") {
		t.Fatalf("the sign-in of %s ended with %d and Location %q, want a 302 that is no sign-in page", subject, done.StatusCode, location)
	}
}

// getJSON reads a 200 JSON response into into.
func (b *browser) getJSON(t *testing.T, path string, into any) {
	t.Helper()
	response, content := b.do(t, http.MethodGet, platformURL(path), nil, "")
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s answered %d: %s", path, response.StatusCode, content)
	}
	if err := json.Unmarshal(content, into); err != nil {
		t.Fatalf("GET %s answered what is no JSON of the kind this test reads: %v", path, err)
	}
}
