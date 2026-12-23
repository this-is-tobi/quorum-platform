#!/bin/sh
# Installs the platform's chart on a kind cluster, with what it needs there: the Gateway API's CRDs, the
# CloudNativePG operator, the test OIDC provider, the CI forge whose tokens the platform trusts and the throwaway
# secrets and certificates that tie them together.
# `make e2e-kind` runs it on the cluster it creates, and CI's test-kind job on the one the catalogue's workflow does;
# test/e2e then tests what it made.
#
# It changes nothing unless the current kubectl context is one of those two clusters', and it reads its settings from
# the environment (all optional):
#   E2E_PLATFORM_TAG      the tag of ghcr.io/this-is-tobi/quorum-platform the node holds (default e2e)
#   E2E_PROVIDER_IMAGE    the test provider's image, as the node holds it, which the CI forge runs too
#                         (default ghcr.io/this-is-tobi/quorum-platform-oidc-test-provider:e2e)
#
# It can be run again on a cluster it ran on: it deletes its namespace first, and with it the database and every
# secret it made, then makes them anew. The Gateway API's CRDs and the operator are applied again, which changes
# nothing when they are as pinned. Every secret is made here, at run time, under a temporary directory that is
# removed when the script ends; none is written to a file of the repository, printed or put on a command line, and
# the throwaway authority's private key never enters the cluster: only its certificate does.
set -eu
# pipefail is not POSIX: use it where this shell has it.
# shellcheck disable=SC3040
(set -o pipefail) 2>/dev/null && set -o pipefail
umask 077

here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)

# What test/e2e names too: a rename is made there as well.
namespace=quorum-platform-e2e
release=quorum-platform
provider=oidc-test-provider
forge=ci-test-forge

# The clusters this script deploys into: the one `make e2e-kind` creates, and the one the catalogue's workflow does.
# A name that merely starts with kind- would also be a cluster of somebody else's, such as another project's.
clusters="kind-quorum-platform-e2e kind-chart-testing"

platform_tag=${E2E_PLATFORM_TAG:-e2e}
provider_image=${E2E_PROVIDER_IMAGE:-ghcr.io/this-is-tobi/quorum-platform-oidc-test-provider:e2e}

say() { printf '%s\n' "deploy.sh: $*"; }
die() {
  printf '%s\n' "deploy.sh: $*" >&2
  exit 1
}

# Refuse any cluster that is not kind's, before anything is read or changed: a wrong KUBECONFIG must never
# install into a real cluster.
context=$(kubectl config current-context 2>/dev/null || true)
allowed=no
for cluster in $clusters; do
  if [ "$context" = "$cluster" ]; then
    allowed=yes
  fi
done
[ "$allowed" = yes ] ||
  die "the current kubectl context is '${context:-none}', which is not one of the kind clusters this script deploys into ($clusters). It changes nothing in it; run make e2e-kind, which creates its own cluster and its own kubeconfig."

# shellcheck source=versions.env
. "$here/versions.env"

for tool in kubectl helm openssl curl; do
  command -v "$tool" >/dev/null 2>&1 || die "$tool is not on the PATH"
done

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' INT TERM

# The Gateway API's CRDs, the standard channel: the chart's HTTPRoute and BackendTLSPolicy are objects of them. No
# Gateway controller runs in kind, so the objects are accepted by the API server and served by nothing. The file is
# the one whose hash versions.env pins, or nothing is applied: a release's file can be replaced under its name.
say "applying the Gateway API $GATEWAY_API_VERSION's standard channel"
curl --fail --silent --show-error --location --proto '=https' --retry 3 --max-time 120 --output "$work/gateway-api.yaml" \
  "https://github.com/kubernetes-sigs/gateway-api/releases/download/$GATEWAY_API_VERSION/standard-install.yaml"
