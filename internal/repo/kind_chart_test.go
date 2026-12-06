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

// providerManifest reads ci/kind/oidc-test-provider.yaml's objects by kind.
func providerManifest(t *testing.T) map[string]map[string]any {
	t.Helper()
	objects := map[string]map[string]any{}
	for _, document := range strings.Split(readFile(t, repoRoot(t), kindDir+"/oidc-test-provider.yaml"), "\n---\n") {
		var object map[string]any
		if err := yaml.Unmarshal([]byte(document), &object); err != nil {
			t.Fatalf("%s/oidc-test-provider.yaml is no YAML: %v", kindDir, err)
		}
		objects[fmt.Sprint(object["kind"])] = object
	}
	return objects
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
	if servicePort != containerPort {
		t.Fatalf("the provider's Service listens on %s and its container on %s: a NetworkPolicy matches the container's port, and the issuer's URL names the Service's", servicePort, containerPort)
	}

	policy := only(t, kindRender(t), "NetworkPolicy")

	var found bool
	for _, rule := range policy.Spec["egress"].([]any) {
		if fmt.Sprint(at(rule, "to", "0", "podSelector", "matchLabels", "app.kubernetes.io/name")) != "oidc-test-provider" {
			continue
		}
		found = true
		if got := fmt.Sprint(at(rule, "ports", "0", "port")); got != containerPort {
			t.Errorf("the policy opens the egress to the provider's pods on port %s, want %s, the one they listen on and the issuer's URL names", got, containerPort)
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
	want := "https://oidc-test-provider." + made[1] + ".svc:" + fmt.Sprint(at(providerManifest(t)["Service"], "spec", "ports", "0", "port"))
	if issuer[1] != want {
		t.Errorf("the issuer is %s, want %s: the provider's Service in the namespace %s the script makes, at its port", issuer[1], want, made[1])
	}
	if !strings.Contains(readFile(t, repoRoot(t), kindDir+"/oidc-test-provider.yaml"), "--issuer="+want) {
		t.Errorf("the provider is not told its issuer is %s: it would name another to the platform", want)
	}
}
