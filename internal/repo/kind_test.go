package repo

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/goccy/go-yaml"
)

// The kind test (ci/kind, test/e2e) installs the chart on a throwaway cluster, from a script that
// is run by `make e2e-kind` and by CI's test-kind job. These tests hold what those two share and
// what keeps the script from touching a cluster that is not kind's. They need no cluster.

const (
	kindDir        = "ci/kind"
	deployScript   = kindDir + "/deploy.sh"
	versionsFile   = kindDir + "/versions.env"
	operatorChart  = "oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg"
	catalogKindJob = "this-is-tobi/github-workflows/.github/workflows/test-kube-deployment.yml@v0"
)

// versions reads ci/kind/versions.env, which is a shell fragment of NAME=value lines.
func versions(t *testing.T) map[string]string {
	t.Helper()
	found := map[string]string{}
	for _, line := range strings.Split(readFile(t, repoRoot(t), versionsFile), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			t.Fatalf("%s holds the line %q, want NAME=value", versionsFile, line)
		}
		found[name] = value
	}
	return found
}

// ciJob is a job of ci.yml, as far as the kind test reads it.
func ciJob(t *testing.T, id string) job {
	t.Helper()
	j, ok := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")].Jobs[id]
	if !ok {
		t.Fatalf("ci.yml has no job %s", id)
	}
	return j
}

func TestTheGatewayAPIIsAReleaseWhoseStandardChannelHoldsBackendTLSPolicyV1(t *testing.T) {
	version := versions(t)["GATEWAY_API_VERSION"]
	found := regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`).FindStringSubmatch(version)
	if found == nil {
		t.Fatalf("%s names the Gateway API %q, want a release such as v1.4.0", versionsFile, version)
	}
	major, _ := strconv.Atoi(found[1])
	minor, _ := strconv.Atoi(found[2])
	if major < 1 || (major == 1 && minor < 4) {
		t.Errorf("%s names the Gateway API %s: the BackendTLSPolicy the chart renders is v1 in the standard channel from v1.4.0 on", versionsFile, version)
	}
}

// What a release's page serves can be replaced, and the CRDs are applied to a cluster as its administrator: the file is pinned by its
// hash beside its version, and nothing of it reaches the cluster before it is checked.
func TestTheGatewayAPIsManifestIsCheckedBeforeItIsApplied(t *testing.T) {
	if pinned := versions(t)["GATEWAY_CRDS_SHA256"]; !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(pinned) {
		t.Fatalf("%s pins the Gateway API's file at %q, want its SHA-256 in 64 lower-case hexadecimal digits", versionsFile, pinned)
	}
	applies := func(calls []string) (found []string) {
		for _, call := range calls {
			if strings.HasPrefix(call, "kubectl apply") {
				found = append(found, call)
			}
		}
		return found
	}

	t.Run("the file of that hash is applied, from where it was downloaded", func(t *testing.T) {
		_, said, calls := stubbedAt(t, deployCopy(t, fmt.Sprintf("%x", sha256.Sum256([]byte(servedManifest)))), "kind-quorum-platform-e2e")
		downloaded := -1
		var file string
		for i, call := range calls {
			if found := regexp.MustCompile(`^curl .*--output (\S+) .*gateway-api\S*/standard-install\.yaml$`).FindStringSubmatch(call); found != nil {
				downloaded, file = i, found[1]
			}
		}
		applied := slices.IndexFunc(calls, func(call string) bool { return strings.HasPrefix(call, "kubectl apply") })
		if downloaded < 0 || applied < downloaded || !strings.HasSuffix(calls[applied], "--filename "+file) {
			t.Errorf("deploy.sh called %q and said %q, want the file downloaded and then that file applied", calls, said)
		}
	})
	t.Run("a file of another hash is refused, and the cluster is not touched", func(t *testing.T) {
		exit, said, calls := stubbedAt(t, deployCopy(t, strings.Repeat("0", 64)), "kind-quorum-platform-e2e")
		if exit == 0 || !strings.Contains(said, "GATEWAY_CRDS_SHA256") {
			t.Errorf("deploy.sh exited %d and said %q, want it refused with the name of the pin", exit, said)
		}
		if found := applies(calls); len(found) != 0 {
			t.Errorf("deploy.sh applied %q, a file that is not the one that is pinned", found)
		}
	})
}

// A bump of the version alone would leave the hash of the release before, which deploy.sh refuses: Renovate's one match holds both, by
// the datasource that finds a file's hash in the next release.
func TestRenovateMovesTheGatewayAPIsHashWithItsVersion(t *testing.T) {
	var config struct {
		CustomManagers []struct {
			ManagerFilePatterns []string `yaml:"managerFilePatterns"`
			MatchStrings        []string `yaml:"matchStrings"`
		} `yaml:"customManagers"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, repoRoot(t), "renovate.json")), &config); err != nil {
		t.Fatal(err)
	}
	moved := map[string][3]string{}
	for _, manager := range config.CustomManagers {
		if !slices.Equal(manager.ManagerFilePatterns, []string{`/^ci/kind/versions\.env$/`}) {
			continue
		}
		for _, match := range manager.MatchStrings {
			read := regexp.MustCompile(match)
			for _, found := range read.FindAllStringSubmatch(readFile(t, repoRoot(t), versionsFile), -1) {
				group := func(name string) string {
					if i := read.SubexpIndex(name); i >= 0 {
						return found[i]
					}
					return ""
				}
				moved[group("depName")] = [3]string{group("datasource"), group("currentValue"), group("currentDigest")}
			}
		}
	}
	pins := versions(t)
	for name, want := range map[string][3]string{
		"kubernetes-sigs/gateway-api":                  {"github-release-attachments", pins["GATEWAY_API_VERSION"], pins["GATEWAY_CRDS_SHA256"]},
		"ghcr.io/cloudnative-pg/charts/cloudnative-pg": {"docker", pins["CNPG_OPERATOR_CHART_VERSION"], ""},
		"registry.k8s.io/e2e-test-images/agnhost":      {"docker", pins["PROBE_IMAGE_VERSION"], ""},
	} {
		if moved[name] != want {
			t.Errorf("Renovate reads %q for %s, want its datasource, version and hash %q", moved[name], name, want)
		}
	}
}