hash=$(openssl dgst -sha256 -r "$work/gateway-api.yaml" | cut -d ' ' -f 1)
[ "$hash" = "$GATEWAY_CRDS_SHA256" ] ||
  die "the Gateway API's file has the SHA-256 $hash, and GATEWAY_CRDS_SHA256 in ci/kind/versions.env is $GATEWAY_CRDS_SHA256: nothing of it was applied"
kubectl apply --server-side --filename "$work/gateway-api.yaml" >/dev/null
kubectl wait --for=condition=Established --timeout=60s \
  crd/httproutes.gateway.networking.k8s.io crd/backendtlspolicies.gateway.networking.k8s.io >/dev/null

# The CloudNativePG operator, which the chart's database is a Cluster of.
say "installing the CloudNativePG operator, chart $CNPG_OPERATOR_CHART_VERSION"
helm upgrade --install --wait --timeout 5m --namespace cnpg-system --create-namespace \
  cnpg oci://ghcr.io/cloudnative-pg/charts/cloudnative-pg --version "$CNPG_OPERATOR_CHART_VERSION" >/dev/null

# The namespace from nothing, enforcing the restricted pod security level the chart's pods must pass.
if kubectl get namespace "$namespace" >/dev/null 2>&1; then
  say "deleting the namespace $namespace of an earlier run"
  kubectl delete namespace "$namespace" --wait=true --timeout=5m >/dev/null
fi
kubectl create namespace "$namespace" >/dev/null
kubectl label namespace "$namespace" \
  pod-security.kubernetes.io/enforce=restricted \
  pod-security.kubernetes.io/audit=restricted \
  pod-security.kubernetes.io/warn=restricted >/dev/null

# A private key and a certificate for a list of DNS names, issued by the throwaway authority: issue <file> <name>....
issue() {
  file=$1
  shift
  names=$(printf 'DNS:%s,' "$@")
  openssl ecparam -name prime256v1 -genkey -noout -out "$work/$file.key"
  openssl req -new -key "$work/$file.key" -subj "/CN=$1" -out "$work/$file.csr"
  printf '%s\n' \
    "basicConstraints=critical,CA:FALSE" \
    "keyUsage=critical,digitalSignature" \
    "extendedKeyUsage=serverAuth" \
    "subjectAltName=${names%,}" >"$work/$file.ext"
  openssl x509 -req -in "$work/$file.csr" -CA "$work/ca.crt" -CAkey "$work/ca.key" -CAcreateserial \
    -days 3 -extfile "$work/$file.ext" -out "$work/$file.crt" 2>/dev/null
}

# A random value in a file, without the newline a Secret's key would carry: random <file> <hex|base64> <bytes>.
random() {
  openssl rand "-$2" "$3" | tr -d '\n' >"$work/$1"
}

# The throwaway authority, which issues the certificate of the test provider, of the CI forge and of the platform's pod,
# and is trusted by the platform (oidc.caBundle, which its fetches of the CI issuers' keys read too) and by the
# Gateway's policy (tls.caConfigMap) alike. Its key stays in $work.
say "making the throwaway authority and the certificates"
openssl ecparam -name prime256v1 -genkey -noout -out "$work/ca.key"
printf '%s\n' \
  "[req]" "distinguished_name=name" "x509_extensions=authority" "prompt=no" \
  "[name]" "CN=quorum-platform kind test authority" \
  "[authority]" "basicConstraints=critical,CA:TRUE,pathlen:0" "keyUsage=critical,keyCertSign,cRLSign" \
  "subjectKeyIdentifier=hash" >"$work/ca.cnf"
openssl req -x509 -new -key "$work/ca.key" -config "$work/ca.cnf" -days 3 -out "$work/ca.crt"

# The platform's certificate is for the Service's name, first, which the Gateway's policy checks, and its shorter ones.
issue platform "$release.$namespace.svc" "$release" "$release.$namespace" "$release.$namespace.svc.cluster.local"
issue provider "$provider.$namespace.svc" "$provider" "$provider.$namespace" "$provider.$namespace.svc.cluster.local"
issue forge "$forge.$namespace.svc" "$forge" "$forge.$namespace" "$forge.$namespace.svc.cluster.local"

