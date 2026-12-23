//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

// What these tests read of the deployment is the pods, the objects the chart renders and the
// platform's own answers, through the forwards and the client of forward.go. The only Secret one
// reads is the CI forge's request token, the credential of a forge that exists in this cluster
// alone and writes tokens for nothing else, which a job of a real CI is given as well: the
// throwaway CA's certificate is a ConfigMap, and the sign-in goes through the test provider.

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
		"app.kubernetes.io/name=" + forgeService:    1,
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
	forge := forward(t, "svc/"+forgeService, forgePort)
	return deployment{pool: pool, app: app, browser: newBrowser(t, pool, app, provider, forge)}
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

// The chart runs two pods, and a Gateway sends each request to either: what one holds, the other must know. Each pod is reached here by
// its own name, since a Service's forward stays with one of them.
func TestBothReplicasServeAndShareASession(t *testing.T) {
	d := deploy(t)
	var pods podList
	kubectlJSON(t, &pods, "get", "pods", "--namespace", namespace, "--selector", "app.kubernetes.io/name="+release, "--field-selector", "status.phase=Running")
	if len(pods.Items) != 2 {
		t.Fatalf("%d pods of the platform run, want 2", len(pods.Items))
	}
	one, two := pods.Items[0].Metadata.Name, pods.Items[1].Metadata.Name
	ports := map[string]int{one: forward(t, "pod/"+one, appPort), two: forward(t, "pod/"+two, appPort)}

	// The sign-in begins on one pod, and the provider sends the person back to the other.
	d.browser.at(t, d.pool, ports[one], ports[two]).signIn(t, adminSubject)
	for name, port := range ports {
		var me struct {
			Role string `json:"role"`
		}
		d.browser.at(t, d.pool, port).getJSON(t, "/v1/me", &me)
		if me.Role != "admin" {
			t.Errorf("the pod %s answers the role %q to the session, want admin", name, me.Role)
		}
	}

	// Acts on both at once: each leaves an entry, and the entries take their places in one chain.
	const acts = 6
	started := time.Now().UnixNano()
	slug := func(pod string, act int) string { return fmt.Sprintf("%s-%d-%d", pod[len(pod)-5:], started, act) }
	outcomes := make(chan string, 2*acts)
	var sent sync.WaitGroup
	for name, port := range ports {
		pod := d.browser.at(t, d.pool, port)
		for act := range acts {
			sent.Go(func() {
				project := fmt.Sprintf(`{"repository":"https://github.com/example/%[1]s","name":"%[1]s","slug":"%[1]s","defaultBranch":"main"}`, slug(name, act))
				request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, platformURL("/v1/projects"), strings.NewReader(project))
				if err != nil {
					outcomes <- err.Error()
					return
				}
				request.Header.Set("X-Quorum-Platform", "1")
				request.Header.Set("Content-Type", "application/json")
				response, err := pod.Do(request)
				if err != nil {
					outcomes <- err.Error()
					return
				}
				defer response.Body.Close()
				if response.StatusCode != http.StatusCreated {
					outcomes <- fmt.Sprintf("adding %s on the pod %s answered %d", slug(name, act), name, response.StatusCode)
				}
			})
		}
	}
	sent.Wait()
	close(outcomes)
	for failure := range outcomes {
		t.Error(failure)
	}
	made := wholeChain(t, d.browser)
	for name := range ports {
		for act := range acts {
			if made[slug(name, act)] != 1 {
				t.Errorf("the trail holds %d entries of the project %s, which the pod %s made, want one", made[slug(name, act)], slug(name, act), name)
			}
		}
	}

	if out, content := d.browser.at(t, d.pool, ports[two]).do(t, http.MethodPost, platformURL("/auth/logout"), nil, ""); out.StatusCode >= 300 {
		t.Fatalf("the sign-out on the pod %s answered %d: %s", two, out.StatusCode, content)
	}
	if me, _ := d.browser.at(t, d.pool, ports[one]).do(t, http.MethodGet, platformURL("/v1/me"), nil, ""); me.StatusCode != http.StatusUnauthorized {
		t.Errorf("the pod %s answers %d to a session that ended on the other, want 401", one, me.StatusCode)
	}
}

