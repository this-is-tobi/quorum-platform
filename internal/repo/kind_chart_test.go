//go:build chart

package repo

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// The values the kind test installs the chart with (ci/kind/values.yaml) are rendered here, beside the
// files they name, so that a rename in one that the others miss fails without a cluster: a chart that
// renders is not a chart that deploys, but one that renders wrong never reaches the cluster. `make chart-test`
// runs them with the chart's other tests.

const kindNamespace = "quorum-platform-e2e"

// kindRender is the chart rendered with the kind values, as deploy.sh installs it.
func kindRender(t *testing.T) []object {
	t.Helper()
	stdout, stderr, err := helm(t, "template", release, chartDir, "--namespace", kindNamespace, "--values", kindDir+"/values.yaml", "--set", "image.tag=e2e")
	requireDependency(t, stderr)
	if err != nil {
		t.Fatalf("helm template of the chart with %s/values.yaml failed, so deploy.sh's install would too: %v\n%s", kindDir, err, stderr)
	}
	return parse(t, stdout)
}

// at reads a path of keys and indexes (as strings of digits) out of a decoded YAML document, "" when it is not there.
func at(document any, path ...string) any {
	for _, step := range path {
		switch node := document.(type) {
		case map[string]any:
			document = node[step]
		case []any:
			var index int
			if _, err := fmt.Sscanf(step, "%d", &index); err != nil || index >= len(node) {
				return ""
			}
			document = node[index]
		default:
			return ""
		}
	}
	if document == nil {
		return ""
	}
	return document
}

// kindManifest reads one of ci/kind's manifests, by the kind of each object it holds.
func kindManifest(t *testing.T, file string) map[string]map[string]any {
	t.Helper()
	objects := map[string]map[string]any{}
	for _, document := range strings.Split(readFile(t, repoRoot(t), kindDir+"/"+file), "\n---\n") {
		var object map[string]any
		if err := yaml.Unmarshal([]byte(document), &object); err != nil {
			t.Fatalf("%s/%s is no YAML: %v", kindDir, file, err)
		}
		if _, again := objects[fmt.Sprint(object["kind"])]; again {
			t.Fatalf("%s/%s holds two objects of the kind %v: this test reads one of each", kindDir, file, object["kind"])
		}
		objects[fmt.Sprint(object["kind"])] = object
	}
	return objects
}

// kindValues reads ci/kind/values.yaml as the document the chart is given, so that a test names the keys the chart reads.
func kindValues(t *testing.T) map[string]any {
	t.Helper()
	var values map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, repoRoot(t), kindDir+"/values.yaml")), &values); err != nil {
		t.Fatalf("%s/values.yaml is no YAML: %v", kindDir, err)
	}
	return values
}

// providerManifest reads ci/kind/oidc-test-provider.yaml's objects by kind.
func providerManifest(t *testing.T) map[string]map[string]any {
	t.Helper()
	return kindManifest(t, "oidc-test-provider.yaml")
}

// forgeManifest reads ci/kind/ci-test-forge.yaml's objects by kind.
func forgeManifest(t *testing.T) map[string]map[string]any {
	t.Helper()
	return kindManifest(t, "ci-test-forge.yaml")
}

func TestTheKindValuesRenderTheRouteThePolicyAndTheCAOneConfigMapServes(t *testing.T) {
	objects := kindRender(t)

	route := only(t, objects, "HTTPRoute")
	if got := at(route.Spec, "parentRefs", "0", "name"); got != "e2e" {
		t.Errorf("the route's parent is %v, want the Gateway named e2e", got)
	}
	policy := only(t, objects, "BackendTLSPolicy")
	ref := at(policy.Spec, "validation", "caCertificateRefs", "0")
	if at(ref, "kind") != "ConfigMap" || at(ref, "name") != "e2e-ca" {
		t.Errorf("the policy trusts %v, want the ConfigMap e2e-ca, whose key the Gateway API names ca.crt", ref)
	}

	var caKey, caMap string
	d := asDeployment(t, objects)
	for _, v := range d.Spec.Template.Spec.Volumes {
		if v.ConfigMap != nil {
			caMap = v.ConfigMap.Name
		}
	}
	for _, e := range d.Spec.Template.Spec.container(t, "serve").Env {
		if e.Name == "QUORUM_PLATFORM_OIDC_CA_FILE" {
			caKey = e.Value[strings.LastIndex(e.Value, "/")+1:]
		}
	}
	if caMap != "e2e-ca" || caKey != "ca.crt" {
		t.Errorf("the platform reads the issuer's CA from the key %q of the ConfigMap %q, want ca.crt of e2e-ca: one ConfigMap and one key serve the platform and the Gateway", caKey, caMap)
	}
}