// The operator is installed by one place, deploy.sh, which `make e2e-kind` needs for its own cluster, and
// pinned once, in versions.env: a second install by the workflow would be a second pin to hold equal.
func TestTheOperatorIsInstalledByTheDeployScriptAtTheOnePin(t *testing.T) {
	version := versions(t)["CNPG_OPERATOR_CHART_VERSION"]
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(version) {
		t.Fatalf("%s pins the operator's chart at %q, want a release such as 0.29.2", versionsFile, version)
	}

	script := readFile(t, repoRoot(t), deployScript)
	if !strings.Contains(script, operatorChart) || !strings.Contains(script, `--version "$CNPG_OPERATOR_CHART_VERSION"`) {
		t.Errorf("%s does not install %s at --version \"$CNPG_OPERATOR_CHART_VERSION\", the pin of %s", deployScript, operatorChart, versionsFile)
	}
	if prerequisites, ok := ciJob(t, "test-kind").With["HELM_PREREQS"]; ok {
		t.Errorf("test-kind passes HELM_PREREQS %q: the operator is installed by %s alone, at the one pin of %s", prerequisites, deployScript, versionsFile)
	}
}

func TestTheKindJobRunsTheDeployScriptAndTheTestOnBothImages(t *testing.T) {
	ci := workflows(t, repoRoot(t))[filepath.Join(".github", "workflows", "ci.yml")]
	kind := ci.Jobs["test-kind"]

	if kind.Uses != catalogKindJob {
		t.Errorf("test-kind uses %q, want the catalogue's %s", kind.Uses, catalogKindJob)
	}
	if got := kind.With["KIND_CONFIG"]; got != kindDir+"/kind-config.yaml" {
		t.Errorf("test-kind passes KIND_CONFIG %v, want %s/kind-config.yaml", got, kindDir)
	}
	if got, _ := kind.With["DEPLOY_COMMAND"].(string); !strings.Contains(got, deployScript) {
		t.Errorf("test-kind passes DEPLOY_COMMAND %q, want it to run %s", got, deployScript)
	}
	if got, _ := kind.With["TEST_COMMAND"].(string); !strings.Contains(got, "make e2e-kind-test") || !strings.Contains(got, "GOTOOLCHAIN=auto") {
		t.Errorf("test-kind passes TEST_COMMAND %q, want `make e2e-kind-test` under GOTOOLCHAIN=auto, so the Go that go.mod names runs it", got)
	}
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(fmt.Sprint(kind.With["KIND_VERSION"])) {
		t.Errorf("test-kind passes KIND_VERSION %v, want a release such as 0.33.0", kind.With["KIND_VERSION"])
	}

	needs := kind.needs()
	for _, id := range []string{"build-image", "build-test-provider"} {
		if !slices.Contains(needs, id) {
			t.Errorf("test-kind needs %v, want %s among them: its images are their artifacts", needs, id)
		}
	}
	artifacts, _ := kind.With["IMAGE_ARTIFACTS"].(string)
	artifacts = strings.ReplaceAll(artifacts, "${{ needs.build-image.outputs.artifact-prefix }}", "image-this-is-tobi-quorum-platform")
	if !strings.HasSuffix(artifacts, "-amd64") || strings.Contains(artifacts, "arm64") {
		t.Errorf("test-kind passes IMAGE_ARTIFACTS %q, want the amd64 tarballs alone: the runner is amd64", artifacts)
	}
	for _, image := range []string{"quorum-platform", "quorum-platform-oidc-test-provider"} {
		if matched, err := path.Match(artifacts, "image-this-is-tobi-"+image+"-amd64"); err != nil || !matched {
			t.Errorf("test-kind's IMAGE_ARTIFACTS %q does not match the artifact of %s, image-this-is-tobi-%s-amd64", artifacts, image, image)
		}
	}
}

