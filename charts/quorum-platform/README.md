# quorum-platform

![Version: 0.2.0](https://img.shields.io/badge/Version-0.2.0-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: 0.4.0](https://img.shields.io/badge/AppVersion-0.4.0-informational?style=flat-square)

Deploy quorum-platform, the server that reads the results of quorum, with CloudNativePG or an existing PostgreSQL.

## Requirements

Kubernetes: `>=1.29.0-0`

| Repository | Name | Version |
|------------|------|---------|
| oci://ghcr.io/cloudnative-pg/charts | cnpg(cluster) | 0.9.0 |

## `helm test`

Do not run `helm test` on a release of this chart: its one test is the CloudNativePG `cluster` chart's ping, a Job that reads the database owner's password from an environment variable and runs `alpine:3.17`, an image past its end of life, as root, which a namespace that enforces the `restricted` pod security level refuses.

## Values

### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| commonLabels | object | `{}` | Labels added to every object the chart renders. |
| enabled | bool | `true` | Master switch for the whole chart. When `false`, every template renders nothing: use it to keep a release registered with a deployment system without deploying anything. It does not turn off the CloudNativePG dependency, which has its own `cnpg.enabled`. |
| extraEnv | list | `[]` | Extra environment variables of the serve container, as Kubernetes writes them. One that reads a Secret is refused: a secret is a file, mounted, and named by a `_FILE` setting. |
| extraObjects | object | `{}` | Extra objects to render, a map of name to a manifest, either written as YAML or as a string that may use `tpl`. |
| fullnameOverride | string | `""` | String to fully override the names of the release's objects. |
| nameOverride | string | `""` | Provide a name in place of the chart's name. |
| podSecurityContext | object | `{"fsGroup":65532,"runAsGroup":65532,"runAsNonRoot":true,"runAsUser":65532,"seccompProfile":{"type":"RuntimeDefault"}}` | The pod's security context: no root, the nonroot user and group of the image, and the group a mounted Secret is readable by. A value that loosens it is refused: `runAsNonRoot` is `true`, `runAsUser` is not 0, and `seccompProfile.type` is `RuntimeDefault` or `Localhost`. |
| replicaCount | int | `2` | How many pods serve. There is no HorizontalPodAutoscaler in this release: two pods behind the disruption budget, and one autoscaler arrives with the runners' load. |
| resources | object | `{"limits":{"cpu":"500m","memory":"2Gi"},"requests":{"cpu":"50m","memory":"256Mi"}}` | The serve container's resources. `limits.memory` holds the most the platform does at once: at the default cap of 16 MiB, one result leaves about 167 MiB live while it is read, four are read at once at most, and the read keeps re-encoded copies beside it. Four of the heaviest, with two exports of the largest file and the audit trail's check, peaked at 1690 MiB. It grows with `config.maxResultBytes`: one result at a cap of 256 MiB takes about 2.6 GB, so whoever raises the cap raises this limit. The platform reads the limit at start and has Go collect harder from nine tenths of it, unless `extraEnv` sets `GOMEMLIMIT`; memory Go does not count that takes more than the last tenth, or a live heap over the limit, still ends in the kernel's kill. |
| securityContext | object | `{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]},"readOnlyRootFilesystem":true}` | Each container's security context: nothing is writable, nothing is gained, and no capability is kept. A value that loosens it is refused: `allowPrivilegeEscalation` is `false`, `readOnlyRootFilesystem` is `true`, `capabilities.drop` holds `ALL` and nothing is added. |

### BootstrapAdmin

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| bootstrapAdmin.subject | string | `""` | The subject at the issuer who becomes the first admin at their sign-in, while the organization has no admin of the issuer. Empty names nobody. |

### Cnpg

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| cnpg.enabled | bool | `true` | Whether CloudNativePG's `cluster` chart is rendered: the cluster, its database and the app's role. It is read with `database.mode`, which refuses a `cnpg` mode with this off and an `external` mode with it on. |
| cnpg.nameOverride | string | `"cnpg"` | Names the cluster `<release>-cnpg`, whose Services are `<release>-cnpg-rw` and `-ro`, its Secrets `<release>-cnpg-app` (the owner's password) and `<release>-cnpg-ca`. |

#### Cluster

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| cnpg.cluster.enableSuperuserAccess | bool | `false` | Whether the operator makes the `postgres` superuser reachable with a password. Nothing here needs it. |
| cnpg.cluster.initdb | object | `{"database":"quorum_platform","encoding":"UTF8","owner":"quorum_platform"}` | The database the cluster creates, UTF8 as the history's text digests rest on, and its owner, who migrates it. |
| cnpg.cluster.instances | int | `1` | One instance by default, which a deployment that needs failover raises. |
| cnpg.cluster.roles | list | `[{"ensure":"present","login":true,"name":"quorum_platform_app","passwordSecret":{"name":"quorum-platform-database-app"}}]` | The app's role, declared in the cluster's managed roles, with its password in the Secret `database.app.existingSecret` names. The role owns no table and holds no privilege beyond its login; the migrations grant it what it reads and writes. |

### Config

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| config.ciIssuers | list | `["https://token.actions.githubusercontent.com"]` | The CI issuers whose tokens the platform trusts, at most 4, each `https://` with no user, query or fragment (`http://` is for a forge on the loopback, in tests). A CI job exchanges its issuer's token for a submit token, and the platform checks the token against the keys the issuer publishes, which it fetches over HTTPS, through `HTTPS_PROXY` when `extraEnv` sets it. For CI, the issuers are the only addresses it reaches, and the chart's network policy has one rule for them, `networkPolicy.egress.ci` (the identity provider and an OTLP endpoint have rules of their own). The default is GitHub Actions'. An empty list trusts none and turns the exchange off: results arrive by upload, or from a terminal with a person's sign-in. |
| config.cspReportOnly | bool | `false` | Whether the web app's content security policy is sent as report-only, where a browser reports what it would refuse and refuses nothing. The platform's own default is `false` too: the policy is enforced. `true` is for debugging a page it breaks. |
| config.logFormat | string | `"json"` | The log's format: `json` or `text`. |
| config.logLevel | string | `"info"` | The log's level: `debug`, `info`, `warn` or `error`. |
| config.maxResultBytes | int | `16777216` | The largest result an upload may be, in bytes: 1048576 (1 MiB) to 268435456 (256 MiB). A result is read in memory, so raise `resources.limits.memory` with it. |
| config.organization | string | `"default"` | The organization's name, 1 to 100 printable characters. The init container writes it, and renames the organization when it changes. |
| config.publicUrl | string | `""` | Required. The origin people open, `https://` and a host with no path, such as `https://platform.example.com`. A request whose `Host` is not this one is refused, and the sign-in's callback is this origin's. |
| config.sessionIdle | string | `"1h"` | How long a session lives without a request: 5 minutes to 24 hours, and no longer than `config.sessionMax`. |
| config.sessionMax | string | `"12h"` | How long a session lives at most: `config.sessionIdle` to 7 days (`168h`). |
| config.storageEncrypted | string | `""` | `"true"` or `"false"`, as you state whether the volumes under the database are encrypted at rest. The platform cannot see it, so it says what it was told. Empty says it was told nothing. |

### Database

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| database.mode | string | `"cnpg"` | Where the data lives: `cnpg`, a PostgreSQL cluster CloudNativePG runs for this release (its operator must be installed in the cluster), or `external`, a PostgreSQL you run, described by `database.external` and `database.migrator`. Either way the database is UTF8, and the app connects as the role `quorum_platform_app`, which owns no table. |

#### App

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| database.app.existingSecret | string | `"quorum-platform-database-app"` | The Secret whose key `password` holds the app role's password, mounted in the serve container alone. With `cnpg`, it is a `kubernetes.io/basic-auth` Secret (keys `username`, which is `quorum_platform_app`, and `password`) that `cnpg.cluster.roles` names, so rename it in both places. |

#### External

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| database.external.caSecret.key | string | `"ca.crt"` | The Secret's key that holds the authority's certificate. |
| database.external.caSecret.name | string | `""` | A Secret holding the certificate authority the server's certificate chains to, beside the system's roots. Only the key below is mounted. Empty trusts the system's roots alone. |
| database.external.host | string | `""` | Required with `external`. The PostgreSQL server's address. |
| database.external.name | string | `"quorum_platform"` | The database's name. |
| database.external.peers | list | `[]` | The peers the pods may reach the server at, as NetworkPolicy peers (`ipBlock`, `podSelector`, `namespaceSelector`). Read with `external` when `networkPolicy.enabled` is true, and then an empty list leaves the pods, the init container's migration included, no way to the database. |
| database.external.port | int | `5432` | The server's port. |
| database.external.sslMode | string | `"verify-full"` | libpq's `sslmode`, which the platform reads from `PGSSLMODE`. `verify-full` checks the certificate and its name. |

#### Migrator

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| database.migrator.existingSecret | string | `""` | Required with `external`. The Secret whose key `password` holds the owner's password, mounted in the init container alone. With `cnpg` the owner's password is the one the operator writes in the Secret `<release>-cnpg-app`. |
| database.migrator.username | string | `"quorum_platform"` | The owner of the database, which migrates it and owns every table. With `cnpg` this is `cnpg.cluster.initdb.owner`, and this value is read only by `external`. |

### HttpRoute

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| httpRoute.annotations | object | `{}` | Annotations of the route. |
| httpRoute.enabled | bool | `false` | Whether to render an `HTTPRoute`. It is the Gateway API's alone: this chart renders no Ingress. |
| httpRoute.hostnames | list | `[]` | The route's hostnames. Empty is the host of `config.publicUrl`. |
| httpRoute.parentRefs | list | `[]` | Required when enabled. The Gateway the route attaches to, as `parentRefs` of the Gateway API. |

### Image

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| image.digest | string | `""` | The image's digest, `sha256:` and 64 hexadecimal characters. It wins over the tag: a tag can be moved, a digest cannot. |
| image.pullPolicy | string | `"IfNotPresent"` | The image's pull policy. |
| image.registry | string | `"ghcr.io"` | The registry the image is pulled from. |
| image.repository | string | `"this-is-tobi/quorum-platform"` | The image's repository, which holds the binary, its web app and nothing else. |
| image.tag | string | `""` | The image's tag. Empty is the chart's `appVersion`, the release the chart was published with. |

### Migrations

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| migrations.resources | object | `{"limits":{"cpu":"500m","memory":"256Mi"},"requests":{"cpu":"50m","memory":"64Mi"}}` | The init container's resources. It runs `migrate` once per pod start, and holds no result. |

### NetworkPolicy

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| networkPolicy.enabled | bool | `false` | Whether to render a `NetworkPolicy` that selects this release's pods. It denies what it does not name, so name the peers below: a route's Gateway in `ingressFrom`, your issuer's in `egress.oidc`. |
| networkPolicy.ingressFrom | list | `[]` | The peers that reach the app's port (8080), as NetworkPolicy peers: the Gateway's pods. With none, nothing reaches it. |
| networkPolicy.metricsFrom | list | `[]` | The peers that reach the internal port (9090), `/metrics` among them: Prometheus's pods. With none, nothing reaches it. |

#### Egress

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| networkPolicy.egress.ci | object | `{"peers":[],"port":443}` | The peers the pods reach the CI issuers' discovery documents and keys at, and the port they are reached on: the proxy's, when `HTTPS_PROXY` is set. It is `{peers, port}` where `egress.oidc` is a list of peers, since several issuers, or a proxy they all go through, share no one URL's port, which `egress.oidc` reads from the issuer's URL. With no peers, or with `config.ciIssuers` empty, no rule is rendered, and no CI token can be checked. |
| networkPolicy.egress.dns | bool | `true` | Whether the pods reach the cluster's DNS, port 53. |
| networkPolicy.egress.oidc | list | `[]` | The peers the pods reach the issuer at, on the port of the issuer's URL unless `egress.oidcPort` names another. With none, nobody can sign in. |
| networkPolicy.egress.oidcPort | string | `nil` | The port the issuer's peers listen on, when it is not the one of the issuer's URL. A NetworkPolicy matches the port of the pod that answers, so an issuer in the cluster behind a Service or a Gateway whose port differs from its pod's needs it, and so does a proxy that `HTTPS_PROXY` names in `extraEnv`. |
| networkPolicy.egress.otel | list | `[]` | The peers the pods reach the OTLP endpoint at, on the port of the endpoint's URL unless `egress.otelPort` names another. Read with `otel.endpoint`. |
| networkPolicy.egress.otelPort | string | `nil` | The port the OTLP endpoint's peers listen on, when it is not the one of the endpoint's URL, as for `egress.oidcPort`. |

### Oidc

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| oidc.clientId | string | `"quorum-platform"` | The confidential client's ID at the provider. |
| oidc.existingSecret | string | `""` | Required. The Secret whose key `client-secret` holds the client's secret. It is mounted as a file in the serve container alone. |
| oidc.issuer | string | `""` | Required. The OpenID Connect provider's issuer, such as `https://keycloak.example.com/realms/example`. A pod never listens on the loopback, so it never signs people in with the one-machine code: it signs them in through a provider. |
| oidc.stepUpACR | string | `""` | The `acr` a person's sign-in must be of before they change who can do what, one word of the provider's `acr_values_supported`, such as `gold`. Empty asks for a sign-in from the last 10 minutes and takes it of any strength. |

#### CaBundle

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| oidc.caBundle.configMap | string | `""` | A ConfigMap holding the PEM bundle the issuer's certificate may chain to, beside the system's roots, such as one trust-manager distributes. Empty trusts the system's roots alone. |
| oidc.caBundle.key | string | `"ca-bundle.crt"` | The ConfigMap's key that holds the bundle. |

### Otel

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| otel.endpoint | string | `""` | An OTLP/HTTP endpoint the traces are exported to, as `OTEL_EXPORTER_OTLP_ENDPOINT`. Empty exports nothing and opens no connection. |

### PodDisruptionBudget

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| podDisruptionBudget.enabled | bool | `true` | Whether to render a `PodDisruptionBudget`. |
| podDisruptionBudget.minAvailable | int | `1` | How many pods stay available during a voluntary disruption. |

### ServiceAccount

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| serviceAccount.annotations | object | `{}` | Annotations of the ServiceAccount. |
| serviceAccount.automountServiceAccountToken | bool | `false` | Whether the pods are given the ServiceAccount's token. Nothing in them calls the API server, so it stays false. |
| serviceAccount.create | bool | `true` | Whether to create a ServiceAccount for the pods. |
| serviceAccount.name | string | `""` | The ServiceAccount's name. Empty is the release's name. |

### ServiceMonitor

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| serviceMonitor.enabled | bool | `false` | Whether to render a `ServiceMonitor` that scrapes `/metrics` on the internal port. It needs the Prometheus Operator's CRDs. |
| serviceMonitor.interval | string | `"30s"` | The scrape interval. |
| serviceMonitor.labels | object | `{}` | Labels of the `ServiceMonitor`, such as the one your Prometheus selects by. |

### Session

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| session.existingSecret | string | `""` | Required. The Secret whose key `session-key` holds 32 random bytes in base64, which seal the tokens a session keeps. It is mounted as a file in the serve container alone. |

### Tls

#### General

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| tls.caConfigMap | string | `""` | A ConfigMap of the release's namespace whose key `ca.crt` holds the trust bundle the Gateway checks the pod's certificate against, such as one trust-manager distributes. Empty names the certificate's own Secret in the `BackendTLSPolicy`, a reference the Gateway API leaves to each implementation. The policy needs the Gateway API's CRDs at v1.4.0 or later. |
| tls.enabled | bool | `true` | Whether the app's port serves TLS, so the hop from the Gateway to the pod is encrypted too. When true, the chart requires a certificate: `tls.certManager.issuerRef` or `tls.existingSecret`. |
| tls.existingSecret | string | `""` | A `kubernetes.io/tls` Secret of your own, instead of a Certificate: it must be valid for `<service>.<namespace>.svc`. The pod reads it again when its files change. |

#### CertManager

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| tls.certManager.issuerRef.kind | string | `"ClusterIssuer"` | `Issuer` or `ClusterIssuer`. With a name, the chart renders a `Certificate` for `<service>.<namespace>.svc` and its shorter names, which cert-manager writes in the Secret `<release>-tls`. |
| tls.certManager.issuerRef.name | string | `""` | The issuer's name. Empty renders no Certificate. |

## Maintainers

| Name | Email | Url |
| ---- | ------ | --- |
| this-is-tobi |  | <https://this-is-tobi.com> |

## Sources

**Homepage:** <https://github.com/this-is-tobi/quorum-platform>

**Source code:**

* <https://github.com/this-is-tobi/quorum-platform>

----------------------------------------------
Autogenerated from chart metadata using [helm-docs v1.14.2](https://github.com/norwoodj/helm-docs/releases/v1.14.2)