// wholeChain reads the audit trail to its first entry and computes every hash again from what the API answers, as a tool of an
// auditor's own does. It returns how many entries say that a project was made, by the project's slug.
func wholeChain(t *testing.T, b *browser) (made map[string]int) {
	t.Helper()
	type subject struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	type entry struct {
		Seq     int64           `json:"seq"`
		At      time.Time       `json:"at"`
		Actor   subject         `json:"actor"`
		Action  string          `json:"action"`
		Object  subject         `json:"object"`
		Project *subject        `json:"project"`
		Detail  json.RawMessage `json:"detail"`
		Hash    string          `json:"hash"`
	}
	var entries []entry
	for cursor, more := "", true; more; {
		var page struct {
			Entries []entry `json:"entries"`
			Next    string  `json:"next"`
		}
		b.getJSON(t, "/v1/audit?cursor="+cursor, &page)
		entries = append(entries, page.Entries...)
		cursor, more = page.Next, page.Next != ""
	}
	slices.Reverse(entries)

	idOf := func(text string) uuid.UUID {
		if text == "" {
			return uuid.Nil
		}
		id, err := uuid.Parse(text)
		if err != nil {
			t.Fatalf("the trail names the id %q: %v", text, err)
		}
		return id
	}
	made = map[string]int{}
	var before audit.Hash
	for i, e := range entries {
		if e.Seq != int64(i+1) {
			t.Fatalf("the entry in the place %d is numbered %d, want one chain from 1 with no gap", i+1, e.Seq)
		}
		detail, err := audit.ReadDetail(e.Detail)
		if err != nil {
			t.Fatalf("the detail of the entry %d is %s: %v", e.Seq, e.Detail, err)
		}
		recorded := audit.Recorded{Seq: e.Seq, At: e.At, Prev: before, Entry: audit.Entry{
			Actor: audit.Actor{Type: e.Actor.Type, ID: idOf(e.Actor.ID)}, Action: audit.Action(e.Action),
			ObjectType: e.Object.Type, ObjectID: e.Object.ID, Detail: detail,
		}}
		if e.Project != nil {
			recorded.Project = idOf(e.Project.ID)
		}
		sum, err := recorded.Sum()
		if err != nil || hex.EncodeToString(sum[:]) != e.Hash {
			t.Fatalf("the entry %d, %s, hashes to %x (%v), and the trail says %s: it does not follow the one before it", e.Seq, e.Action, sum, err, e.Hash)
		}
		before = sum
		if recorded.Action == audit.ProjectCreated {
			slug, _ := detail["slug"].(string)
			made[slug]++
		}
	}
	return made
}