// A pull request that changes only the chart is classified as prose, and the chart is what the kind test
// installs: the two builds and the test run for the chart's group as well as for code, as chart-test does,
// whose condition holds both and which each of the three equals.
func TestTheKindTestAndItsBuildsRunWhenOnlyTheChartChanges(t *testing.T) {
	want := ciJob(t, "chart-test").If
	if !strings.Contains(want, "fromJSON(needs.changes.outputs.groups).chart") || !strings.Contains(want, "needs.changes.outputs.code == 'true'") {
		t.Fatalf("chart-test runs `if: %s`, want the chart group or code", want)
	}
	for _, id := range []string{"build-image", "build-test-provider", "test-kind"} {
		if got := ciJob(t, id).If; got != want {
			t.Errorf("%s runs `if: %s`, want chart-test's `if: %s`: a change of the chart alone is prose, and the kind test is what installs it", id, got, want)
		}
	}
}

// What the pod runs is the pull request's own image and never another: the tag the script deploys is the one
// both build jobs tagged, the tarball is never pushed, and a pod that does not find its image fails to start
// (pullPolicy Never) instead of pulling an older one by the same name.
func TestTheImagesTheKindTestDeploysAreTheOnesTheBuildsTagged(t *testing.T) {
	platform, provider := ciJob(t, "build-image"), ciJob(t, "build-test-provider")
	deployCommand, _ := ciJob(t, "test-kind").With["DEPLOY_COMMAND"].(string)

	if platform.With["PUSH"] != false {
		t.Errorf("build-image passes PUSH %v, want false: a pull request publishes nothing", platform.With["PUSH"])
	}
	for name, tag := range map[string]any{"build-image": platform.With["IMAGE_TAG"], "build-test-provider": provider.With["IMAGE_TAG"]} {
		if tag == nil || tag == "" {
			t.Fatalf("%s passes no IMAGE_TAG", name)
		}
	}
	if platform.With["IMAGE_TAG"] != provider.With["IMAGE_TAG"] {
		t.Errorf("the two builds tag %v and %v, want one tag", platform.With["IMAGE_TAG"], provider.With["IMAGE_TAG"])
	}
	tag := fmt.Sprint(platform.With["IMAGE_TAG"])
	for _, want := range []string{"E2E_PLATFORM_TAG=" + tag, "E2E_PROVIDER_IMAGE=" + fmt.Sprint(provider.With["IMAGE_NAME"]) + ":" + tag} {
		if !strings.Contains(deployCommand, want) {
			t.Errorf("test-kind's DEPLOY_COMMAND is %q, want it to name %q, as the build jobs tagged the images", deployCommand, want)
		}
	}

	root := repoRoot(t)
	var values struct {
		Image struct {
			PullPolicy string `yaml:"pullPolicy"`
		} `yaml:"image"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, kindDir+"/values.yaml")), &values); err != nil {
		t.Fatal(err)
	}
	if values.Image.PullPolicy != "Never" {
		t.Errorf("%s/values.yaml sets image.pullPolicy to %q, want Never: a missing image would be pulled from the registry", kindDir, values.Image.PullPolicy)
	}

	type container struct {
		Name       string `yaml:"name"`
		PullPolicy string `yaml:"imagePullPolicy"`
	}
	// The two Deployments run the image the build jobs tagged, the sign-in provider's and the CI forge's.
	for _, file := range []string{"oidc-test-provider.yaml", "ci-test-forge.yaml"} {
		decoder := yaml.NewDecoder(strings.NewReader(readFile(t, root, kindDir+"/"+file)))
		containers := 0
		for {
			var manifest struct {
				Spec struct {
					Template struct {
						Spec struct {
							InitContainers []container `yaml:"initContainers"`
							Containers     []container `yaml:"containers"`
						} `yaml:"spec"`
					} `yaml:"template"`
				} `yaml:"spec"`
			}
			if err := decoder.Decode(&manifest); err != nil {
				if err == io.EOF {
					break
				}
				t.Fatal(err)
			}
			for _, c := range slices.Concat(manifest.Spec.Template.Spec.InitContainers, manifest.Spec.Template.Spec.Containers) {
				containers++
				if c.PullPolicy != "Never" {
					t.Errorf("%s/%s: the container %q has imagePullPolicy %q, want Never", kindDir, file, c.Name, c.PullPolicy)
				}
			}
		}
		if containers == 0 {
			t.Errorf("%s/%s holds no container", kindDir, file)
		}
	}
}

// What bounds a deploy that hangs, and what a failed test shows, are the caller's own commands: the catalogue's
// workflow sets no timeout on its job, and prints the logs of pods that are not running only.
func TestTheKindJobBoundsTheDeployAndShowsThePodsWhenTheTestFails(t *testing.T) {
	kind := ciJob(t, "test-kind")
	deployCommand, _ := kind.With["DEPLOY_COMMAND"].(string)
	testCommand, _ := kind.With["TEST_COMMAND"].(string)

	if !regexp.MustCompile(`timeout -k \d+s \d+m ci/kind/deploy\.sh`).MatchString(deployCommand) {
		t.Errorf("test-kind's DEPLOY_COMMAND is %q, want the script run under `timeout -k <n>s <n>m`: the downloads it makes have no limit of their own, and a process that ignores the first signal is killed", deployCommand)
	}
	if !strings.Contains(testCommand, "ci/kind/logs.sh -") {
		t.Errorf("test-kind's TEST_COMMAND is %q, want it to print the pods' logs with `ci/kind/logs.sh -` when the test fails", testCommand)
	}
}

func TestLogsPrintsToStandardOutputForADash(t *testing.T) {
	bin := t.TempDir()
	kubectl := `#!/bin/sh
case "$1 $2" in
"config current-context") echo kind-chart-testing ;;
"get pods") echo "ns pod-a" ;;
*) if [ "$3" = "logs" ] || [ "$1 $3" = "--namespace logs" ]; then echo "A LINE OF POD-A'S LOG"; fi ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(kubectl), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(repoRoot(t), kindDir, "logs.sh"), "-")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Dir = t.TempDir()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("logs.sh - failed: %v\n%s", err, out)
	}

	if !strings.Contains(string(out), "A LINE OF POD-A'S LOG") || !strings.Contains(string(out), "pod-a") {
		t.Errorf("logs.sh - printed %q, want the pod's log on standard output", out)
	}
	if entries, _ := os.ReadDir(cmd.Dir); len(entries) != 0 {
		t.Errorf("logs.sh - wrote %d files under the working directory, want none: a dash is standard output", len(entries))
	}
}