# The secrets: the OIDC client's, which the platform and the provider both read; the key that seals the sessions, 32
# random bytes in base64; the app role's password; and the forge's own: a client secret, which its command asks for, and
# the request token a job asks it for a token with, which the test reads, as a job of a CI is given its own.
random client-secret hex 24
random session-key base64 32
random app-password hex 24
random forge-client-secret hex 24
random forge-request-token hex 24

say "making the secrets of the namespace"
kubectl --namespace "$namespace" create secret tls "$release-tls" --cert="$work/platform.crt" --key="$work/platform.key" >/dev/null
kubectl --namespace "$namespace" create secret tls "$provider-tls" --cert="$work/provider.crt" --key="$work/provider.key" >/dev/null
kubectl --namespace "$namespace" create secret tls "$forge-tls" --cert="$work/forge.crt" --key="$work/forge.key" >/dev/null
kubectl --namespace "$namespace" create secret generic "$forge" \
  --from-file=client-secret="$work/forge-client-secret" --from-file=request-token="$work/forge-request-token" >/dev/null
kubectl --namespace "$namespace" create secret generic "$release-oidc" --from-file=client-secret="$work/client-secret" >/dev/null
kubectl --namespace "$namespace" create secret generic "$release-session" --from-file=session-key="$work/session-key" >/dev/null
kubectl --namespace "$namespace" create secret generic "$release-database-app" --type=kubernetes.io/basic-auth \
  --from-literal=username=quorum_platform_app --from-file=password="$work/app-password" >/dev/null
kubectl --namespace "$namespace" create configmap e2e-ca --from-file=ca.crt="$work/ca.crt" >/dev/null

# What each part says when it is not ready, for whoever reads the log of a run that failed.
report() {
  kubectl --namespace "$namespace" get pods,events 2>&1 | tail -n 40 || true
  for pod in $(kubectl --namespace "$namespace" get pods --output name 2>/dev/null); do
    printf '%s\n' "--- $pod ---"
    kubectl --namespace "$namespace" logs "$pod" --all-containers --tail=15 2>&1 || true
  done
}

# The test OIDC provider, over TLS, with the same client secret as the platform.
say "starting the test OIDC provider"
sed "s|@PROVIDER_IMAGE@|$provider_image|" "$here/oidc-test-provider.yaml" | kubectl --namespace "$namespace" apply --filename - >/dev/null
kubectl --namespace "$namespace" rollout status "deployment/$provider" --timeout=3m ||
  {
    report
    die "the test provider is not ready"
  }

# The CI forge, a Deployment of its own whose tokens the platform trusts as a CI issuer. The chart's network policy
# opens the platform to its pods through egress.ci alone (values.yaml), so it is up before the chart is.
say "starting the test CI forge"
sed "s|@PROVIDER_IMAGE@|$provider_image|" "$here/$forge.yaml" | kubectl --namespace "$namespace" apply --filename - >/dev/null
kubectl --namespace "$namespace" rollout status "deployment/$forge" --timeout=3m ||
  {
    report
    die "the test CI forge is not ready"
  }

# The chart's dependency, fetched when its archive is missing, as make chart-deps does.
set -- "$root"/charts/quorum-platform/charts/cluster-*.tgz
if [ ! -e "$1" ]; then
  helm dependency build "$root/charts/quorum-platform" >/dev/null
fi

# The chart, with the image the run built or loaded. --wait ends when the pods are ready: the init container migrates
# the database once the CloudNativePG cluster answers, so the first minutes show it restarting, which is no defect.
say "installing the chart, image tag $platform_tag"
helm upgrade --install --namespace "$namespace" --values "$here/values.yaml" --set "image.tag=$platform_tag" \
  --wait --timeout 10m "$release" "$root/charts/quorum-platform" >/dev/null ||
  {
    report
    die "the chart's pods are not ready"
  }

say "deployed: the namespace $namespace holds the release $release, its database, the test provider and the test CI forge"