func TestAChangeOfAccessWaitsForASignInOfTheStrengthTheChartNames(t *testing.T) {
	d := signedInAdmin(t)
	team := []byte(fmt.Sprintf(`{"slug":"e2e-%d","name":"Payments"}`, time.Now().UnixNano()))

	refused, content := d.browser.do(t, http.MethodPost, platformURL("/v1/teams"), team, "application/json")
	if refused.StatusCode != http.StatusForbidden || !strings.Contains(string(content), `"auth.step-up-required"`) {
		t.Fatalf("a team made after an ordinary sign-in answered %d, want 403 auth.step-up-required: %s", refused.StatusCode, content)
	}
	d.browser.confirm(t, adminSubject)
	made, content := d.browser.do(t, http.MethodPost, platformURL("/v1/teams"), team, "application/json")
	if made.StatusCode != http.StatusCreated {
		t.Errorf("the same team answered %d after the admin confirmed it is them, want 201: %s", made.StatusCode, content)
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

// choicesLine is the platform page's line of a name, as the platform answers it.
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
	// labels are the pod's own, one `key: value` to a line.
	labels string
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
		labels = "\n    " + strings.ReplaceAll(p.labels, "\n", "\n    ")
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
	cases := []probeCase{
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
	runProbes(t, image, cases)
}

// probeCase is one probe, and whether its pod reaches its target, with what it means when it does not
// do as the case says.
type probeCase struct {
	name      string
	probe     probe
	reaches   bool
	explained string
}

// runProbes runs the cases at once and judges each: a pod that reaches what it should not, or fails to reach what it
// should, is the failure, with what its probe logged.
func runProbes(t *testing.T, image string, cases []probeCase) {
	t.Helper()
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

// forgeClaims is what the CI forge's tokens claim, as ci/kind/ci-test-forge.yaml writes them: the job of a repository
// the test's project binds. Each token the forge writes is a new one, with a jti of its own.
type forgeClaims struct {
	Repository, Owner, Workflow, Ref, SHA, Event string
	RepositoryID, OwnerID, RunID, RunAttempt     int64
}

// forgeJob is a project that trusts the forge's job and what a submission as that job takes: the job's environment,
// which the runner reads, and the client it sends through.
type forgeJob struct {
	d            deployment
	slug         string
	claims       forgeClaims
	requestToken string
	exchanges    *statuses
}

// statuses notes the status each request of a method and a path was answered with.
type statuses struct {
	next http.RoundTripper
	mu   sync.Mutex
	seen map[string][]int
}

func (s *statuses) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := s.next.RoundTrip(request)
	if err == nil {
		s.mu.Lock()
		key := request.Method + " " + request.URL.Path
		s.seen[key] = append(s.seen[key], response.StatusCode)
		s.mu.Unlock()
	}
	return response, err
}

func (s *statuses) of(method, path string) []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]int(nil), s.seen[method+" "+path]...)
}

// newForgeJob adds a project and the trust binding that accepts the forge's claims, as an admin does through the API.
func newForgeJob(t *testing.T, d deployment) forgeJob {
	t.Helper()
	var configMap struct {
		Data map[string]string `json:"data"`
	}
	kubectlJSON(t, &configMap, "get", "configmap", forgeService+"-claims", "--namespace", namespace)
	var claims forgeClaims
	if err := json.Unmarshal([]byte(configMap.Data["claims.json"]), &claims); err != nil || claims.RepositoryID == 0 {
		t.Fatalf("the ConfigMap %s-claims holds no claims.json of a job: %v", forgeService, err)
	}
	// The request token is the one Secret a test reads: the credential a job of a real CI is given as well.
	encoded := kubectl(t, "get", "secret", forgeService, "--namespace", namespace, "--output", "jsonpath={.data.request-token}")
	token, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil || len(token) == 0 {
		t.Fatalf("the Secret %s holds no request-token", forgeService)
	}

	slug := fmt.Sprintf("ci-%d", time.Now().UnixNano())
	created, content := d.browser.do(t, http.MethodPost, platformURL("/v1/projects"),
		[]byte(fmt.Sprintf(`{"repository":"https://github.com/example/%s","name":"%s","slug":"%s","defaultBranch":"main"}`, slug, slug, slug)), "application/json")
	if created.StatusCode != http.StatusCreated && created.StatusCode != http.StatusOK {
		t.Fatalf("adding the project %s answered %d: %s", slug, created.StatusCode, content)
	}
	binding, err := json.Marshal(map[string]any{
		"issuer": forgeIssuer(), "repository": claims.Repository, "repositoryId": claims.RepositoryID,
		"ownerId": claims.OwnerID, "workflow": claims.Workflow, "events": []string{claims.Event},
	})
	if err != nil {
		t.Fatal(err)
	}
	d.browser.confirm(t, adminSubject)
	if bound, content := d.browser.do(t, http.MethodPut, platformURL("/v1/projects/"+slug+"/trust-bindings/ci"), binding, "application/json"); bound.StatusCode != http.StatusCreated {
		t.Fatalf("the admin's binding of the forge's job to %s answered %d, want 201: %s", slug, bound.StatusCode, content)
	}
	return forgeJob{d: d, slug: slug, claims: claims, requestToken: string(token), exchanges: &statuses{next: d.browser.Transport, seen: map[string][]int{}}}
}