// logsCopy is a repository of its own, holding a copy of ci/kind/logs.sh and an empty .tools, so that a test
// that lets the script remove and write a directory under .tools never touches the real one. It returns its root.
func logsCopy(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, filepath.FromSlash(kindDir))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "logs.sh"), []byte(readFile(t, repoRoot(t), kindDir+"/logs.sh")), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

// logsRun runs the copy of logs.sh under root, from root, with one argument, and kubectl replaced by a stub that
// logs its calls, says context is the current one and lists one pod with one line of log. It returns what the
// script exited with, what it printed on standard output and on standard error, and kubectl's calls, in order.
func logsRun(t *testing.T, root, context, arg string) (exit int, stdout, stderr string, calls []string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "calls")
	kubectl := `#!/bin/sh
echo "kubectl $*" >> "$STUB_LOG"
case "$1 $2" in
"config current-context")
  [ -n "$STUB_CONTEXT" ] || exit 1
  echo "$STUB_CONTEXT"
  ;;
"get pods") case "$*" in *--no-headers*) echo "ns pod-a" ;; *) echo "NAME READY" ;; esac ;;
"get events") echo "no events" ;;
"--namespace ns") echo "A LINE OF POD-A'S LOG" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(kubectl), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(root, filepath.FromSlash(kindDir), "logs.sh"), arg)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "STUB_LOG="+log, "STUB_CONTEXT="+context, "KUBECONFIG="+filepath.Join(bin, "none"))
	cmd.Dir = root
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		exitError, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running logs.sh: %v", err)
		}
		exit = exitError.ExitCode()
	}
	recorded, _ := os.ReadFile(log)
	for _, call := range strings.Split(strings.TrimSpace(string(recorded)), "\n") {
		if call != "" {
			calls = append(calls, call)
		}
	}
	return exit, out.String(), errOut.String(), calls
}

// earlierRun fills dir as a run of logs.sh before this one left it, and returns the file it wrote.
func earlierRun(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "pods.txt")
	if err := os.WriteFile(file, []byte("an earlier run's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// logs.sh reads the pods, the events and the logs of every namespace of the cluster it is run on, so, like deploy.sh,
// it reads nothing of a cluster but the two deploy.sh deploys into: another project's kind cluster is not its own.
func TestLogsReadsNothingOfAClusterThatIsNotOneOfItsTwo(t *testing.T) {
	for name, context := range map[string]string{
		"a kind cluster that is not its own": "kind-rta-lab",
		"a real cluster":                     "production",
		"no current context":                 "",
	} {
		t.Run(name, func(t *testing.T) {
			root := logsCopy(t)
			saved := filepath.Join(root, ".tools", "e2e-kind-logs")
			left := earlierRun(t, saved)

			for _, arg := range []string{"-", saved} {
				exit, stdout, stderr, calls := logsRun(t, root, context, arg)

				if exit == 0 {
					t.Errorf("logs.sh %s exited 0 on the context %q, want it refused", arg, context)
				}
				if !strings.Contains(stderr, "kind-quorum-platform-e2e") || !strings.Contains(stderr, "reads nothing") {
					t.Errorf("logs.sh %s said %q, want a sentence that names the clusters it reads and says it reads nothing", arg, stderr)
				}
				if want := []string{"kubectl config current-context"}; !slices.Equal(calls, want) {
					t.Errorf("logs.sh %s called kubectl with %q, want %q alone: nothing of the cluster may be read", arg, calls, want)
				}
				if stdout != "" {
					t.Errorf("logs.sh %s printed %q, want nothing", arg, stdout)
				}
			}
			if raw, err := os.ReadFile(left); err != nil || string(raw) != "an earlier run's\n" {
				t.Errorf("logs.sh removed or changed what an earlier run left in %s although it refused the cluster: %v", saved, err)
			}
		})
	}

	for _, context := range []string{"kind-quorum-platform-e2e", "kind-chart-testing"} {
		t.Run(context, func(t *testing.T) {
			exit, stdout, stderr, _ := logsRun(t, logsCopy(t), context, "-")
			if exit != 0 || !strings.Contains(stdout, "A LINE OF POD-A'S LOG") {
				t.Errorf("logs.sh - on %s exited %d and printed %q, %q, want the pod's log", context, exit, stdout, stderr)
			}
		})
	}
}

// With a directory, logs.sh removes it and writes the logs in it again, so the directory must be one under the
// repository's .tools, which git ignores: any other is refused before kubectl is called or anything removed.
func TestLogsRemovesNothingOutsideTheRepositorysTools(t *testing.T) {
	root := logsCopy(t)
	outside := t.TempDir()
	left := earlierRun(t, outside)

	for name, arg := range map[string]string{
		"a directory elsewhere":          outside,
		"the repository itself":          root,
		".tools itself":                  filepath.Join(root, ".tools"),
		"out of .tools by a parent step": filepath.Join(root, ".tools", "..", "ci"),
	} {
		exit, stdout, stderr, calls := logsRun(t, root, "kind-chart-testing", arg)

		if exit == 0 {
			t.Errorf("%s: logs.sh %s exited 0, want it refused", name, arg)
		}
		if !strings.Contains(stderr, ".tools") || !strings.Contains(stderr, "nothing outside it") {
			t.Errorf("%s: logs.sh %s said %q, want a sentence that names .tools and says it removes nothing outside it", name, arg, stderr)
		}
		if len(calls) != 0 || stdout != "" {
			t.Errorf("%s: logs.sh %s called kubectl with %q and printed %q, want nothing before it refused", name, arg, calls, stdout)
		}
	}
	if raw, err := os.ReadFile(left); err != nil || string(raw) != "an earlier run's\n" {
		t.Errorf("logs.sh removed or changed a directory outside .tools: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(kindDir), "logs.sh")); err != nil {
		t.Errorf("logs.sh removed the repository: %v", err)
	}

	// One under .tools, as make e2e-kind names it, is replaced by this run's logs.
	saved := filepath.Join(root, ".tools", "e2e-kind-logs")
	earlierRun(t, saved)
	if exit, _, stderr, _ := logsRun(t, root, "kind-quorum-platform-e2e", saved); exit != 0 {
		t.Fatalf("logs.sh %s exited %d: %s", saved, exit, stderr)
	}
	if raw, err := os.ReadFile(filepath.Join(saved, "ns.pod-a.log")); err != nil || !strings.Contains(string(raw), "A LINE OF POD-A'S LOG") {
		t.Errorf("logs.sh did not save the pod's log under %s: %q, %v", saved, raw, err)
	}
	if raw, err := os.ReadFile(filepath.Join(saved, "pods.txt")); err != nil || string(raw) == "an earlier run's\n" {
		t.Errorf("logs.sh did not replace what the earlier run left in %s: %q, %v", saved, raw, err)
	}
}

func TestTheTestProviderImageIsBuiltAndNeverPushed(t *testing.T) {
	provider := ciJob(t, "build-test-provider")

	if provider.With["PUSH"] != false {
		t.Errorf("build-test-provider passes PUSH %v, want false: no release ships the test provider", provider.With["PUSH"])
	}
	if provider.With["IMAGE_TARGET"] != "oidc-test-provider" {
		t.Errorf("build-test-provider builds the target %v, want oidc-test-provider", provider.With["IMAGE_TARGET"])
	}
	if provider.With["BUILD_AMD64"] != true || provider.With["BUILD_ARM64"] == true {
		t.Errorf("build-test-provider builds amd64 %v and arm64 %v, want amd64 alone: the kind runner is amd64", provider.With["BUILD_AMD64"], provider.With["BUILD_ARM64"])
	}
}

// servedManifest is what the stub of curl downloads, whatever it is asked for.
const servedManifest = "kind: CustomResourceDefinition\n"

// deployCopy is a repository of its own, holding a copy of ci/kind/deploy.sh and of versions.env with the Gateway API's file pinned at
// that hash. It returns its root.
func deployCopy(t *testing.T, hash string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(kindDir)), 0o755); err != nil {
		t.Fatal(err)
	}
	pins := regexp.MustCompile(`(?m)^GATEWAY_CRDS_SHA256=.*$`).ReplaceAllString(readFile(t, repoRoot(t), versionsFile), "GATEWAY_CRDS_SHA256="+hash)
	for file, content := range map[string]string{deployScript: readFile(t, repoRoot(t), deployScript), versionsFile: pins} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(file)), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// stubbed is stubbedAt with the repository's own script and pins.
func stubbed(t *testing.T, context string) (exit int, said string, calls []string) {
	t.Helper()
	return stubbedAt(t, repoRoot(t), context)
}

// stubbedAt runs the deploy.sh under root with every tool it could change a cluster with replaced by a stub that logs its call, and
// kubectl's current context said to be context. The stub of curl writes servedManifest where it is told to, and openssl's still
// hashes. It returns what the script exited with and said, and what the stubs were called with, in order.
func stubbedAt(t *testing.T, root, context string) (exit int, said string, calls []string) {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "calls")
	stub := `#!/bin/sh
