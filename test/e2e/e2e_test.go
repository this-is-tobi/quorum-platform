//go:build e2e

package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// What these tests read of the deployment is the pods, the objects the chart renders and the
// platform's own answers, through the forwards and the client of forward.go. None reads a
// Secret: the throwaway CA's certificate is a ConfigMap, and the sign-in goes through the test
// provider.

type podList struct {
	Items []struct {
		Metadata struct {
			Name   string            `json:"name"`
			Labels map[string]string `json:"labels"`
		} `json:"metadata"`
		Status struct {
			Phase      string `json:"phase"`
			Conditions []struct {
				Type   string `json:"type"`
				Status string `json:"status"`
			} `json:"conditions"`
		} `json:"status"`
	} `json:"items"`
}

func (p podList) ready(index int) bool {
	for _, condition := range p.Items[index].Status.Conditions {
		if condition.Type == "Ready" {
			return condition.Status == "True"
		}
	}
	return false
}

// podsReady waits for every pod of the namespace that is not finished to be ready, and for the
// pods the deployment is made of to be there. A pod that is not ready says what it last logged:
// a failure with no log teaches nothing.
func podsReady(t *testing.T) {
	t.Helper()
	wanted := map[string]int{
		"app.kubernetes.io/name=" + release:         2,
		"app.kubernetes.io/name=" + providerService: 1,
		"cnpg.io/cluster=" + release + "-cnpg":      1,
	}
	deadline := time.Now().Add(3 * time.Minute)
	for {
		var pods podList
		kubectlJSON(t, &pods, "get", "pods", "--namespace", namespace)
		var waiting []string
		counts := map[string]int{}
		for i, pod := range pods.Items {
			if pod.Status.Phase == "Succeeded" {
				continue
			}
			for selector := range wanted {
				key, value, _ := strings.Cut(selector, "=")
				if pod.Metadata.Labels[key] == value {
					counts[selector]++
				}
			}
			if pod.Status.Phase != "Running" || !pods.ready(i) {
				waiting = append(waiting, pod.Metadata.Name+" ("+pod.Status.Phase+")")
			}
		}
		missing := ""
		for selector, want := range wanted {
			if counts[selector] != want {
				missing += fmt.Sprintf(" %d pods of %s, want %d;", counts[selector], selector, want)
			}
		}
		if len(waiting) == 0 && missing == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("after 3 minutes the pods are not all ready. Not ready: %v.%s\n%s", waiting, missing, lastLogs(t, waiting))
		}
		time.Sleep(3 * time.Second)
	}
}

// lastLogs is what each named pod last logged, every container of it.
func lastLogs(t *testing.T, pods []string) string {
	t.Helper()
	var report strings.Builder
	for _, name := range pods {
		name, _, _ = strings.Cut(name, " ")
		logs, err := kubectlOutput(t.Context(), "", "logs", "--namespace", namespace, name, "--all-containers", "--tail=15", "--prefix")
		if err != nil {
			logs = err.Error()
		}
		fmt.Fprintf(&report, "--- %s ---\n%s\n", name, logs)
	}
	return report.String()
}

// deployment reads the cluster, waits for the pods and forwards the platform's and the test
// provider's ports to a client that trusts the throwaway CA.
type deployment struct {
	pool    *x509.CertPool
	app     int
	browser *browser
}

func deploy(t *testing.T) deployment {
	t.Helper()
	requireKind(t)
	podsReady(t)
	pool := authority(t)
	app := forward(t, "svc/"+service, appPort)
	provider := forward(t, "svc/"+providerService, providerPort)
	return deployment{pool: pool, app: app, browser: newBrowser(t, pool, app, provider)}
}

// signedInAdmin is the browser after the bootstrap admin signed in through the test provider.
func signedInAdmin(t *testing.T) deployment {
	t.Helper()
	d := deploy(t)
	d.browser.signIn(t, adminSubject)
	return d
}