// submit runs quorum-runner as the forge's job would, in this process: its requests go through the forwards, the
// public URL being the platform's and the CI forge's address the one the job was given. What the host could not do,
// resolve the platform's name and trust the throwaway CA, the client does.
func (j forgeJob) submit(t *testing.T, result string) (code int, stdout, stderr string) {
	t.Helper()
	env := map[string]string{
		"ACTIONS_ID_TOKEN_REQUEST_URL":   forgeIssuer() + "/actions/token",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": j.requestToken,
	}
	var out, errOut bytes.Buffer
	code = runner.Main(t.Context(), []string{"submit", "--url", "https://" + publicHost, "--project", j.slug, "--timeout", "90s", result},
		func(key string) (string, bool) { value, found := env[key]; return value, found }, &out, &errOut,
		runner.Deps{Client: &http.Client{Transport: j.exchanges}})
	if strings.Contains(out.String()+errOut.String(), j.requestToken) {
		t.Errorf("the runner printed the job's request token")
	}
	return code, out.String(), errOut.String()
}

const minimalResult = "../../internal/ingest/testdata/results/minimal.json"

func TestACIResultArrivesThroughTheExchange(t *testing.T) {
	job := newForgeJob(t, signedInAdmin(t))

	code, stdout, stderr := job.submit(t, minimalResult)
	if code != runner.ExitDone {
		t.Fatalf("quorum-runner exited %d, want 0: it said %q on stdout and %q on stderr", code, stdout, stderr)
	}
	if want := fmt.Sprintf("submitted run #1 of %s: ", job.slug); !strings.HasPrefix(stdout, want) {
		t.Errorf("the runner said %q, want a line that begins %q", stdout, want)
	}
	if got := job.exchanges.of(http.MethodPost, "/v1/token"); len(got) != 1 || got[0] != http.StatusOK {
		t.Errorf("the exchange was answered %v, want one 200: the platform fetched the forge's keys to check the token", got)
	}

	var run struct {
		Provenance string `json:"provenance"`
		Claims     struct {
			Forge, Host, Repository, Workflow, Ref, Event, Commit string
			RepositoryID                                          int64 `json:"repositoryId"`
			RunID                                                 int64 `json:"runId"`
			RunAttempt                                            int64 `json:"runAttempt"`
		} `json:"claims"`
	}
	job.d.browser.getJSON(t, "/v1/projects/"+job.slug+"/runs/1", &run)
	if run.Provenance != "ci" {
		t.Errorf("the run's provenance is %q, want ci", run.Provenance)
	}
	claims := run.Claims
	want := job.claims
	if claims.Forge != "github" || claims.Host != forgeHost()+fmt.Sprintf(":%d", forgePort) || claims.Repository != want.Repository ||
		claims.RepositoryID != want.RepositoryID || claims.Workflow != want.Workflow || claims.Ref != want.Ref ||
		claims.Event != want.Event || claims.Commit != want.SHA || claims.RunID != want.RunID || claims.RunAttempt != want.RunAttempt {
		t.Errorf("the run's claims are %+v, want the forge's job %+v on the forge's own host", claims, want)
	}
}