echo "$(basename "$0") $*" >> "$STUB_LOG"
`
	openssl, err := exec.LookPath("openssl")
	if err != nil {
		t.Fatal("openssl is not on the PATH: deploy.sh needs it, and so does its test")
	}
	for tool, more := range map[string]string{
		"helm": "", "kind": "", "docker": "",
		"openssl": `if [ "$1" = dgst ]; then exec '` + openssl + `' "$@"; fi
`,
		"curl": `while [ $# -gt 0 ]; do
  if [ "$1" = --output ]; then printf '%s' "$STUB_SERVED" > "$2"; fi
  shift
done
`,
	} {
		if err := os.WriteFile(filepath.Join(bin, tool), []byte(stub+more), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	kubectl := stub + `if [ "$1 $2" = "config current-context" ]; then
  [ -n "$STUB_CONTEXT" ] || exit 1
  echo "$STUB_CONTEXT"
fi
`
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(kubectl), 0o700); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), "sh", filepath.Join(root, filepath.FromSlash(deployScript)))
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "STUB_LOG="+log, "STUB_CONTEXT="+context,
		"STUB_SERVED="+servedManifest, "KUBECONFIG="+filepath.Join(bin, "none"))
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		exitError, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("running %s: %v", deployScript, err)
		}
		exit = exitError.ExitCode()
	}
	recorded, _ := os.ReadFile(log)
	for _, call := range strings.Split(strings.TrimSpace(string(recorded)), "\n") {
		if call != "" {
			calls = append(calls, call)
		}
	}
	return exit, out.String(), calls
}

func TestDeployRefusesAClusterThatIsNotOneOfKindsBeforeItChangesAnything(t *testing.T) {
	for name, context := range map[string]string{
		"a real cluster":                     "production",
		"a kind cluster that is not its own": "kind-rta-lab",
		"no current context":                 "",
	} {
		t.Run(name, func(t *testing.T) {
			exit, said, calls := stubbed(t, context)

			if exit == 0 {
				t.Errorf("deploy.sh exited 0 on the context %q, want it refused", context)
			}
			if !strings.Contains(said, "kind-quorum-platform-e2e") || !strings.Contains(said, "changes nothing") {
				t.Errorf("deploy.sh said %q, want a sentence that names the kind clusters it deploys into and says it changed nothing", said)
			}
			if want := []string{"kubectl config current-context"}; !slices.Equal(calls, want) {
				t.Errorf("deploy.sh called %q before it refused, want %q alone: nothing may touch a cluster, a registry or a file first", calls, want)
			}
		})
	}
}

func TestDeployGoesOnOnTheTwoClustersItBelongsTo(t *testing.T) {
	for _, context := range []string{"kind-quorum-platform-e2e", "kind-chart-testing"} {
		t.Run(context, func(t *testing.T) {
			_, said, calls := stubbed(t, context)

			if len(calls) < 2 || !strings.Contains(strings.Join(calls, "\n"), "gateway-api") {
				t.Errorf("deploy.sh on the context %s called %q and said %q, want it past the refusal and applying the Gateway API's CRDs", context, calls, said)
			}
		})
	}
}

func TestDeployNeverTracesItsCommands(t *testing.T) {
	script := readFile(t, repoRoot(t), deployScript)
	if regexp.MustCompile(`(?m)^\s*set\s+-\w*x|set\s+-o\s+xtrace`).MatchString(script) {
		t.Errorf("%s turns tracing on: a traced script prints the commands that hold its secrets", deployScript)
	}
	if !strings.Contains(script, "umask 077") {
		t.Errorf("%s sets no umask 077: the key material it writes must be readable by its user alone", deployScript)
	}
}