func TestTheKindValuesOpenTheEgressToTheProvidersOwnPort(t *testing.T) {
	provider := providerManifest(t)
	service := provider["Service"]
	servicePort := fmt.Sprint(at(service, "spec", "ports", "0", "port"))
	containerPort := fmt.Sprint(at(provider["Deployment"], "spec", "template", "spec", "containers", "0", "ports", "0", "containerPort"))
	if servicePort == containerPort {
		t.Fatalf("the provider's Service and its container both listen on %s: the port egress.oidcPort names is then the one of the issuer's URL, and a sign-in on the cluster proves nothing of it", servicePort)
	}

	policy := only(t, kindRender(t), "NetworkPolicy")

	var found bool
	for _, rule := range policy.Spec["egress"].([]any) {
		if fmt.Sprint(at(rule, "to", "0", "podSelector", "matchLabels", "app.kubernetes.io/name")) != "oidc-test-provider" {
			continue
		}
		found = true
		if got := fmt.Sprint(at(rule, "ports", "0", "port")); got != containerPort {
			t.Errorf("the policy opens the egress to the provider's pods on port %s, want %s, the one they listen on, whatever port the issuer's URL names", got, containerPort)
		}
	}
	if !found {
		t.Errorf("the network policy has no egress rule to the provider's pods: nobody could sign in")
	}
	if labels := at(provider["Deployment"], "spec", "template", "metadata", "labels", "app.kubernetes.io/name"); labels != "oidc-test-provider" {
		t.Errorf("the provider's pods are labelled %v, want app.kubernetes.io/name: oidc-test-provider, which the policy selects", labels)
	}
}

func TestTheKindValuesNameTheIssuerOfTheNamespaceTheScriptMakes(t *testing.T) {
	script := readFile(t, repoRoot(t), deployScript)
	made := regexp.MustCompile(`(?m)^namespace=(\S+)$`).FindStringSubmatch(script)
	if made == nil {
		t.Fatalf("%s no longer names its namespace in a line `namespace=<name>`; if it moved, move this test with it", deployScript)
	}
	values := readFile(t, repoRoot(t), kindDir+"/values.yaml")
	issuer := regexp.MustCompile(`(?m)^\s+issuer: (\S+)$`).FindStringSubmatch(values)
	if issuer == nil {
		t.Fatalf("%s/values.yaml names no issuer", kindDir)
	}
	if port := fmt.Sprint(at(providerManifest(t)["Service"], "spec", "ports", "0", "port")); port != "443" {
		t.Fatalf("the provider's Service listens on %s, want 443, the port of an issuer's URL that names none", port)
	}
	want := "https://oidc-test-provider." + made[1] + ".svc"
	if issuer[1] != want {
		t.Errorf("the issuer is %s, want %s: the provider's Service in the namespace %s the script makes", issuer[1], want, made[1])
	}
	if !strings.Contains(readFile(t, repoRoot(t), kindDir+"/oidc-test-provider.yaml"), "--issuer="+want+"\n") {
		t.Errorf("the provider is not told its issuer is %s: it would name another to the platform", want)
	}
}

// The CI forge is a Deployment of its own and not the sign-in provider under a second path: one process of the
// test provider serves one issuer, and a forge that were the provider's own pod would be admitted by
// egress.oidc's rule already, so that a test of egress.ci would pass with egress.ci empty.
const forgeName = "ci-test-forge"

// selects says whether a NetworkPolicy peer, as the chart renders it, selects the pods of an app by the one label
// the kind manifests give them.
func selects(peer any, app string) bool {
	return fmt.Sprint(at(peer, "podSelector", "matchLabels", "app.kubernetes.io/name")) == app
}