func TestASecondSubmissionOfTheSameResultIsTheSameRun(t *testing.T) {
	job := newForgeJob(t, signedInAdmin(t))

	if code, stdout, stderr := job.submit(t, minimalResult); code != runner.ExitDone {
		t.Fatalf("the first submission exited %d, want 0: %q, %q", code, stdout, stderr)
	}
	code, stdout, stderr := job.submit(t, minimalResult)
	if code != runner.ExitDone {
		t.Fatalf("the second submission exited %d, want 0: it said %q on stdout and %q on stderr", code, stdout, stderr)
	}
	if want := fmt.Sprintf("already submitted: run #1 of %s holds these exact bytes\n", job.slug); !strings.HasPrefix(stdout, want) {
		t.Errorf("the second submission said %q, want a line that begins %q", stdout, want)
	}
	if got := job.exchanges.of(http.MethodPost, "/v1/token"); len(got) != 2 || got[0] != http.StatusOK || got[1] != http.StatusOK {
		t.Errorf("the two exchanges were answered %v, want two 200s: the second used a CI token of its own, as the platform takes each once", got)
	}

	var runs struct {
		Rows []struct {
			Number int `json:"number"`
		} `json:"rows"`
	}
	job.d.browser.getJSON(t, "/v1/projects/"+job.slug+"/runs", &runs)
	if len(runs.Rows) != 1 {
		t.Errorf("the project holds %d runs after the same result was submitted twice, want 1", len(runs.Rows))
	}
}

