//go:build chart

package repo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

// These tests render the chart with `helm template` and read what it renders, never the
// templates: a template can say anything, and the pod that results is what is hardened or not.
// `make chart-test` runs them, with the helm on the PATH and the chart's dependency built
// (`make chart-deps`); with either missing they fail naming the fix, and never skip.

const (
	chartDir  = "charts/quorum-platform"
	release   = "quorum-platform"
	namespace = "quorum-test"

	// The CloudNativePG cluster the chart names after its release, and what the operator makes of it.
	cluster          = release + "-cnpg"
	clusterAppSecret = cluster + "-app"
	clusterCASecret  = cluster + "-ca"
)

// A rendered object, as much of it as these tests read.
type object struct {
	APIVersion string         `yaml:"apiVersion"`
	Kind       string         `yaml:"kind"`
	Metadata   metadata       `yaml:"metadata"`
	Spec       map[string]any `yaml:"spec"`
}

type metadata struct {
	Name        string            `yaml:"name"`
	Namespace   string            `yaml:"namespace"`
	Labels      map[string]string `yaml:"labels"`
	Annotations map[string]string `yaml:"annotations"`
}

type deployment struct {
	Metadata metadata `yaml:"metadata"`
	Spec     struct {
		Replicas int `yaml:"replicas"`
		Selector struct {
			MatchLabels map[string]string `yaml:"matchLabels"`
		} `yaml:"selector"`
		Template struct {
			Metadata metadata `yaml:"metadata"`
			Spec     podSpec  `yaml:"spec"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

type podSpec struct {
	ServiceAccountName           string          `yaml:"serviceAccountName"`
	AutomountServiceAccountToken *bool           `yaml:"automountServiceAccountToken"`
	SecurityContext              securityContext `yaml:"securityContext"`
	InitContainers               []container     `yaml:"initContainers"`
	Containers                   []container     `yaml:"containers"`
	Volumes                      []volume        `yaml:"volumes"`
}

type securityContext struct {
	RunAsNonRoot             *bool          `yaml:"runAsNonRoot"`
	RunAsUser                *int           `yaml:"runAsUser"`
	RunAsGroup               *int           `yaml:"runAsGroup"`
	FSGroup                  *int           `yaml:"fsGroup"`
	AllowPrivilegeEscalation *bool          `yaml:"allowPrivilegeEscalation"`
	ReadOnlyRootFilesystem   *bool          `yaml:"readOnlyRootFilesystem"`
	SeccompProfile           seccompProfile `yaml:"seccompProfile"`
	Capabilities             struct {
		Drop []string `yaml:"drop"`
		Add  []string `yaml:"add"`
	} `yaml:"capabilities"`
}

type seccompProfile struct {
	Type string `yaml:"type"`
}

type container struct {
	Name            string          `yaml:"name"`
	Image           string          `yaml:"image"`
	Args            []string        `yaml:"args"`
	Env             []envVar        `yaml:"env"`
	EnvFrom         []any           `yaml:"envFrom"`
	Ports           []containerPort `yaml:"ports"`
	VolumeMounts    []volumeMount   `yaml:"volumeMounts"`
	SecurityContext securityContext `yaml:"securityContext"`
	Resources       map[string]any  `yaml:"resources"`
	LivenessProbe   *probe          `yaml:"livenessProbe"`
	ReadinessProbe  *probe          `yaml:"readinessProbe"`
	StartupProbe    *probe          `yaml:"startupProbe"`
}

type envVar struct {
	Name      string         `yaml:"name"`
	Value     string         `yaml:"value"`
	ValueFrom map[string]any `yaml:"valueFrom"`
}

type containerPort struct {
	Name          string `yaml:"name"`
	ContainerPort int    `yaml:"containerPort"`
}

type volumeMount struct {
	Name      string `yaml:"name"`
	MountPath string `yaml:"mountPath"`
	ReadOnly  bool   `yaml:"readOnly"`
}

type volume struct {
	Name   string `yaml:"name"`
	Secret *struct {
		SecretName  string `yaml:"secretName"`
		DefaultMode int    `yaml:"defaultMode"`
		Items       []struct {
			Key  string `yaml:"key"`
			Path string `yaml:"path"`
		} `yaml:"items"`
	} `yaml:"secret"`
	ConfigMap *struct {
		Name string `yaml:"name"`
	} `yaml:"configMap"`
}

type probe struct {
	HTTPGet struct {
		Path   string `yaml:"path"`
		Port   any    `yaml:"port"`
		Scheme string `yaml:"scheme"`
	} `yaml:"httpGet"`
	FailureThreshold int `yaml:"failureThreshold"`
}

func (c container) env(name string) (string, bool) {
	for _, e := range c.Env {
		if e.Name == name {
			return e.Value, true
		}
	}
	return "", false
}

// effective is the security context a container runs under: its own setting where it makes
// one, and the pod's where it does not, which is how Kubernetes reads the two.
func (c container) effective(pod securityContext) securityContext {
	got := c.SecurityContext
	if got.RunAsNonRoot == nil {
		got.RunAsNonRoot = pod.RunAsNonRoot
	}
	if got.RunAsUser == nil {
		got.RunAsUser = pod.RunAsUser
	}
	if got.RunAsGroup == nil {
		got.RunAsGroup = pod.RunAsGroup
	}
	if got.SeccompProfile.Type == "" {
		got.SeccompProfile = pod.SeccompProfile
	}
	return got
}

// helm runs the helm on the PATH from the repository's root.
func helm(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	path, lookErr := exec.LookPath("helm")
	if lookErr != nil {
		t.Fatal("helm is not on the PATH: install Helm 4 (https://helm.sh/docs/intro/install/) to run the chart's tests")
	}
	var out, errOut bytes.Buffer
	cmd := exec.CommandContext(t.Context(), path, args...)
	cmd.Dir = repoRoot(t)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

// overlay writes a values file holding text, to layer over the fixture.
func overlay(t *testing.T, text string) string {
	t.Helper()
	// Not t.TempDir(): its name holds the test's, and a comma in a subtest's name would split the path
	// helm reads as a list of files.
	dir, err := os.MkdirTemp("", "chart-values")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "values.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// templateArgs is `helm template` of the chart with the fixture and then each values file, in order.
func templateArgs(t *testing.T, files ...string) []string {
	t.Helper()
	args := []string{"template", release, chartDir, "--namespace", namespace, "--values", filepath.Join(chartDir, "ci", "test-values.yaml")}
	for _, file := range files {
		args = append(args, "--values", file)
	}
	return args
}

func requireDependency(t *testing.T, stderr string) {
	t.Helper()
	if strings.Contains(stderr, "missing in charts/ directory") {
		t.Fatalf("the chart's dependency is not built: run `make chart-deps`, which `make chart-test` does first\n%s", stderr)
	}
}

// render is the chart rendered with the fixture and then each overlay of values given as text.
func render(t *testing.T, overlays ...string) []object {
	t.Helper()
	var files []string
	for _, text := range overlays {
		files = append(files, overlay(t, text))
	}
	stdout, stderr, err := helm(t, templateArgs(t, files...)...)
	requireDependency(t, stderr)
	if err != nil {
		t.Fatalf("helm template failed: %v\n%s", err, stderr)
	}
	return parse(t, stdout)
}

func parse(t *testing.T, rendered string) []object {
	t.Helper()
	var objects []object
	decoder := yaml.NewDecoder(strings.NewReader(rendered))
	for {
		var o object
		err := decoder.Decode(&o)
		if errors.Is(err, io.EOF) {
			return objects
		}
		if err != nil {
			t.Fatalf("helm template wrote what is no YAML: %v", err)
		}
		if o.Kind != "" {
			objects = append(objects, o)
		}
	}
}

// refusal is what helm says of the chart rendered with the fixture and then a values file.
func refusal(t *testing.T, file string) string {
	t.Helper()
	_, stderr, err := helm(t, templateArgs(t, file)...)
	requireDependency(t, stderr)
	if err == nil {
		t.Fatalf("helm template rendered the chart with %s, want it refused", file)
	}
	return stderr
}

func ofKind(objects []object, kind string) []object {
	var found []object
	for _, o := range objects {
		if o.Kind == kind {
			found = append(found, o)
		}
	}
	return found
}

func only(t *testing.T, objects []object, kind string) object {
	t.Helper()
	found := ofKind(objects, kind)
	if len(found) != 1 {
		t.Fatalf("the chart renders %d objects of kind %s, want one", len(found), kind)
	}
	return found[0]
}

// asDeployment reads the one Deployment's pod from what the chart rendered.
func asDeployment(t *testing.T, objects []object) deployment {
	t.Helper()
	found := ofKind(objects, "Deployment")
	if len(found) != 1 {
		t.Fatalf("the chart renders %d Deployments, want one", len(found))
	}
	raw, err := yaml.Marshal(map[string]any{"metadata": found[0].Metadata, "spec": found[0].Spec})
	if err != nil {
		t.Fatal(err)
	}
	var d deployment
	if err := yaml.Unmarshal(raw, &d); err != nil {
		t.Fatalf("the Deployment is no Deployment: %v", err)
	}
	return d
}

func (p podSpec) container(t *testing.T, name string) container {
	t.Helper()
	for _, c := range slices.Concat(p.InitContainers, p.Containers) {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("the pod has no container %s", name)
	return container{}
}

// secretsOf says which Secrets a container mounts and which of their keys, as the file names a
// container sees them under: every Secret volume it mounts, whole (no key) or by its items.
func (p podSpec) secretsOf(c container) map[string][]string {
	mounted := map[string][]string{}
	for _, m := range c.VolumeMounts {
		for _, v := range p.Volumes {
			if v.Name != m.Name || v.Secret == nil {
				continue
			}
			keys := mounted[v.Secret.SecretName]
			for _, item := range v.Secret.Items {
				keys = append(keys, item.Key)
			}
			if len(v.Secret.Items) == 0 {
				keys = append(keys, "")
			}
			mounted[v.Secret.SecretName] = keys
		}
	}
	return mounted
}

func (p podSpec) mountOf(t *testing.T, c container, secret string) volumeMount {
	t.Helper()
	for _, m := range c.VolumeMounts {
		for _, v := range p.Volumes {
			if v.Name == m.Name && v.Secret != nil && v.Secret.SecretName == secret {
				return m
			}
		}
	}
	t.Fatalf("container %s mounts no Secret %s", c.Name, secret)
	return volumeMount{}
}

func TestTheChartRendersHardenedPods(t *testing.T) {
	d := asDeployment(t, render(t, "image:\n  digest: sha256:"+strings.Repeat("ab", 32)+"\n"))
	pod := d.Spec.Template.Spec

	if pod.AutomountServiceAccountToken == nil || *pod.AutomountServiceAccountToken {
		t.Errorf("the pod's automountServiceAccountToken is %v, want false: nothing here calls the API server", pod.AutomountServiceAccountToken)
	}
	if d.Spec.Replicas != 2 {
		t.Errorf("the Deployment has %d replicas, want 2 behind the disruption budget", d.Spec.Replicas)
	}
	containers := slices.Concat(pod.InitContainers, pod.Containers)
	if len(containers) != 2 {
		t.Fatalf("the pod has %d containers, want the init container migrate and the container serve", len(containers))
	}
	for _, c := range containers {
		t.Run(c.Name, func(t *testing.T) {
			sc := c.effective(pod.SecurityContext)
			if sc.RunAsNonRoot == nil || !*sc.RunAsNonRoot {
				t.Error("runAsNonRoot is not true")
			}
			if sc.RunAsUser == nil || *sc.RunAsUser != 65532 || sc.RunAsGroup == nil || *sc.RunAsGroup != 65532 {
				t.Errorf("the container runs as %v:%v, want 65532:65532", sc.RunAsUser, sc.RunAsGroup)
			}
			if sc.ReadOnlyRootFilesystem == nil || !*sc.ReadOnlyRootFilesystem {
				t.Error("readOnlyRootFilesystem is not true")
			}
			if sc.AllowPrivilegeEscalation == nil || *sc.AllowPrivilegeEscalation {
				t.Error("allowPrivilegeEscalation is not false")
			}
			if !slices.Equal(sc.Capabilities.Drop, []string{"ALL"}) || len(sc.Capabilities.Add) != 0 {
				t.Errorf("capabilities drop %v and add %v, want drop [ALL] and no add", sc.Capabilities.Drop, sc.Capabilities.Add)
			}
			if sc.SeccompProfile.Type != "RuntimeDefault" {
				t.Errorf("the seccomp profile is %q, want RuntimeDefault", sc.SeccompProfile.Type)
			}
			if want := "ghcr.io/this-is-tobi/quorum-platform@sha256:" + strings.Repeat("ab", 32); c.Image != want {
				t.Errorf("the image is %q, want %q: a digest wins over the tag", c.Image, want)
			}
		})
	}
	if pod.SecurityContext.FSGroup == nil || *pod.SecurityContext.FSGroup != 65532 {
		t.Errorf("the pod's fsGroup is %v, want 65532, the group a mounted Secret is readable by", pod.SecurityContext.FSGroup)
	}

	t.Run("the memory", func(t *testing.T) {
		serve := pod.container(t, "serve")
		// A field reference can give the container's limit whole and no part of it, which leaves nothing for what Go
		// does not count: the binary reads the limit itself.
		for _, e := range serve.Env {
			if e.Name == "GOMEMLIMIT" {
				t.Errorf("the chart sets GOMEMLIMIT to %+v, want it left to the binary, or to the deployer's extraEnv", e)
			}
		}
		if got := serve.Resources["limits"].(map[string]any)["memory"]; got != "1536Mi" {
			t.Errorf("the serve container's memory limit is %v, want 1536Mi", got)
		}
		if got := pod.container(t, "migrate").Resources["limits"].(map[string]any)["memory"]; got != "256Mi" {
			t.Errorf("the migrate container's memory limit is %v, want 256Mi", got)
		}
	})

	t.Run("the tag is the chart's appVersion when no digest is set", func(t *testing.T) {
		pod := asDeployment(t, render(t, "")).Spec.Template.Spec
		var chart struct {
			AppVersion string `yaml:"appVersion"`
		}
		if err := yaml.Unmarshal([]byte(readFile(t, repoRoot(t), chartDir+"/Chart.yaml")), &chart); err != nil {
			t.Fatal(err)
		}
		if want := "ghcr.io/this-is-tobi/quorum-platform:" + chart.AppVersion; pod.container(t, "serve").Image != want {
			t.Errorf("the image is %q, want %q", pod.container(t, "serve").Image, want)
		}
	})
}

func TestEachContainerMountsOnlyItsOwnSecretsAsFiles(t *testing.T) {
	const (
		appSecret = "quorum-platform-database-app"
		oidc      = "quorum-platform-oidc"
		session   = "quorum-platform-session"
		tlsSecret = "quorum-platform-tls"
	)
	t.Run("with CloudNativePG", func(t *testing.T) {
		pod := asDeployment(t, render(t, "")).Spec.Template.Spec
		// The cluster's CA is a Secret that holds its key too: only the certificate is mounted.
		wantMigrate := map[string][]string{clusterAppSecret: {"password"}, clusterCASecret: {"ca.crt"}}
		wantServe := map[string][]string{appSecret: {"password"}, clusterCASecret: {"ca.crt"}, oidc: {"client-secret"}, session: {"session-key"}, tlsSecret: {"tls.crt", "tls.key"}}
		assertSecrets(t, pod, "migrate", wantMigrate)
		assertSecrets(t, pod, "serve", wantServe)
	})
	t.Run("with an external database", func(t *testing.T) {
		pod := asDeployment(t, render(t, externalDatabase+"    caSecret:\n      name: database-ca\n")).Spec.Template.Spec
		assertSecrets(t, pod, "migrate", map[string][]string{"database-migrator": {"password"}, "database-ca": {"ca.crt"}})
		assertSecrets(t, pod, "serve", map[string][]string{appSecret: {"password"}, "database-ca": {"ca.crt"}, oidc: {"client-secret"}, session: {"session-key"}, tlsSecret: {"tls.crt", "tls.key"}})
	})
	t.Run("no env entry reads a Secret and nothing is loaded wholesale", func(t *testing.T) {
		for _, c := range slices.Concat(asDeployment(t, render(t, "")).Spec.Template.Spec.InitContainers, asDeployment(t, render(t, "")).Spec.Template.Spec.Containers) {
			if len(c.EnvFrom) != 0 {
				t.Errorf("container %s loads envFrom %v: no source of the environment is a Secret", c.Name, c.EnvFrom)
			}
			for _, e := range c.Env {
				if _, reads := e.ValueFrom["secretKeyRef"]; reads {
					t.Errorf("container %s reads the Secret %v into $%s: a secret is a file", c.Name, e.ValueFrom["secretKeyRef"], e.Name)
				}
			}
		}
	})
	t.Run("the files are named by the settings", func(t *testing.T) {
		pod := asDeployment(t, render(t, "")).Spec.Template.Spec
		serve, migrate := pod.container(t, "serve"), pod.container(t, "migrate")
		for name, want := range map[string]string{
			"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE": pod.mountOf(t, serve, oidc).MountPath + "/client-secret",
			"QUORUM_PLATFORM_SESSION_KEY_FILE":        pod.mountOf(t, serve, session).MountPath + "/session-key",
			"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE":  pod.mountOf(t, serve, appSecret).MountPath + "/password",
			"QUORUM_PLATFORM_TLS_CERT_FILE":           pod.mountOf(t, serve, tlsSecret).MountPath + "/tls.crt",
			"QUORUM_PLATFORM_TLS_KEY_FILE":            pod.mountOf(t, serve, tlsSecret).MountPath + "/tls.key",
		} {
			if got, _ := serve.env(name); got != want {
				t.Errorf("serve's %s is %q, want %q, the file its Secret is mounted as", name, got, want)
			}
		}
		if got, want := envOr(migrate, "QUORUM_PLATFORM_DATABASE_PASSWORD_FILE"), pod.mountOf(t, migrate, clusterAppSecret).MountPath+"/password"; got != want {
			t.Errorf("migrate's QUORUM_PLATFORM_DATABASE_PASSWORD_FILE is %q, want %q", got, want)
		}
	})
	t.Run("migrate is given the database's settings and the organization alone", func(t *testing.T) {
		migrate := asDeployment(t, render(t, "")).Spec.Template.Spec.container(t, "migrate")
		var names []string
		for _, e := range migrate.Env {
			names = append(names, e.Name)
		}
		sort.Strings(names)
		want := []string{"PGSSLMODE", "PGSSLROOTCERT", "QUORUM_PLATFORM_DATABASE_PASSWORD_FILE", "QUORUM_PLATFORM_DATABASE_URL", "QUORUM_PLATFORM_ORGANIZATION"}
		if !slices.Equal(names, want) {
			t.Errorf("migrate's environment is %v, want %v", names, want)
		}
		if url, _ := migrate.env("QUORUM_PLATFORM_DATABASE_URL"); url != "postgres://quorum_platform@"+cluster+"-rw:5432/quorum_platform" {
			t.Errorf("migrate connects with %q, want the owner on the cluster's read-write Service", url)
		}
		if args := migrate.Args; !slices.Equal(args, []string{"migrate"}) {
			t.Errorf("migrate runs %v, want [migrate]", args)
		}
	})
	t.Run("serve connects as the app's role", func(t *testing.T) {
		serve := asDeployment(t, render(t, "")).Spec.Template.Spec.container(t, "serve")
		if url, _ := serve.env("QUORUM_PLATFORM_DATABASE_URL"); url != "postgres://quorum_platform_app@"+cluster+"-rw:5432/quorum_platform" {
			t.Errorf("serve connects with %q, want the app's role on the cluster's read-write Service", url)
		}
		if mode, _ := serve.env("PGSSLMODE"); mode != "verify-full" {
			t.Errorf("PGSSLMODE is %q, want verify-full", mode)
		}
		if !slices.Equal(serve.Args, []string{"serve"}) {
			t.Errorf("serve runs %v, want [serve]", serve.Args)
		}
	})
}

// externalDatabase is the values that choose an external database, and leaves open the
// `database.external` object, whose further keys a test appends at four spaces.
const externalDatabase = "cnpg:\n  enabled: false\ndatabase:\n  mode: external\n  migrator:\n    existingSecret: database-migrator\n  external:\n    host: db.example.com\n"

func envOr(c container, name string) string {
	value, _ := c.env(name)
	return value
}

func assertSecrets(t *testing.T, pod podSpec, name string, want map[string][]string) {
	t.Helper()
	got := pod.secretsOf(pod.container(t, name))
	if len(got) != len(want) {
		t.Errorf("%s mounts the Secrets %v, want %v", name, got, want)
		return
	}
	for secret, keys := range want {
		if !slices.Equal(got[secret], keys) {
			t.Errorf("%s mounts the Secret %s as %v, want %v", name, secret, got[secret], keys)
		}
	}
	for _, c := range slices.Concat(pod.InitContainers, pod.Containers) {
		if c.Name != name {
			continue
		}
		for _, m := range c.VolumeMounts {
			if !m.ReadOnly {
				t.Errorf("%s mounts %s read-write", name, m.Name)
			}
		}
	}
	for _, v := range pod.Volumes {
		if v.Secret != nil && v.Secret.DefaultMode != 0o440 {
			t.Errorf("the Secret volume %s has mode %o, want 440: readable by the pod's group alone", v.Name, v.Secret.DefaultMode)
		}
	}
}

// The strength a step-up asks for is a word of the provider's, which the schema refuses where the platform would not start.
func TestTheStepUpStrengthReachesThePlatform(t *testing.T) {
	const variable = "QUORUM_PLATFORM_OIDC_STEP_UP_ACR"
	strength := func(values string) (string, bool) {
		return asDeployment(t, render(t, values)).Spec.Template.Spec.container(t, "serve").env(variable)
	}
	if got, set := strength("oidc:\n  stepUpACR: gold\n"); got != "gold" || !set {
		t.Errorf("with oidc.stepUpACR gold, $%s is %q, want gold", variable, got)
	}
	if got, set := strength(""); set {
		t.Errorf("with oidc.stepUpACR left as it is, $%s is set to %q, want it unset", variable, got)
	}
	for _, refused := range []string{"silver gold", strings.Repeat("a", 201)} {
		_, stderr, err := helm(t, append(templateArgs(t), "--set", "oidc.stepUpACR="+refused)...)
		requireDependency(t, stderr)
		if err == nil || !strings.Contains(stderr, "stepUpACR") {
			t.Errorf("helm template took oidc.stepUpACR %q (%v): %s", refused, err, stderr)
		}
	}
}

func TestTheProbesUseTheInternalPort(t *testing.T) {
	serve := asDeployment(t, render(t, "")).Spec.Template.Spec.container(t, "serve")

	var internal int
	for _, p := range serve.Ports {
		if p.Name == "internal" {
			internal = p.ContainerPort
		}
	}
	if internal != 9090 {
		t.Fatalf("the container's internal port is %d, want 9090: %v", internal, serve.Ports)
	}
	if got, _ := serve.env("QUORUM_PLATFORM_INTERNAL_LISTEN"); got != "0.0.0.0:9090" {
		t.Errorf("the internal listener is %q, want 0.0.0.0:9090: a pod listens on every address", got)
	}
	if got, _ := serve.env("QUORUM_PLATFORM_LISTEN"); got != "0.0.0.0:8080" {
		t.Errorf("the app's listener is %q, want 0.0.0.0:8080", got)
	}

	for _, tc := range []struct {
		name string
		got  *probe
		path string
	}{
		{"liveness", serve.LivenessProbe, "/livez"},
		{"readiness", serve.ReadinessProbe, "/readyz"},
		{"startup", serve.StartupProbe, "/readyz"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got == nil {
				t.Fatal("the container has no such probe")
			}
			if tc.got.HTTPGet.Path != tc.path || tc.got.HTTPGet.Port != "internal" {
				t.Errorf("the probe asks %v on port %v, want %s on the internal port", tc.got.HTTPGet.Path, tc.got.HTTPGet.Port, tc.path)
			}
			if tc.got.HTTPGet.Scheme != "" && tc.got.HTTPGet.Scheme != "HTTP" {
				t.Errorf("the probe's scheme is %s: the internal port is plaintext", tc.got.HTTPGet.Scheme)
			}
		})
	}
	if serve.StartupProbe != nil && serve.StartupProbe.FailureThreshold != 60 {
		t.Errorf("the startup probe tries %d times, want 60", serve.StartupProbe.FailureThreshold)
	}
}

func TestTheNetworkPolicyNeverOmitsItsSelector(t *testing.T) {
	t.Run("disabled, it renders nothing", func(t *testing.T) {
		if found := ofKind(render(t, ""), "NetworkPolicy"); len(found) != 0 {
			t.Errorf("the chart renders %d NetworkPolicies with networkPolicy.enabled false", len(found))
		}
	})
	for name, values := range map[string]string{
		"enabled with CloudNativePG": "networkPolicy:\n  enabled: true\n",
		"enabled with every peer":    "networkPolicy:\n  enabled: true\n  ingressFrom:\n  - podSelector: {}\n  metricsFrom:\n  - podSelector: {}\n  egress:\n    oidc:\n    - podSelector: {}\n",
		"enabled with an external database": externalDatabase + "    peers:\n    - ipBlock:\n        cidr: 192.0.2.0/24\n" +
			"networkPolicy:\n  enabled: true\n",
	} {
		t.Run(name, func(t *testing.T) {
			objects := render(t, values)
			d := asDeployment(t, objects)
			policy := only(t, objects, "NetworkPolicy")

			selector, _ := policy.Spec["podSelector"].(map[string]any)
			matched, _ := selector["matchLabels"].(map[string]any)
			if len(matched) == 0 {
				t.Fatalf("the policy's podSelector is %v: an empty one selects every pod of the namespace", policy.Spec["podSelector"])
			}
			if len(matched) != len(d.Spec.Selector.MatchLabels) {
				t.Errorf("the policy selects %v, want the release's selector labels, %v", matched, d.Spec.Selector.MatchLabels)
			}
			for key, value := range d.Spec.Selector.MatchLabels {
				if matched[key] != value || d.Spec.Template.Metadata.Labels[key] != value {
					t.Errorf("the selector label %s=%s is not the policy's, or not the pod's", key, value)
				}
			}
		})
	}
	t.Run("a rule with no peer is never rendered", func(t *testing.T) {
		policy := only(t, render(t, "networkPolicy:\n  enabled: true\n"), "NetworkPolicy")
		if ingress, _ := policy.Spec["ingress"].([]any); len(ingress) != 0 {
			t.Errorf("the policy admits %v with no ingressFrom: a rule with ports and no peer admits every source", ingress)
		}
	})
	t.Run("the database's egress follows its mode", func(t *testing.T) {
		cnpg := string(mustMarshal(t, only(t, render(t, "networkPolicy:\n  enabled: true\n"), "NetworkPolicy").Spec["egress"]))
		if !strings.Contains(cnpg, "cnpg.io/cluster: "+cluster) || !strings.Contains(cnpg, "5432") {
			t.Errorf("the egress is %s, want CloudNativePG's pods by their cluster's label on 5432", cnpg)
		}
		external := string(mustMarshal(t, only(t, render(t, externalDatabase+"    port: 6432\n    peers:\n    - ipBlock:\n        cidr: 192.0.2.0/24\nnetworkPolicy:\n  enabled: true\n"), "NetworkPolicy").Spec["egress"]))
		if !strings.Contains(external, "192.0.2.0/24") || !strings.Contains(external, "6432") || strings.Contains(external, "cnpg.io/cluster") {
			t.Errorf("the egress is %s, want the external peers on 6432", external)
		}
	})
}

func TestTheChartRendersTheCIIssuersAndTheirEgress(t *testing.T) {
	const variable = "QUORUM_PLATFORM_CI_ISSUERS"
	issuers := func(values string) string {
		t.Helper()
		got, _ := asDeployment(t, render(t, values)).Spec.Template.Spec.container(t, "serve").env(variable)
		return got
	}
	// ciRules are the egress rules that reach the peer a test names: its address, and the port they open.
	ciRules := func(values, cidr string) (ports []string) {
		t.Helper()
		for _, rule := range only(t, render(t, values), "NetworkPolicy").Spec["egress"].([]any) {
			if fmt.Sprint(at(rule, "to", "0", "ipBlock", "cidr")) == cidr {
				ports = append(ports, fmt.Sprint(at(rule, "ports", "0", "port")))
			}
		}
		return ports
	}
	const peers = "networkPolicy:\n  enabled: true\n  egress:\n    ci:\n      peers:\n      - ipBlock:\n          cidr: 198.51.100.0/24\n"

	t.Run("an unset list is GitHub's issuer, as the platform's default", func(t *testing.T) {
		if got := issuers(""); got != "https://token.actions.githubusercontent.com" {
			t.Errorf("%s is %q, want GitHub's issuer", variable, got)
		}
	})
	t.Run("the issuers are joined in the order written", func(t *testing.T) {
		if got := issuers("config:\n  ciIssuers:\n  - https://ci.example.com\n  - http://127.0.0.1:5556\n"); got != "https://ci.example.com,http://127.0.0.1:5556" {
			t.Errorf("%s is %q, want the two joined by a comma", variable, got)
		}
	})
	t.Run("an empty list renders none, which turns the exchange off", func(t *testing.T) {
		if got := issuers("config:\n  ciIssuers: []\n"); got != "none" {
			t.Errorf("%s is %q, want none", variable, got)
		}
	})
	t.Run("a list of peers renders an egress rule on port 443", func(t *testing.T) {
		if got := ciRules(peers, "198.51.100.0/24"); !slices.Equal(got, []string{"443"}) {
			t.Errorf("the rules to the CI peers open the ports %v, want 443 once", got)
		}
	})
	t.Run("the port is a value, for a proxy that listens on another", func(t *testing.T) {
		values := "networkPolicy:\n  enabled: true\n  egress:\n    ci:\n      port: 3128\n      peers:\n      - ipBlock:\n          cidr: 198.51.100.0/24\n"
		if got := ciRules(values, "198.51.100.0/24"); !slices.Equal(got, []string{"3128"}) {
			t.Errorf("the rules to the CI peers open the ports %v, want 3128 once", got)
		}
	})
	t.Run("with no peer no rule is rendered, whatever the issuers", func(t *testing.T) {
		policy := string(mustMarshal(t, only(t, render(t, "networkPolicy:\n  enabled: true\n"), "NetworkPolicy").Spec["egress"]))
		if strings.Contains(policy, "ipBlock") || strings.Contains(policy, "443") {
			t.Errorf("the egress is %s, want no rule for CI: a rule that names a port and no peer admits every destination", policy)
		}
	})
	t.Run("with no issuer trusted no rule is rendered, whatever the peers", func(t *testing.T) {
		if got := ciRules("config:\n  ciIssuers: []\n"+peers, "198.51.100.0/24"); got != nil {
			t.Errorf("the rules to the CI peers open the ports %v with the exchange off, want none", got)
		}
	})
	t.Run("the CI rule sits beside the issuer's, each opening its own peers on its own port", func(t *testing.T) {
		values := peers + "    oidc:\n    - ipBlock:\n        cidr: 203.0.113.0/24\n"
		if got := ciRules(values, "203.0.113.0/24"); !slices.Equal(got, []string{"443"}) {
			t.Errorf("the rules to the issuer's peers open the ports %v, want 443 once", got)
		}
		if got := ciRules(values, "198.51.100.0/24"); !slices.Equal(got, []string{"443"}) {
			t.Errorf("the rules to the CI peers open the ports %v, want 443 once", got)
		}
	})
	t.Run("the schema refuses a key it does not know under each", func(t *testing.T) {
		for _, values := range []string{"config:\n  ciIssuer: []\n", "networkPolicy:\n  egress:\n    ci:\n      peer: []\n"} {
			_, stderr, err := helm(t, templateArgs(t, overlay(t, values))...)
			requireDependency(t, stderr)
			if err == nil {
				t.Errorf("helm template accepted %q, want a misspelt key refused", values)
			}
		}
	})
	t.Run("the schema refuses an issuer that is no URL, which none is: the empty list turns the exchange off", func(t *testing.T) {
		for _, values := range []string{"config:\n  ciIssuers:\n  - none\n", "config:\n  ciIssuers:\n  - ci.example.com\n"} {
			_, stderr, err := helm(t, templateArgs(t, overlay(t, values))...)
			requireDependency(t, stderr)
			if err == nil {
				t.Errorf("helm template accepted %q, want an issuer that is no http or https address refused", values)
			}
		}
	})
}

// A NetworkPolicy matches the port the peer's pod listens on, which a URL that names a Service, or an address behind a proxy, does
// not say.
func TestTheEgressPortsFollowTheURLUnlessNamed(t *testing.T) {
	const issuer, collector = "203.0.113.0/24", "198.51.100.0/24"
	ports := func(t *testing.T, egress string) map[string]string {
		t.Helper()
		policy := only(t, render(t, "oidc:\n  issuer: https://keycloak.example.com/realms/example\notel:\n  endpoint: http://collector.example.com:4318\n"+
			"networkPolicy:\n  enabled: true\n  egress:\n    oidc:\n    - ipBlock:\n        cidr: "+issuer+"\n    otel:\n    - ipBlock:\n        cidr: "+collector+"\n"+egress), "NetworkPolicy")
		found := map[string]string{}
		for _, rule := range policy.Spec["egress"].([]any) {
			if cidr, ok := at(rule, "to", "0", "ipBlock", "cidr").(string); ok && cidr != "" {
				if opened, _ := at(rule, "ports").([]any); len(opened) != 1 {
					t.Errorf("the rule to %s opens %v, want one port", cidr, opened)
				}
				found[cidr] = fmt.Sprint(at(rule, "ports", "0", "port"))
			}
		}
		return found
	}
	for name, tc := range map[string]struct {
		egress string
		want   map[string]string
	}{
		"neither named":          {"", map[string]string{issuer: "443", collector: "4318"}},
		"named null, as unnamed": {"    oidcPort: null\n    otelPort: null\n", map[string]string{issuer: "443", collector: "4318"}},
		"the issuer's named":     {"    oidcPort: 8443\n", map[string]string{issuer: "8443", collector: "4318"}},
		"the collector's named":  {"    otelPort: 14318\n", map[string]string{issuer: "443", collector: "14318"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := ports(t, tc.egress); !maps.Equal(got, tc.want) {
				t.Errorf("the egress opens %v, want %v", got, tc.want)
			}
		})
	}
	for _, port := range []string{"0", "65536", "https"} {
		t.Run("a port that is none is refused, "+port, func(t *testing.T) {
			for _, key := range []string{"oidcPort", "otelPort"} {
				_, stderr, err := helm(t, append(templateArgs(t), "--set", "networkPolicy.egress."+key+"="+port)...)
				requireDependency(t, stderr)
				if err == nil {
					t.Errorf("helm template took networkPolicy.egress.%s %s, want it refused", key, port)
				}
			}
		})
	}
}

// helm test of a release runs what its dependency marks as a test, which the chart can neither change nor turn off. The deploy page
// and the chart's README say what it is and why not to run it: when a newer dependency changes it, they are what to change.
func TestTheOneHelmTestIsTheDependencysPingWhichTheRestrictedLevelRefuses(t *testing.T) {
	var tests []object
	for _, o := range render(t, "") {
		if strings.Contains(o.Metadata.Annotations["helm.sh/hook"], "test") {
			tests = append(tests, o)
		}
	}
	if len(tests) != 1 || tests[0].Kind != "Job" || tests[0].Metadata.Name != cluster+"-ping-test" {
		t.Fatalf("the release's tests are %+v, want the ping of the CloudNativePG chart alone", tests)
	}
	pod := at(tests[0].Spec, "template", "spec")
	if got := at(pod, "containers", "0", "image"); got != "alpine:3.17" {
		t.Errorf("the ping runs %v, want alpine:3.17, which the pages name", got)
	}
	if at(pod, "securityContext") != "" || at(pod, "containers", "0", "securityContext") != "" {
		t.Error("the ping has a security context now: see whether a namespace of the restricted level takes it, and whether the pages still say not to run it")
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := yaml.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheRouteIsAnHTTPRouteAndNeverAnIngress(t *testing.T) {
	objects := render(t, "httpRoute:\n  enabled: true\n  parentRefs:\n  - name: gateway\n    namespace: gateways\n")
	route := only(t, objects, "HTTPRoute")
	if route.APIVersion != "gateway.networking.k8s.io/v1" {
		t.Errorf("the route is %s, want gateway.networking.k8s.io/v1", route.APIVersion)
	}
	if got := ofKind(objects, "Ingress"); len(got) != 0 {
		t.Errorf("the chart renders an Ingress: the route is the Gateway API's alone")
	}
	if hosts, _ := route.Spec["hostnames"].([]any); len(hosts) != 1 || hosts[0] != "platform.example.com" {
		t.Errorf("the route's hostnames are %v, want the public URL's host when none is set", route.Spec["hostnames"])
	}
	backend := string(mustMarshal(t, route.Spec["rules"]))
	if !strings.Contains(backend, "name: "+release) || !strings.Contains(backend, "port: 8080") {
		t.Errorf("the route's rules are %s, want the Service's app port, 8080", backend)
	}

	t.Run("hostnames set are the route's", func(t *testing.T) {
		route := only(t, render(t, "httpRoute:\n  enabled: true\n  parentRefs:\n  - name: gateway\n  hostnames:\n  - other.example.com\n"), "HTTPRoute")
		if hosts, _ := route.Spec["hostnames"].([]any); len(hosts) != 1 || hosts[0] != "other.example.com" {
			t.Errorf("the route's hostnames are %v, want other.example.com", route.Spec["hostnames"])
		}
	})
	t.Run("disabled, it renders nothing", func(t *testing.T) {
		if got := ofKind(render(t, "httpRoute:\n  enabled: false\n"), "HTTPRoute"); len(got) != 0 {
			t.Errorf("the chart renders %d routes with httpRoute.enabled false", len(got))
		}
	})
	t.Run("the chart holds no Ingress", func(t *testing.T) {
		root := repoRoot(t)
		if _, err := os.Stat(filepath.Join(root, chartDir, "templates", "ingress.yaml")); err == nil {
			t.Error("templates/ingress.yaml exists")
		}
		var values map[string]any
		if err := yaml.Unmarshal([]byte(readFile(t, root, chartDir+"/values.yaml")), &values); err != nil {
			t.Fatal(err)
		}
		if _, has := values["ingress"]; has {
			t.Error("values.yaml has an ingress key")
		}
	})
}

func TestTheChartRendersTheCertificateAndTheBackendTLSPolicy(t *testing.T) {
	const route = "httpRoute:\n  enabled: true\n  parentRefs:\n  - name: gateway\n"
	const issuer = "tls:\n  existingSecret: \"\"\n  certManager:\n    issuerRef:\n      kind: ClusterIssuer\n      name: cluster-ca\n"
	const host = release + "." + namespace + ".svc"

	t.Run("with an issuer, a Certificate for the Service's names", func(t *testing.T) {
		objects := render(t, route+issuer)
		certificate := only(t, objects, "Certificate")
		if certificate.APIVersion != "cert-manager.io/v1" || certificate.Spec["secretName"] != release+"-tls" {
			t.Errorf("the Certificate is %s writing %v, want cert-manager.io/v1 writing %s-tls", certificate.APIVersion, certificate.Spec["secretName"], release)
		}
		names, _ := certificate.Spec["dnsNames"].([]any)
		if want := []any{host, release, release + "." + namespace}; !slices.Equal(names, want) {
			t.Errorf("the Certificate's names are %v, want %v: the Service's host first, which the Gateway checks and the platform page's transport line names, then its shorter names", names, want)
		}
		ref, _ := certificate.Spec["issuerRef"].(map[string]any)
		if ref["kind"] != "ClusterIssuer" || ref["name"] != "cluster-ca" {
			t.Errorf("the Certificate's issuer is %v, want the ClusterIssuer cluster-ca", ref)
		}
		pod := asDeployment(t, objects).Spec.Template.Spec
		if got := pod.secretsOf(pod.container(t, "serve"))[release+"-tls"]; len(got) == 0 {
			t.Errorf("the serve container does not mount the Secret the Certificate writes, %s-tls", release)
		}
		policy := only(t, objects, "BackendTLSPolicy")
		if refs := string(mustMarshal(t, policy.Spec["validation"])); !strings.Contains(refs, "kind: Secret") || !strings.Contains(refs, "name: "+release+"-tls") {
			t.Errorf("the policy validates against %s, want the certificate's Secret, %s-tls, with no bundle named", refs, release)
		}
	})
	t.Run("with a Secret of the owner's, no Certificate", func(t *testing.T) {
		objects := render(t, route)
		if got := ofKind(objects, "Certificate"); len(got) != 0 {
			t.Errorf("the chart renders %d Certificates with tls.existingSecret", len(got))
		}
		policy := only(t, objects, "BackendTLSPolicy")
		if refs := string(mustMarshal(t, policy.Spec["validation"])); !strings.Contains(refs, "name: quorum-platform-tls") {
			t.Errorf("the policy validates against %s, want the owner's Secret", refs)
		}
	})
	t.Run("the policy", func(t *testing.T) {
		policy := only(t, render(t, route+"tls:\n  caConfigMap: trust-bundle\n"), "BackendTLSPolicy")
		if policy.APIVersion != "gateway.networking.k8s.io/v1" {
			t.Errorf("the policy is %s, want gateway.networking.k8s.io/v1", policy.APIVersion)
		}
		targets, _ := policy.Spec["targetRefs"].([]any)
		target := string(mustMarshal(t, targets))
		for _, want := range []string{"kind: Service", "name: " + release, "sectionName: http"} {
			if !strings.Contains(target, want) {
				t.Errorf("the policy targets %s, want it to hold %q: the Service's http port", target, want)
			}
		}
		validation, _ := policy.Spec["validation"].(map[string]any)
		if validation["hostname"] != host {
			t.Errorf("the policy's hostname is %v, want %s", validation["hostname"], host)
		}
		if refs := string(mustMarshal(t, validation["caCertificateRefs"])); !strings.Contains(refs, "kind: ConfigMap") || !strings.Contains(refs, "name: trust-bundle") || strings.Contains(refs, "Secret") {
			t.Errorf("the policy's CA is %s, want the trust bundle alone", refs)
		}
	})
	t.Run("the pod serves TLS with the pair", func(t *testing.T) {
		serve := asDeployment(t, render(t, "")).Spec.Template.Spec.container(t, "serve")
		if envOr(serve, "QUORUM_PLATFORM_TLS_CERT_FILE") == "" || envOr(serve, "QUORUM_PLATFORM_TLS_KEY_FILE") == "" {
			t.Error("the serve container has no QUORUM_PLATFORM_TLS_CERT_FILE and QUORUM_PLATFORM_TLS_KEY_FILE")
		}
	})
	t.Run("no route, no policy", func(t *testing.T) {
		if got := ofKind(render(t, ""), "BackendTLSPolicy"); len(got) != 0 {
			t.Errorf("the chart renders %d BackendTLSPolicies with httpRoute.enabled false", len(got))
		}
	})
	t.Run("TLS off, no policy, no pair and no Certificate", func(t *testing.T) {
		objects := render(t, route+issuer+"tls:\n  enabled: false\n")
		if got := ofKind(objects, "BackendTLSPolicy"); len(got) != 0 {
			t.Errorf("the chart renders %d BackendTLSPolicies with tls.enabled false", len(got))
		}
		if got := ofKind(objects, "Certificate"); len(got) != 0 {
			t.Errorf("the chart renders %d Certificates with tls.enabled false", len(got))
		}
		serve := asDeployment(t, objects).Spec.Template.Spec.container(t, "serve")
		if envOr(serve, "QUORUM_PLATFORM_TLS_CERT_FILE") != "" || envOr(serve, "QUORUM_PLATFORM_TLS_KEY_FILE") != "" {
			t.Error("with tls.enabled false the serve container is given a pair")
		}
	})
}

// invalid is each values file of tests/invalid, with the sentence helm must refuse it with. A new
// file with no row fails the test, and so does a row with no file.
var invalid = []struct{ file, message string }{
	{"public-url-missing.yaml", "config.publicUrl is required: the https:// address people open"},
	{"public-url-not-https.yaml", "set the https:// address people open, since the sign-in's cookies need https"},
	{"issuer-missing.yaml", "oidc.issuer is required: a pod never listens on loopback, so it signs people in through an OIDC provider"},
	{"oidc-secret-missing.yaml", "oidc.existingSecret is required: a Secret whose key client-secret holds the OIDC client's secret"},
	{"session-secret-missing.yaml", "session.existingSecret is required: a Secret whose key session-key holds 32 random bytes in base64"},
	{"route-without-parent.yaml", "httpRoute.parentRefs is required when httpRoute.enabled is true: the Gateway the route attaches to"},
	{"tls-without-certificate.yaml", "tls.certManager.issuerRef or tls.existingSecret is required when tls.enabled is true: the certificate the pod serves"},
	{"tls-with-both.yaml", "tls.certManager.issuerRef and tls.existingSecret are both set: set one, the certificate cert-manager issues or the Secret you made"},
	{"database-mode-unknown.yaml", "database.mode must be cnpg or external"},
	{"cnpg-mode-with-cnpg-off.yaml", "database.mode is cnpg, and cnpg.enabled is false: set cnpg.enabled to true so the cluster is created, or database.mode to external"},
	{"external-mode-with-cnpg-on.yaml", "database.mode is external, and cnpg.enabled is true: set cnpg.enabled to false so no cluster is created, or database.mode to cnpg"},
	{"app-secret-missing.yaml", "database.app.existingSecret is required: a Secret whose key password holds the app role's password"},
	{"image-digest-malformed.yaml", "image.digest must be sha256: followed by 64 hexadecimal characters"},
	{"external-host-missing.yaml", "database.external.host is required when database.mode is external: the address of the PostgreSQL server"},
	{"external-migrator-secret-missing.yaml", "database.migrator.existingSecret is required when database.mode is external: a Secret whose key password holds the migrator's password"},
	{"cnpg-role-secret-differs.yaml", "cnpg.cluster.roles must declare quorum_platform_app with passwordSecret.name equal to database.app.existingSecret"},
	{"extra-env-reads-a-secret.yaml", "extraEnv entry DATABASE_EXTRA reads a Secret: a secret is never an environment variable, since every child process inherits it and /proc shows it, so remove the entry"},
	{"containers-lose-a-default.yaml", "securityContext.capabilities.drop is taken away, which loosens the pods: remove the null that does it, and the chart's own value holds"},

	// What the schema refuses, with the value's place in the values: helm writes the rest of the sentence.
	{"pods-may-run-as-root.yaml", "'/podSecurityContext/runAsNonRoot': value must be true"},
	{"pods-run-as-user-0.yaml", "'/podSecurityContext/runAsUser': minimum: got 0, want 1"},
	{"pods-without-seccomp.yaml", "'/podSecurityContext/seccompProfile/type': value must be one of 'RuntimeDefault', 'Localhost'"},
	{"containers-may-run-as-root.yaml", "'/securityContext/runAsNonRoot': value must be true"},
	{"containers-write-their-root.yaml", "'/securityContext/readOnlyRootFilesystem': value must be true"},
	{"containers-gain-privileges.yaml", "'/securityContext/allowPrivilegeEscalation': value must be false"},
	{"containers-keep-capabilities.yaml", "'/securityContext/capabilities/drop'"},
	{"containers-add-a-capability.yaml", "'/securityContext/capabilities': additional properties 'add' not allowed"},
}

func TestTheValidationRefusesEachMissingValueWithItsFix(t *testing.T) {
	root := repoRoot(t)
	files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(chartDir), "tests", "invalid", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk, rows []string
	for _, f := range files {
		onDisk = append(onDisk, filepath.Base(f))
	}
	for _, row := range invalid {
		rows = append(rows, row.file)
	}
	sort.Strings(onDisk)
	sort.Strings(rows)
	if !slices.Equal(onDisk, rows) {
		t.Fatalf("tests/invalid holds %v and the test has a row for %v: each refusal has its file and its row", onDisk, rows)
	}

	for _, row := range invalid {
		t.Run(strings.TrimSuffix(row.file, ".yaml"), func(t *testing.T) {
			stderr := refusal(t, filepath.Join(chartDir, "tests", "invalid", row.file))
			if !strings.Contains(stderr, row.message) {
				t.Errorf("helm refused with\n%s\nwant the sentence %q", stderr, row.message)
			}
		})
	}
}

// A pod that may be loosened by a value is loosened by a copied one, so the schema refuses it, and tests/invalid holds a file for
// each way. A null takes a default away, which is a way too, and the validation refuses it for each of these keys.
func TestTheSchemaRefusesToLoosenThePods(t *testing.T) {
	for _, path := range []string{
		"podSecurityContext", "podSecurityContext.runAsNonRoot", "podSecurityContext.seccompProfile", "podSecurityContext.seccompProfile.type",
		"securityContext", "securityContext.allowPrivilegeEscalation", "securityContext.readOnlyRootFilesystem", "securityContext.capabilities",
		"securityContext.capabilities.drop",
	} {
		t.Run(path+" taken away", func(t *testing.T) {
			_, stderr, err := helm(t, append(templateArgs(t), "--set", path+"=null")...)
			requireDependency(t, stderr)
			if err == nil || !strings.Contains(stderr, path) || !strings.Contains(stderr, "is taken away") {
				t.Errorf("helm template of the chart with %s taken away (%v) said\n%s\nwant it refused, in a sentence that names it", path, err, stderr)
			}
		})
	}
	t.Run("a stricter pod is taken", func(t *testing.T) {
		pod := asDeployment(t, render(t, "podSecurityContext:\n  runAsUser: 10001\n  seccompProfile:\n    type: Localhost\n    localhostProfile: profiles/platform.json\n"+
			"securityContext:\n  runAsNonRoot: true\n  capabilities:\n    drop:\n      - ALL\n      - NET_RAW\n")).Spec.Template.Spec
		if pod.SecurityContext.SeccompProfile.Type != "Localhost" || pod.SecurityContext.RunAsUser == nil || *pod.SecurityContext.RunAsUser != 10001 {
			t.Errorf("the pod's security context is %+v, want the user 10001 under a profile of the node", pod.SecurityContext)
		}
	})
}

// An editor and CI's `Lint chart schema` hold a deployer's file to the schema by itself, without the chart's own values, as helm never
// does. So the schema says what a value may be, and what has to be there is validation.yaml's to say.
func TestAValuesFileIsHeldToTheSchemaByItself(t *testing.T) {
	decoded := func(text string) any {
		t.Helper()
		var values any
		if err := yaml.Unmarshal([]byte(text), &values); err != nil {
			t.Fatal(err)
		}
		inJSON, err := json.Marshal(values)
		if err != nil {
			t.Fatal(err)
		}
		document, err := jsonschema.UnmarshalJSON(bytes.NewReader(inJSON))
		if err != nil {
			t.Fatal(err)
		}
		return document
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("quorum:///values", decoded(readFile(t, repoRoot(t), chartDir+"/values.schema.json"))); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("quorum:///values")
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"the chart's own":               readFile(t, repoRoot(t), chartDir+"/values.yaml"),
		"the one CI lints the chart by": readFile(t, repoRoot(t), chartDir+"/ci/test-values.yaml"),
		"the kind cluster's":            readFile(t, repoRoot(t), "ci/kind/values.yaml"),
		"one that names a user":         "podSecurityContext:\n  runAsUser: 10001\nsecurityContext:\n  runAsUser: 10001\n",
		"one that names a profile":      "podSecurityContext:\n  seccompProfile:\n    localhostProfile: profiles/platform.json\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := schema.Validate(decoded(text)); err != nil {
				t.Errorf("the schema refuses it: %v", err)
			}
		})
	}
	if err := schema.Validate(decoded("securityContext:\n  readOnlyRootFilesystem: false\n")); err == nil {
		t.Error("the schema takes a file that loosens the pods")
	}
}

func TestTheSchemaRefusesAnUnknownKeyOnEveryObjectTheChartOwns(t *testing.T) {
	var schema map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, repoRoot(t), chartDir+"/values.schema.json")), &schema); err != nil {
		t.Fatal(err)
	}
	if got := schema["$schema"]; got != "http://json-schema.org/draft-07/schema#" {
		t.Errorf("the schema declares %v, want draft-07", got)
	}
	var open []string
	definitions, _ := schema["definitions"].(map[string]any)
	var walk func(path string, node map[string]any)
	walk = func(path string, node map[string]any) {
		if ref, ok := node["$ref"].(string); ok {
			target, _ := definitions[strings.TrimPrefix(ref, "#/definitions/")].(map[string]any)
			node = target
		}
		properties, _ := node["properties"].(map[string]any)
		if properties == nil {
			return
		}
		if path != "cnpg" && node["additionalProperties"] != false {
			open = append(open, path)
		}
		for name, child := range properties {
			if object, ok := child.(map[string]any); ok {
				walk(strings.TrimPrefix(path+"."+name, "."), object)
			}
		}
	}
	walk("", schema)
	if len(open) != 0 {
		sort.Strings(open)
		t.Errorf("these objects of the schema accept an unknown key: %v", open)
	}

	_, stderr, err := helm(t, append(templateArgs(t), "--set", "confg.publicUrl=https://platform.example.com")...)
	requireDependency(t, stderr)
	if err == nil || !strings.Contains(stderr, "confg") {
		t.Errorf("helm template accepted a misspelt top-level key (%v): %s", err, stderr)
	}
}

func TestTheCloudNativePGValuesDeclareTheAppRole(t *testing.T) {
	objects := render(t, "")
	pod := asDeployment(t, objects).Spec.Template.Spec

	clusterObject := only(t, objects, "Cluster")
	if clusterObject.APIVersion != "postgresql.cnpg.io/v1" || clusterObject.Metadata.Name != cluster {
		t.Fatalf("the cluster is %s %s, want postgresql.cnpg.io/v1 %s", clusterObject.APIVersion, clusterObject.Metadata.Name, cluster)
	}
	managed, _ := clusterObject.Spec["managed"].(map[string]any)
	roles, _ := managed["roles"].([]any)
	if len(roles) != 1 {
		t.Fatalf("the cluster manages the roles %v, want quorum_platform_app alone", roles)
	}
	role, _ := roles[0].(map[string]any)
	password, _ := role["passwordSecret"].(map[string]any)
	if role["name"] != "quorum_platform_app" || role["login"] != true || role["ensure"] != "present" {
		t.Errorf("the managed role is %v, want quorum_platform_app, present and able to log in", role)
	}
	if role["superuser"] == true || role["createdb"] == true || role["createrole"] == true {
		t.Errorf("the managed role is %v, want no privilege beyond its login", role)
	}
	appSecrets := pod.secretsOf(pod.container(t, "serve"))
	if _, mounted := appSecrets[password["name"].(string)]; !mounted || password["name"] != "quorum-platform-database-app" {
		t.Errorf("the role's password Secret is %v and serve mounts %v, want the one database.app.existingSecret names", password["name"], appSecrets)
	}

	initdb, _ := clusterObject.Spec["bootstrap"].(map[string]any)["initdb"].(map[string]any)
	if initdb["database"] != "quorum_platform" || initdb["owner"] != "quorum_platform" || initdb["encoding"] != "UTF8" {
		t.Errorf("the cluster creates %v, want the database quorum_platform owned by quorum_platform, in UTF8: the history's text digests rest on it", initdb)
	}
	if instances := clusterObject.Spec["instances"]; fmt.Sprint(instances) != "1" {
		t.Errorf("the cluster has %v instances, want 1 by default", instances)
	}

	t.Run("the external mode renders no cluster", func(t *testing.T) {
		objects := render(t, externalDatabase)
		if got := ofKind(objects, "Cluster"); len(got) != 0 {
			t.Errorf("the chart renders %d clusters with database.mode external", len(got))
		}
		serve := asDeployment(t, objects).Spec.Template.Spec.container(t, "serve")
		if url, _ := serve.env("QUORUM_PLATFORM_DATABASE_URL"); url != "postgres://quorum_platform_app@db.example.com:5432/quorum_platform" {
			t.Errorf("serve connects with %q, want the app's role on the external host", url)
		}
		migrate := asDeployment(t, objects).Spec.Template.Spec.container(t, "migrate")
		if url, _ := migrate.env("QUORUM_PLATFORM_DATABASE_URL"); url != "postgres://quorum_platform@db.example.com:5432/quorum_platform" {
			t.Errorf("migrate connects with %q, want the migrator on the external host", url)
		}
	})
}