func TestTheKindValuesTrustTheForgeInTheClusterAndNameItsIssuerWhereItListens(t *testing.T) {
	forge := forgeManifest(t)
	port := fmt.Sprint(at(forge["Service"], "spec", "ports", "0", "port"))
	if container := fmt.Sprint(at(forge["Deployment"], "spec", "template", "spec", "containers", "0", "ports", "0", "containerPort")); container != port {
		t.Fatalf("the forge's Service listens on %s and its container on %s: a NetworkPolicy matches the container's port, and the issuer's URL names the Service's", port, container)
	}

	script := readFile(t, repoRoot(t), deployScript)
	made := regexp.MustCompile(`(?m)^namespace=(\S+)$`).FindStringSubmatch(script)
	if made == nil {
		t.Fatalf("%s no longer names its namespace in a line `namespace=<name>`; if it moved, move this test with it", deployScript)
	}
	want := "https://" + forgeName + "." + made[1] + ".svc:" + port

	var env string
	for _, e := range asDeployment(t, kindRender(t)).Spec.Template.Spec.container(t, "serve").Env {
		if e.Name == "QUORUM_PLATFORM_CI_ISSUERS" {
			env = e.Value
		}
	}
	if env != want {
		t.Errorf("the platform trusts the CI issuers %q, want %q alone: the forge's Service in the namespace %s the script makes, at its port; with GitHub's issuer among them the platform would fetch the keys of an address the policy does not open", env, want, made[1])
	}
	if !strings.Contains(readFile(t, repoRoot(t), kindDir+"/ci-test-forge.yaml"), "--issuer="+want) {
		t.Errorf("the forge is not told its issuer is %s: it would name another in its tokens, and the platform would refuse them", want)
	}
}

func TestOnlyTheEgressCIRuleOpensTheForgesPods(t *testing.T) {
	forge := forgeManifest(t)
	containerPort := fmt.Sprint(at(forge["Deployment"], "spec", "template", "spec", "containers", "0", "ports", "0", "containerPort"))
	for name, labels := range map[string]any{
		"the forge's pods":     at(forge["Deployment"], "spec", "template", "metadata", "labels", "app.kubernetes.io/name"),
		"the forge's selector": at(forge["Deployment"], "spec", "selector", "matchLabels", "app.kubernetes.io/name"),
		"its Service's":        at(forge["Service"], "spec", "selector", "app.kubernetes.io/name"),
	} {
		if labels != forgeName {
			t.Errorf("%s are labelled %v, want app.kubernetes.io/name: %s, which only egress.ci selects", name, labels, forgeName)
		}
	}

	// The key the chart renders egress.ci's rule from, read from the values themselves: the forge's pods alone, on the
	// port they listen on.
	values := kindValues(t)
	ci, _ := at(values, "networkPolicy", "egress", "ci", "peers").([]any)
	if len(ci) != 1 || !selects(ci[0], forgeName) {
		t.Fatalf("networkPolicy.egress.ci.peers in %s/values.yaml is %v, want the forge's pods alone: egress.ci is the rule that opens them, and a rule shared with another peer opens that one for the CI issuers' port too", kindDir, ci)
	}
	if got := fmt.Sprint(at(values, "networkPolicy", "egress", "ci", "port")); got != containerPort {
		t.Errorf("networkPolicy.egress.ci.port in %s/values.yaml is %s, want %s, the one the forge's pods listen on and the issuer's URL names", kindDir, got, containerPort)
	}

	policy := only(t, kindRender(t), "NetworkPolicy")
	var opening []any
	for _, rule := range policy.Spec["egress"].([]any) {
		peers, _ := at(rule, "to").([]any)
		for _, peer := range peers {
			if selects(peer, forgeName) {
				opening = append(opening, rule)
			}
		}
	}
	if len(opening) != 1 {
		t.Fatalf("%d egress rules select the forge's pods, want exactly one: the one egress.ci renders, so that a test that reaches the forge proves that rule and none other, with the forge named under no other key (egress.oidc, egress.otel)", len(opening))
	}
	rule := opening[0]
	if got, want := fmt.Sprint(at(rule, "to")), fmt.Sprint(ci); got != want {
		t.Errorf("the rule that opens the forge's pods has the peers %s, want networkPolicy.egress.ci.peers, %s: it is not the rule egress.ci renders", got, want)
	}
	if got := fmt.Sprint(at(rule, "ports", "0", "port")); got != containerPort {
		t.Errorf("the rule opens the forge's pods on port %s, want %s, the one they listen on and the issuer's URL names", got, containerPort)
	}
}