// agnhostPod is a restricted pod of the probe image that stays up: the outsider serves a port that no rule of the
// chart's network policy names, and the pod that stands for the platform sits idle and is run commands in. readiness
// is the container's probe, as YAML.
func agnhostPod(image, name, labels string, args, readiness string) string {
	if labels != "" {
		labels = "\n    " + strings.ReplaceAll(labels, "\n", "\n    ")
	}
	return fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata:
  name: %s
  namespace: %s
  labels:
    e2e: probe%s
spec:
  automountServiceAccountToken: false
  securityContext:
    runAsNonRoot: true
    runAsUser: 65532
    runAsGroup: 65532
    seccompProfile:
      type: RuntimeDefault
  containers:
  - name: agnhost
    image: %s
    imagePullPolicy: IfNotPresent
    args: %s
    readinessProbe:
%s
    securityContext:
      allowPrivilegeEscalation: false
      readOnlyRootFilesystem: true
      capabilities:
        drop: ["ALL"]
    resources:
      requests: {cpu: 10m, memory: 16Mi}
      limits: {cpu: 100m, memory: 64Mi}
`, name, namespace, labels, image, args, readiness)
}

// connects tries one connection from a pod that is running and says whether it was made, and what the probe said when it
// was not: TIMEOUT for a packet that was dropped, REFUSED for one that arrived.
func connects(t *testing.T, pod, target string) (reached bool, said string) {
	t.Helper()
	out, err := kubectlOutput(t.Context(), "", "exec", pod, "--namespace", namespace, "--", "/agnhost", "connect", target, "--timeout=3s")
	if err != nil {
		return false, err.Error()
	}
	return true, out
}

// startPod applies a pod, deletes it when the test ends and waits for it to run.
func startPod(t *testing.T, name, manifest string) {
	t.Helper()
	if _, err := kubectlOutput(t.Context(), manifest, "apply", "--filename", "-"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = kubectlOutput(context.Background(), "", "delete", "pod", name, "--namespace", namespace, "--ignore-not-found", "--wait=true", "--timeout=60s")
	})
	kubectl(t, "wait", "--for=jsonpath={.status.phase}=Running", "pod/"+name, "--namespace", namespace, "--timeout=120s")
}

func TestThePlatformReachesTheCIIssuerOnlyThroughItsEgress(t *testing.T) {
	d := signedInAdmin(t)
	image := probeImage(t)

	var policy struct {
		Spec struct {
			PodSelector struct {
				MatchLabels map[string]string `json:"matchLabels"`
			} `json:"podSelector"`
			Egress []struct {
				To []struct {
					PodSelector struct {
						MatchLabels map[string]string `json:"matchLabels"`
					} `json:"podSelector"`
				} `json:"to"`
				Ports []struct {
					Port int `json:"port"`
				} `json:"ports"`
			} `json:"egress"`
		} `json:"spec"`
	}
	kubectlJSON(t, &policy, "get", "networkpolicy", release, "--namespace", namespace)
	var opening []int
	for _, rule := range policy.Spec.Egress {
		for _, peer := range rule.To {
			if peer.PodSelector.MatchLabels["app.kubernetes.io/name"] == forgeService {
				for _, port := range rule.Ports {
					opening = append(opening, port.Port)
				}
			}
		}
	}
	if len(opening) != 1 || opening[0] != forgePort {
		t.Fatalf("the network policy opens the forge's pods on ports %v, want %d by one rule alone, which is egress.ci's: the sign-in provider's rule must not be what lets the exchange through", opening, forgePort)
	}

	// The exchange still answers 200 with the rule in place. The verifier keeps an issuer's discovery document and keys
	// for 24 hours, so after an earlier test of the run has exchanged, this answer may come from that cache and proves
	// nothing of the rule: what proves it is the policy read above, the probes below, and the first exchange of the run,
	// which fetches the forge's keys and fails on its own without the rule. Run alone, this is that first exchange.
	job := newForgeJob(t, d)
	if code, stdout, stderr := job.submit(t, minimalResult); code != runner.ExitDone {
		t.Fatalf("the submission exited %d, want 0: %q, %q", code, stdout, stderr)
	}
	if got := job.exchanges.of(http.MethodPost, "/v1/token"); len(got) != 1 || got[0] != http.StatusOK {
		t.Fatalf("the exchange was answered %v, want one 200", got)
	}

	// The rule opens the forge's port and nothing else. A pod that carries the labels the policy selects is bound by it as
	// the platform's own pods are, and a distroless pod cannot be asked to try a connection itself.
	var selected []string
	for key, value := range policy.Spec.PodSelector.MatchLabels {
		selected = append(selected, key+": "+value)
	}
	startPod(t, "egress-outsider", agnhostPod(image, "egress-outsider", "", `["netexec", "--http-port=8080", "--udp-port=-1"]`,
		"      tcpSocket:\n        port: 8080\n      periodSeconds: 2"))
	// Its readiness never passes, so that no Service of the platform's labels sends it a request while it runs.
	startPod(t, "egress-platform", agnhostPod(image, "egress-platform", strings.Join(selected, "\n"), `["pause"]`,
		"      exec:\n        command: [\"/agnhost\", \"fails\"]"))
	outsider := strings.TrimSpace(kubectl(t, "get", "pod", "egress-outsider", "--namespace", namespace, "--output", "jsonpath={.status.podIP}")) + ":8080"

	// The engine of a cluster's network policies learns of a pod after it runs, so a connection made at once is made before
	// the policy binds it: the pod is asked until the outsider times out, and the policy is held not to bind at all when
	// it never does.
	var said string
	bound := false
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline) && !bound; {
		var reached bool
		if reached, said = connects(t, "egress-platform", outsider); !reached && strings.Contains(said, "TIMEOUT") {
			bound = true
		} else {
			time.Sleep(2 * time.Second)
		}
	}
	if !bound {
		t.Fatalf("a pod that carries the platform's labels still reaches a pod no rule of the policy names after 90 seconds (%s): the policy does not bind its egress, or egress.ci opened more than the forge's pods", said)
	}
	forgeAddress := fmt.Sprintf("%s.%s.svc.cluster.local:%d", forgeService, namespace, forgePort)
	if reached, said := connects(t, "egress-platform", forgeAddress); !reached {
		t.Errorf("a pod that carries the platform's labels cannot reach the forge's port, though the policy is bound to it (%s): egress.ci's rule does not open it", said)
	}
	if reached, said := connects(t, "egress-platform", outsider); reached || !strings.Contains(said, "TIMEOUT") {
		t.Errorf("a pod that carries the platform's labels reached a pod outside its peers, or did not time out (%s): egress.ci opened more than the forge's pods", said)
	}
	// The control of the refusal: a pod the policy does not select reaches the same pod, so the timeouts above are the
	// policy's and not a pod that does not answer.
	runProbes(t, image, []probeCase{{
		name:      "a pod the policy does not select reaches that pod",
		probe:     probe{namespace: namespace, name: "probe-other-outsider", target: outsider},
		reaches:   true,
		explained: "the outsider pod answers nobody, which makes the timeouts of the pod the policy selects no proof",
	}})
}