func TestTheDeploymentIsReadyWithRestrictedPodsAndItsSchema(t *testing.T) {
	requireKind(t)
	podsReady(t)

	var enforced struct {
		Metadata struct {
			Labels map[string]string `json:"labels"`
		} `json:"metadata"`
	}
	kubectlJSON(t, &enforced, "get", "namespace", namespace)
	if got := enforced.Metadata.Labels["pod-security.kubernetes.io/enforce"]; got != "restricted" {
		t.Errorf("the namespace enforces the pod security level %q, want restricted: the chart's pods must pass it, not be waved through", got)
	}

	internal := forward(t, "svc/"+service, internalPort)
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", internal))
	if err != nil {
		t.Fatalf("GET /readyz on the internal port: %v", err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	if response.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != "ready" {
		t.Errorf("/readyz answered %d %q, want 200 ready: the schema is migrated and the database answers", response.StatusCode, body)
	}
}

func TestTheShellCarriesTheEnforcedPolicy(t *testing.T) {
	d := signedInAdmin(t)

	nonces := map[string]bool{}
	for range 2 {
		response, body := d.browser.do(t, http.MethodGet, platformURL("/"), nil, "")
		if response.StatusCode != http.StatusOK {
			t.Fatalf("GET / answered %d, want the shell", response.StatusCode)
		}
		if report := response.Header.Get("Content-Security-Policy-Report-Only"); report != "" {
			t.Errorf("the shell carries a report-only policy %q: the chart enforces it", report)
		}
		policy := response.Header.Get("Content-Security-Policy")
		found := regexp.MustCompile(`script-src 'nonce-([A-Za-z0-9_/+=-]+)' 'strict-dynamic'`).FindStringSubmatch(policy)
		if found == nil {
			t.Fatalf("the shell's policy is %q, want one with a script nonce and strict-dynamic", policy)
		}
		for _, directive := range []string{"default-src 'none'", "require-trusted-types-for 'script'", "trusted-types vue", "frame-ancestors 'none'"} {
			if !strings.Contains(policy, directive) {
				t.Errorf("the shell's policy %q lacks %s", policy, directive)
			}
		}
		if !strings.Contains(string(body), `nonce="`+found[1]+`"`) {
			t.Errorf("the shell's tags do not carry the nonce its policy names")
		}
		nonces[found[1]] = true
		if response.Header.Get("Strict-Transport-Security") == "" {
			t.Errorf("the shell asks for no HSTS, though people open the platform at an https address")
		}
	}
	if len(nonces) != 2 {
		t.Errorf("two requests of the shell were given %d nonce, want a fresh one each", len(nonces))
	}

	var choices struct {
		Policy struct {
			Enforced bool `json:"enforced"`
		} `json:"policy"`
		Lines []string `json:"lines"`
	}
	d.browser.getJSON(t, "/v1/admin/choices", &choices)
	if !choices.Policy.Enforced {
		t.Errorf("the choices say the policy is report-only, want it enforced; lines: %v", choices.Lines)
	}
}

func TestTheBootstrapAdminSignsInAndUploads(t *testing.T) {
	d := deploy(t)

	var before struct {
		Role string `json:"role"`
	}
	if response, _ := d.browser.do(t, http.MethodGet, platformURL("/v1/me"), nil, ""); response.StatusCode == http.StatusOK {
		t.Fatalf("GET /v1/me answered 200 before anyone signed in, want a refusal")
	}
	d.browser.signIn(t, adminSubject)
	d.browser.getJSON(t, "/v1/me", &before)
	if before.Role != "admin" {
		t.Fatalf("the bootstrap admin %s signed in with the role %q, want admin: the chart's bootstrapAdmin.subject names them", adminSubject, before.Role)
	}

	slug := fmt.Sprintf("e2e-%d", time.Now().UnixNano())
	created, content := d.browser.do(t, http.MethodPost, platformURL("/v1/projects"),
		[]byte(fmt.Sprintf(`{"repository":"https://github.com/example/%s","name":"%s","slug":"%s","defaultBranch":"main"}`, slug, slug, slug)), "application/json")
	if created.StatusCode != http.StatusCreated && created.StatusCode != http.StatusOK {
		t.Fatalf("adding the project %s answered %d: %s", slug, created.StatusCode, content)
	}

	result, err := os.ReadFile(filepath.Join("..", "..", "internal", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	uploaded, content := d.browser.do(t, http.MethodPost, platformURL("/v1/projects/"+slug+"/runs"), result, "application/json")
	if uploaded.StatusCode != http.StatusCreated {
		t.Fatalf("the upload answered %d, want 201: %s", uploaded.StatusCode, content)
	}
	if !strings.Contains(string(content), `"status":"read"`) {
		t.Errorf("the upload's outcome is %s, want the result read, not stored unread", content)
	}

	var queue struct {
		Total int64 `json:"total"`
		Rows  []struct {
			Fingerprint string `json:"fingerprint"`
		} `json:"rows"`
	}
	d.browser.getJSON(t, "/v1/projects/"+slug+"/findings", &queue)
	if len(queue.Rows) == 0 || queue.Total == 0 {
		t.Errorf("the project's findings are %d rows of %d after an upload of a result with one kept finding, want it read back", len(queue.Rows), queue.Total)
	}
}

func TestTheHTTPRouteAndTheBackendTLSPolicyNameTheirTargets(t *testing.T) {
	requireKind(t)

	var svc struct {
		Spec struct {
			Ports []struct {
				Name string `json:"name"`
				Port int    `json:"port"`
			} `json:"ports"`
		} `json:"spec"`
	}
	kubectlJSON(t, &svc, "get", "service", service, "--namespace", namespace)
	httpPort := 0
	for _, port := range svc.Spec.Ports {
		if port.Name == "http" {
			httpPort = port.Port
		}
	}
	if httpPort == 0 {
		t.Fatalf("the Service %s has no port named http: %+v", service, svc.Spec.Ports)
	}

	var route struct {
		Spec struct {
			ParentRefs []struct {
				Name string `json:"name"`
			} `json:"parentRefs"`
			Hostnames []string `json:"hostnames"`
			Rules     []struct {
				BackendRefs []struct {
					Name string `json:"name"`
					Port int    `json:"port"`
				} `json:"backendRefs"`
			} `json:"rules"`
		} `json:"spec"`
	}
	kubectlJSON(t, &route, "get", "httproute.gateway.networking.k8s.io", service, "--namespace", namespace)
	if len(route.Spec.ParentRefs) != 1 || route.Spec.ParentRefs[0].Name != "e2e" {
		t.Errorf("the route's parents are %+v, want the one Gateway named e2e", route.Spec.ParentRefs)
	}
	if len(route.Spec.Hostnames) != 1 || route.Spec.Hostnames[0] != publicHost {
		t.Errorf("the route's hostnames are %v, want the public URL's host %s", route.Spec.Hostnames, publicHost)
	}
	if len(route.Spec.Rules) != 1 || len(route.Spec.Rules[0].BackendRefs) != 1 {
		t.Fatalf("the route's rules are %+v, want one rule with one backend", route.Spec.Rules)
	}
	if backend := route.Spec.Rules[0].BackendRefs[0]; backend.Name != service || backend.Port != httpPort {
		t.Errorf("the route's backend is %s port %d, want the Service %s and its http port %d", backend.Name, backend.Port, service, httpPort)
	}

	var policy struct {
		Spec struct {
			TargetRefs []struct {
				Kind        string `json:"kind"`
				Name        string `json:"name"`
				SectionName string `json:"sectionName"`
			} `json:"targetRefs"`
			Validation struct {
				Hostname          string `json:"hostname"`
				CACertificateRefs []struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
				} `json:"caCertificateRefs"`
			} `json:"validation"`
		} `json:"spec"`
	}
	kubectlJSON(t, &policy, "get", "backendtlspolicy.gateway.networking.k8s.io", service, "--namespace", namespace)
	if len(policy.Spec.TargetRefs) != 1 || policy.Spec.TargetRefs[0].Kind != "Service" ||
		policy.Spec.TargetRefs[0].Name != service || policy.Spec.TargetRefs[0].SectionName != "http" {
		t.Errorf("the policy's targets are %+v, want the Service %s and its http port", policy.Spec.TargetRefs, service)
	}
	if policy.Spec.Validation.Hostname != serviceHost() {
		t.Errorf("the policy checks the pod's certificate for %q, want %q", policy.Spec.Validation.Hostname, serviceHost())
	}
	if refs := policy.Spec.Validation.CACertificateRefs; len(refs) != 1 || refs[0].Kind != "ConfigMap" || refs[0].Name != caConfigMap {
		t.Errorf("the policy trusts %+v, want the ConfigMap %s of the throwaway CA", refs, caConfigMap)
	}
}

// choicesLine is the admin page's line of a name, as the platform answers it.
func choicesLine(t *testing.T, d deployment, name string) string {
	t.Helper()
	var choices struct {
		Lines []string `json:"lines"`
	}
	d.browser.getJSON(t, "/v1/admin/choices", &choices)
	for _, line := range choices.Lines {
		if strings.HasPrefix(line, name+": ") {
			return line
		}
	}
	t.Fatalf("the choices have no %s line: %v", name, choices.Lines)
	return ""
}

func TestThePlatformConnectsAsTheAppRoleOverVerifiedTLS(t *testing.T) {
	d := signedInAdmin(t)

	line := choicesLine(t, d, "database")

	if !strings.Contains(line, "connects as quorum_platform_app, which owns none of them and has no BYPASSRLS") {
		t.Errorf("the database line is %q, want the platform connected as quorum_platform_app, which owns no table", line)
	}
	if !strings.HasSuffix(line, "TLS verified") {
		t.Errorf("the database line is %q, want it to end with TLS verified", line)
	}
}

func TestTheAppPortServesTLSFromTheThrowawayCA(t *testing.T) {
	requireKind(t)
	podsReady(t)
	pool := authority(t)
	port := forward(t, "svc/"+service, appPort)
	address := fmt.Sprintf("127.0.0.1:%d", port)

	handshake := func(roots *x509.CertPool, name string) (*tls.ConnectionState, error) {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		conn, err := (&tls.Dialer{Config: &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		defer conn.Close()
		state := conn.(*tls.Conn).ConnectionState()
		return &state, nil
	}

	state, err := handshake(pool, serviceHost())
	if err != nil {
		t.Fatalf("the handshake with the Service's name %s against the throwaway CA failed: %v", serviceHost(), err)
	}
	if got := state.PeerCertificates[0].DNSNames; len(got) == 0 || got[0] != serviceHost() {
		t.Errorf("the pod's certificate is for %v, want %s first", got, serviceHost())
	}

	if _, err := handshake(pool, "other.example.com"); err == nil {
		t.Errorf("the handshake with another server name succeeded: the client checks no name, so this test proves nothing about the certificate's")
	}
	if _, err := handshake(x509.NewCertPool(), serviceHost()); err == nil {
		t.Errorf("the handshake with no root succeeded: the client checks no chain, so this test proves nothing about the throwaway CA")
	}

	plain, err := (&http.Client{Timeout: 15 * time.Second}).Get("http://" + address + "/")
	if err == nil {
		defer plain.Body.Close()
		body, _ := io.ReadAll(plain.Body)
		if plain.StatusCode < 400 {
			t.Errorf("a plain HTTP request to the app port answered %d, want it refused: %s", plain.StatusCode, body)
		}
	}
}

func TestTheTransportLineReadsTLSToThePod(t *testing.T) {
	d := signedInAdmin(t)

	line := choicesLine(t, d, "transport")

	want := regexp.MustCompile(`^transport: TLS to the pod, certificate for ` + regexp.QuoteMeta(serviceHost()) + `, expires \d{4}-\d{2}-\d{2}$`)
	if !want.MatchString(line) {
		t.Errorf("the transport line is %q, want TLS to the pod, certificate for %s, expires <date>", line, serviceHost())
	}
}

// probe is a pod that connects to an address once and ends: it succeeds when the connection is made
// and fails when it times out. The same image and command in every pod, so that a pod that
// reaches a port and one that does not differ by the network policy alone.
type probe struct {
	namespace, name, target string
	labels                  string
}

// The image is the one ci/kind/versions.env pins; `make e2e-kind-test` hands it over.
func probeImage(t *testing.T) string {
	t.Helper()
	image := os.Getenv("E2E_PROBE_IMAGE")
	if image == "" {
		t.Fatal("E2E_PROBE_IMAGE is not set: run `make e2e-kind-test`, which reads it from ci/kind/versions.env")
	}
	return image
}

func (p probe) manifest(image string) string {
	labels := ""
	if p.labels != "" {
		labels = "\n    " + p.labels
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata:
  name: %s
  namespace: %s
  labels:
    e2e: probe%s
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  securityContext:
    runAsNonRoot: true
    runAsUser: 65532
    runAsGroup: 65532
    seccompProfile:
      type: RuntimeDefault
  containers:
  - name: probe
    image: %s
    imagePullPolicy: IfNotPresent
    args: ["connect", "%s", "--timeout=5s"]
    securityContext:
      allowPrivilegeEscalation: false
      readOnlyRootFilesystem: true
      capabilities:
        drop: ["ALL"]
    resources:
      requests: {cpu: 10m, memory: 16Mi}
      limits: {cpu: 100m, memory: 64Mi}
`, p.name, p.namespace, labels, image, p.target)
}

// run starts the pod and waits for it to end, and says whether it reached its target, and what it logged.
func (p probe) run(t *testing.T, image string) (reached bool, logs string) {
	t.Helper()
	if _, err := kubectlOutput(t.Context(), p.manifest(image), "apply", "--filename", "-"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = kubectlOutput(context.Background(), "", "delete", "pod", p.name, "--namespace", p.namespace, "--ignore-not-found", "--wait=false")
	})
	deadline := time.Now().Add(3 * time.Minute)
	for {
		phase, err := kubectlOutput(t.Context(), "", "get", "pod", p.name, "--namespace", p.namespace, "--output", "jsonpath={.status.phase}")
		if err != nil {
			t.Fatal(err)
		}
		if phase == "Succeeded" || phase == "Failed" {
			logs, _ := kubectlOutput(t.Context(), "", "logs", p.name, "--namespace", p.namespace)
			return phase == "Succeeded", strings.TrimSpace(logs)
		}
		if time.Now().After(deadline) {
			t.Fatalf("the probe pod %s/%s is still %s after 3 minutes", p.namespace, p.name, phase)
		}
		time.Sleep(2 * time.Second)
	}
}

func TestTheNetworkPolicyRefusesAPodOutsideItsPeers(t *testing.T) {
	requireKind(t)
	podsReady(t)
	image := probeImage(t)

	const outsiders = namespace + "-outsiders"
	if _, err := kubectlOutput(t.Context(), "", "create", "namespace", outsiders); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = kubectlOutput(context.Background(), "", "delete", "namespace", outsiders, "--ignore-not-found", "--wait=false")
	})

	app := fmt.Sprintf("%s.%s.svc.cluster.local:%d", service, namespace, appPort)
	issuer := fmt.Sprintf("%s.%s.svc.cluster.local:%d", providerService, namespace, providerPort)
	cases := []struct {
		name      string
		probe     probe
		reaches   bool
		explained string
	}{
		{
			// The control: the policy's own peer, a pod the chart's ingressFrom names, reaches the app's port.
			name:      "a pod the policy admits reaches the app's port",
			probe:     probe{namespace: namespace, name: "probe-peer", target: app, labels: "app.kubernetes.io/name: e2e-gateway"},
			reaches:   true,
			explained: "the policy's peer is refused too: the policy shuts out what it names",
		},
		{
			name:      "a pod of another namespace times out on the app's port",
			probe:     probe{namespace: outsiders, name: "probe-outsider", target: app},
			reaches:   false,
			explained: "a pod outside the policy's peers reached the app's port: the policy does not bind, or this cluster does not enforce one",
		},
		{
			// The control of the refusal: the same pod reaches a port of the namespace that no policy of the chart selects, so
			// its timeout above is the policy's and not a broken name or route between the namespaces.
			name:      "a pod of another namespace reaches a port no policy selects",
			probe:     probe{namespace: outsiders, name: "probe-outsider-control", target: issuer},
			reaches:   true,
			explained: "the pod of another namespace reaches nothing: its name or route is broken, which makes its timeout on the app's port no proof",
		},
	}
	results := make([]struct {
		reached bool
		logs    string
	}, len(cases))
	t.Run("probes", func(t *testing.T) {
		for i, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				reached, logs := tc.probe.run(t, image)
				results[i].reached, results[i].logs = reached, logs
			})
		}
	})
	for i, tc := range cases {
		if results[i].reached != tc.reaches {
			t.Errorf("%s: it reached its target: %v, want %v (%s); the probe logged %q", tc.name, results[i].reached, tc.reaches, tc.explained, results[i].logs)
		}
	}
}
