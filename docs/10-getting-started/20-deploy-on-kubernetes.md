# Deploy on Kubernetes

On a cluster the platform signs people in through your OpenID Connect provider, and never on its own: a pod is reached from the network, and the one-time code of a single machine is for a console nobody else can read. This page starts on the provider's side, with the Keycloak client the platform signs in through and the two secrets it reads. The chart that deploys the platform, and its database, follow, with what each start does.

## The Keycloak client

In the realm people sign in to, create a client: `Clients`, then `Create client`.

| Setting | Value | Why |
| --- | --- | --- |
| Client type | `OpenID Connect` | |
| Client ID | `quorum-platform` | The default of `QUORUM_PLATFORM_OIDC_CLIENT_ID` |
| Client authentication | On | The client is confidential: the platform holds its secret, and the browser never holds a token |
| Authentication flow | `Standard flow` alone | The authorization code flow. Direct access grants, the implicit flow, service accounts, the device grant and CIBA stay off |
| PKCE method | `S256` | Under `Advanced`, the setting `Proof Key for Code Exchange Code Challenge Method`. The platform refuses to start against a provider that does not state S256 |
| Valid redirect URIs | `https://platform.example.com/auth/callback` | Exactly this one: no wildcard, no other path |
| Valid post logout redirect URIs | `https://platform.example.com/` | Where Keycloak sends a person who signed out |
| Web origins | none | The platform's page never calls Keycloak, so no origin may |

Under `Credentials`, the client authenticator is `Client Id and Secret`, which the platform sends as HTTP Basic. Copy the secret: it is the first of the two below.

Then in `Realm settings`, `Tokens`, under the refresh tokens:

| Setting | Value |
| --- | --- |
| Revoke Refresh Token | On |
| Refresh Token Max Reuse | `0` |

A refresh token is then used once. The platform keeps the one each refresh rotates in, and a copy presented a second time ends that sign-in at Keycloak. The access token's lifespan, 5 minutes by default, is the longest a person disabled at Keycloak stays signed in to the platform: the platform asks Keycloak again each time the access token expires.

The issuer is the realm's address, `https://keycloak.example.com/realms/example`, which `QUORUM_PLATFORM_OIDC_ISSUER` names exactly. A Keycloak whose certificate chains to a cluster's own CA is reached through a PEM bundle, such as trust-manager distributes: put it in a ConfigMap of the platform's namespace and name it in the chart's `oidc.caBundle.configMap`, with the key that holds it in `oidc.caBundle.key`, `ca-bundle.crt` unless you say otherwise. The ConfigMap that `tls.caConfigMap` names [below](#tls-to-the-pod) can serve both, with `oidc.caBundle.key: ca.crt`. Outside the chart the setting is `QUORUM_PLATFORM_OIDC_CA_FILE`. Without it the platform does not become ready, and its log says `certificate signed by unknown authority`.

### The step-up

Before a person changes who can do what, the platform has Keycloak sign them in again: [confirming it is you](../30-security/30-sign-in.md#confirming-it-is-you). This section was checked against the documentation of Keycloak 26.8.4.

**A recent sign-in needs nothing more than Keycloak's defaults,** which are two client scopes, `basic` and `acr`, both of the kind `Default` under the client's `Client scopes`. `basic` puts `auth_time`, when the person signed in, in the token, and `acr` how strongly. When a person is told `Your identity provider did not say when you signed in`, look at `basic` first: Keycloak adds it to every client since its release 25, except in a realm that had a client scope of that name already. There, add the mapper of `auth_time` to one of the client's scopes yourself.

**To ask for a strength as well,** such as a security key, give the sign-in a second level, which Keycloak asks for only when a client wants it:

1. In `Authentication`, make a browser flow with two sub-flows, each `Conditional` and each beginning with the condition `Conditional - Level Of Authentication`, set to `Required`. The first is of level `1` and asks for the password. The second is of level `2` and asks for what you choose, `WebAuthn Authenticator` for one. Keycloak's guide builds this flow step by step, under [Creating a browser login flow with step-up mechanism](https://www.keycloak.org/docs/latest/server_admin/index.html#_step-up-flow).
2. Set the second condition's `Max Age` to `0`: the level then holds for the one sign-in that reached it, so Keycloak asks for the key each time.
3. Bind the flow as the realm's browser flow.
4. To name the level by a word, map the word to its number in the realm's general settings, under the ACR to LoA mapping: `gold` to `2`.
5. Set the chart's `oidc.stepUpACR` to the word, or to the number when you mapped none. Outside the chart it is `QUORUM_PLATFORM_OIDC_STEP_UP_ACR`.

The platform asks for that level as one the sign-in must be of, and checks the token that comes back. A person who cannot reach it ends on an error page of Keycloak's own, and not on the platform's: they go back with the browser, still signed in, and nothing was changed. What Keycloak does with a person who has no key yet is your flow's to decide, so have your admins register theirs before you set the strength.

## The two secrets

The platform reads the client's secret and its session key from files, each mounted from a Secret, and never from the environment. A pod mounts the Secrets of its own namespace alone, so each is made in the namespace the chart is installed in, `quorum-platform` on this page:

```bash
kubectl create namespace quorum-platform
# The client's secret, as Keycloak shows it under Credentials, written to a file first.
kubectl create secret generic quorum-platform-oidc --namespace quorum-platform --from-file=client-secret=./client-secret
# 32 random bytes in base64: they seal the tokens each session keeps.
openssl rand -base64 32 > session-key
kubectl create secret generic quorum-platform-session --namespace quorum-platform --from-file=session-key=./session-key
rm client-secret session-key
```

`QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE` and `QUORUM_PLATFORM_SESSION_KEY_FILE` name the mounted files. The white space around what a file holds, such as the line break `echo` writes at its end, is not part of it. Both are checked before the platform binds a port: an empty secret, or a key that is not 32 bytes in base64, is refused with every other setting it refuses. A new session key signs everyone out, as [a new session key](../30-security/30-sign-in.md#a-new-session-key) says.

## The database

The platform keeps its data in PostgreSQL, in a database that is UTF8, because the history's text digests rest on that encoding. `database.mode` says where it lives, and either way two roles reach it. The owner, `quorum_platform`, migrates the database and owns every table; it is read by the init container alone. The app role, `quorum_platform_app`, owns nothing: the migrations grant it what it reads and writes, and it is read by the serve container alone.

**With CloudNativePG** (`database.mode: cnpg`, the default), the chart renders a PostgreSQL cluster named `<release>-cnpg` through the operator's `cluster` chart. The operator must be installed in the cluster, and it writes the owner's password in the Secret `<release>-cnpg-app`. The app role's password is yours to give: a `kubernetes.io/basic-auth` Secret that the cluster's managed role names, labelled so that the operator reads it again when it changes.

```bash
openssl rand -base64 24 | tr -d '\n' > app-password
kubectl create secret generic quorum-platform-database-app --namespace quorum-platform --type=kubernetes.io/basic-auth \
  --from-literal=username=quorum_platform_app --from-file=password=./app-password
kubectl label secret quorum-platform-database-app --namespace quorum-platform cnpg.io/reload=true
rm app-password
```

The Secret is named twice, by `database.app.existingSecret`, which the app reads, and by the role the cluster manages, in `cnpg.cluster.roles`: Helm does not template a dependency's values from the chart's own, so a Secret under another name is named in both. The chart refuses to install when the two differ, with `cnpg.cluster.roles must declare quorum_platform_app with passwordSecret.name equal to database.app.existingSecret`. Helm replaces a list whole, so the role is written out in full:

```yaml
database:
  app:
    existingSecret: platform-app-password
cnpg:
  cluster:
    roles:
      - name: quorum_platform_app
        ensure: present
        login: true
        passwordSecret:
          name: platform-app-password
```

The cluster is one instance by default, `cnpg.cluster.instances: 1`, and the node it runs on cannot be drained as it is: [taking a node down](#taking-a-node-down) says what to do before.

**With a PostgreSQL you run** (`database.mode: external`, and `cnpg.enabled: false`), create the two roles and the database, then give each role a password with `\password` in `psql`, so that none is written in a statement or in the history:

```sql
CREATE ROLE quorum_platform LOGIN;
CREATE ROLE quorum_platform_app LOGIN;
CREATE DATABASE quorum_platform OWNER quorum_platform ENCODING 'UTF8' TEMPLATE template0;
```

The owner's password goes in a Secret of the namespace whose key is `password`, named by `database.migrator.existingSecret`, and the app role's in the one `database.app.existingSecret` names. `database.external` holds the server's `host`, `port`, `name` and `sslMode`, which is `verify-full` unless you say otherwise; a server whose certificate chains to your own authority is reached through `database.external.caSecret`.

## The chart

The chart is published as an OCI artifact, next to the image, and signed and attested with it. Write the values that are yours, which are the ones the chart refuses to start without:

```yaml
config:
  publicUrl: https://platform.example.com
oidc:
  issuer: https://keycloak.example.com/realms/example
  existingSecret: quorum-platform-oidc
session:
  existingSecret: quorum-platform-session
bootstrapAdmin:
  subject: 00000000-0000-4000-8000-000000000000
httpRoute:
  enabled: true
  parentRefs:
    - name: gateway
      namespace: gateway-system
tls:
  certManager:
    issuerRef:
      kind: ClusterIssuer
      name: cluster-ca
  # A ConfigMap of the namespace whose key ca.crt holds the PEM bundle of the authority cluster-ca issues from.
  caConfigMap: cluster-ca-bundle
```

```bash
helm show chart oci://ghcr.io/this-is-tobi/charts/quorum-platform | grep '^version:'
helm install quorum-platform oci://ghcr.io/this-is-tobi/charts/quorum-platform \
  --version <version> --namespace quorum-platform --values values.yaml
```

The first command prints the `version` line of the newest chart, and that version is the one to write in place of `<version>`. The version is pinned on purpose, so that a re-run of the install gets the same chart and never one that moved by itself. The chart has a version of its own, which is not the platform's.

Do not run `helm test` on the release: its one test is the CloudNativePG `cluster` chart's ping, a Job that reads the database owner's password from an environment variable and runs `alpine:3.17`, an image past its end of life, as root, which a namespace that enforces the `restricted` pod security level refuses.

A value the chart cannot start without is refused when you install, with a sentence that says what to set: the public address, the issuer, the two Secrets, the Gateway the route attaches to. The chart's own README lists every value.

- **The public address.** `config.publicUrl` is the origin people open, `https://` and a host with no path. A request whose `Host` is another is refused, and the sign-in's callback is this origin's: it is the address in the Keycloak client's redirect URI.
- **The route.** The chart routes through the Gateway API alone, with an `HTTPRoute` that attaches to the Gateway `httpRoute.parentRefs` names. It renders no Ingress.
- **No `Authorization` header.** A request to the API that carries one is read by it alone, and a route that takes no submit token refuses it with a 401, the sign-out included: only the upload takes one, from a CI job. So a Gateway, a proxy or a filter in front of the platform must not add an `Authorization` header to a request, nor forward a person's, or the platform refuses every call of that person.
- **TLS to the pod.** The app's port serves TLS by default, so the hop from the Gateway to the pod is encrypted as well, and the Gateway checks the pod's certificate: [the next section](#tls-to-the-pod) says how.
- **The Secrets.** Each one is mounted as a file in the container that reads it, and in no other: the OIDC client's secret and the session key in the serve container, the owner's password in the init container. `extraEnv` refuses an entry that reads a Secret.
- **The network.** `networkPolicy.enabled` renders a policy that denies what it does not name: the peers of the Gateway in `ingressFrom`, of your issuer in `egress.oidc`, of the CI issuers in `egress.ci` (below), and, with `external`, of the server in `database.external.peers`. With `external`, an empty `database.external.peers` leaves the pods no way to the database, the init container's migration included, so the migration cannot run and no pod becomes ready. With CloudNativePG the policy names the cluster's own pods, and nothing is to be set. The issuer's peers, and an OTLP endpoint's in `egress.otel`, are reached on the port of the issuer's or the endpoint's URL. A NetworkPolicy matches the port the peer's pod listens on, which a Service, a Gateway or a proxy in front of it may not share: name that one in `egress.oidcPort`, or in `egress.otelPort`. A Keycloak whose Service listens on 443 and whose pod listens on 8443 is `oidcPort: 8443`.
- **The CI issuers.** `config.ciIssuers` lists the issuers whose tokens the platform trusts, at most 4: by default GitHub Actions' issuer, `https://token.actions.githubusercontent.com`. An empty list trusts none and turns the exchange off, so that results arrive by upload, or from a terminal with a person's sign-in. To verify a CI token the platform fetches its issuer's discovery document and keys over HTTPS, from each issuer `QUORUM_PLATFORM_CI_ISSUERS` names, by default `token.actions.githubusercontent.com`. For CI, those issuers are the only addresses it reaches, and for GitHub Actions they are outside your network: the chart's network policy has one rule for them, `egress.ci`, which names the issuers' addresses (their pods, for one in the cluster) or, with `HTTPS_PROXY`, the proxy they go through. The identity provider and an OTLP endpoint have rules of their own, `egress.oidc` and `egress.otel`. The platform sends nothing of the token or the result to an issuer. `networkPolicy.egress.ci` is `peers`, as NetworkPolicy peers, and `port`, which is 443: it is an object where `egress.oidc` is a list, since several issuers, or a proxy that `HTTPS_PROXY` (set in `extraEnv`) sends them through, share no one URL's port, and a proxy listening on 3128 is `port: 3128`. With no `peers`, or with `config.ciIssuers` empty, the policy opens nothing for CI, and no CI token can be checked.
- **A runner in the cluster.** A self-hosted runner that runs in the cluster submits to the platform's public address, the one `config.publicUrl` names, and not to the Service's name: that address is the audience of the token the runner asks its CI for, and the platform refuses a token for any other with `token.audience`, as it refuses a request whose `Host` is another. The runner's pod must therefore resolve the public name and reach the Gateway, whose pods are the ones `ingressFrom` admits to the app's port. If its namespace has a network policy of its own, that policy opens the runner to the Gateway, to the CI's token endpoint (for GitHub Actions, the address `ACTIONS_ID_TOKEN_REQUEST_URL` names), and, where the runner sends its requests through a proxy, to the proxy: `quorum-runner` sends them with Go's default transport, which reads `HTTPS_PROXY` and `NO_PROXY`. [Results from CI](../20-using/25-results-from-ci.md#run-it) says how the command runs.

## TLS to the pod

TLS does not end at the Gateway: the Gateway connects to the pod's app port over TLS and checks its certificate, so the hop that carries a session's cookie is encrypted as well. The internal port, `/livez`, `/readyz` and `/metrics`, is plaintext and is never routed.

- **The certificate.** `tls.enabled` is `true` by default, and the chart then sets `QUORUM_PLATFORM_TLS_CERT_FILE` and `QUORUM_PLATFORM_TLS_KEY_FILE` to the pair it mounts. You give the pair one way: cert-manager issues it (`tls.certManager.issuerRef`), for the Service's name `<service>.<namespace>.svc`, or it is a `kubernetes.io/tls` Secret of your own (`tls.existingSecret`), valid for that name. The chart refuses to install with both and with neither. The pod reads the pair again when its files change, at most once a minute, so a certificate rotated in place needs no restart.
- **What the Gateway checks it against.** With `httpRoute.enabled`, the chart renders a `BackendTLSPolicy` for the Service's `http` port, which names the Service's host and the authority the Gateway trusts. **Name that authority in a ConfigMap:** `tls.caConfigMap` is the name of one in the platform's namespace, whose key `ca.crt` holds the PEM bundle of the authority that issued the pod's certificate. That is the one reference Gateway API gives Core support in a `BackendTLSPolicy`: a single ConfigMap, with the bundle in a key named `ca.crt`.
- **Left empty, `tls.caConfigMap` names a Secret,** the certificate's own, and that is not Core: the Gateway API leaves every kind of reference but a ConfigMap to the implementation. Whether your Gateway reads a Secret there is your Gateway's to say, and one that does not marks the reference invalid, `InvalidKind`, and fails the connections that use it with a 5xx. Set `tls.caConfigMap` unless your Gateway's documentation says it reads a Secret. A ConfigMap with no `ca.crt` is an invalid reference too.
- **The Gateway API's version.** `BackendTLSPolicy` is `gateway.networking.k8s.io/v1`, which the chart renders. The standard channel of Gateway API v1.7.0, the release the kind test installs, serves it at `v1`, which is also the version it stores. The CRD still lists `v1alpha3`, marked deprecated, and no longer serves it. A cluster whose Gateway API CRDs are older than v1.4.0, the first release whose standard channel serves the policy at `v1`, cannot take it.
- **Without a certificate** (`tls.enabled: false`), the app's port is plaintext, the chart renders no policy, and the Gateway speaks plaintext to the pod. That is allowed, and it is said: the platform page's `transport` line then reads `TLS ends in front of the platform: the hop to the pod is plaintext`, and with the certificate it reads `TLS to the pod, certificate for <service>.<namespace>.svc, expires <date>`, which the kind test checks. [The configuration page](../20-using/40-configuration.md#the-two-ports-and-tls-to-the-pod) has the three states the line can take.

## What a start does

Each pod migrates the database in an init container, then serves. The init container waits up to 5 minutes for the database, which a new CloudNativePG cluster needs a moment to create; the serve container fails at once when a setting is wrong or the database refuses it, a wrong password for one.

**A database that does not answer is waited for,** a minute, so that a container which restarts while the database fails over does not fail with it. The log says `waiting for the database` at first and then every ten seconds, with what the last try was told, and the pod is alive and not ready meanwhile. `QUORUM_PLATFORM_DATABASE_WAIT`, in `extraEnv`, sets another time; the chart's startup probe gives a container 5 minutes to be ready, so a longer wait is cut there.

The first sign-in is the one `bootstrapAdmin.subject` names: while the organization has no admin of the issuer, that person becomes the first admin when they sign in, and [your first upload](./30-your-first-upload.md) starts there.

## Taking a node down

A drain moves the platform's own pods with nothing to do: there are two, and their disruption budget has one stay while the other starts elsewhere.

**With one database instance, its node cannot be drained.** CloudNativePG keeps a disruption budget on the primary, and with no second instance to hand it over to, `kubectl drain` waits for as long as it runs. There are two ways, both of the release's values:

- **A second instance,** `cnpg.cluster.instances: 2`, for good or for the time of the maintenance. The operator hands the primary over to the other node before the drain goes on, and people see a moment of errors. It takes a second volume of the same size.
- **No budget for the time of the maintenance,** `cnpg.cluster.enablePDB: false`, and `true` again after. The drain then stops the database, and the platform with it. The database comes back on another node when its volume can follow it there, and with a volume that is local to the node, when that node is back.

The operator's `kubectl drain` needs `--delete-emptydir-data`, for a volume of its pods that is not the data's. CloudNativePG has a node maintenance window as well, which this chart does not set: [its documentation](https://cloudnative-pg.io/documentation/current/kubernetes_upgrade/) keeps it for older setups, and recommends the budget.

## Upgrading

`helm upgrade` with the chart's new version is the whole upgrade: each new pod migrates the database before it serves.

**A deployment whose values loosen the pods is refused.** The chart takes no value that lets a pod run as root, write its root filesystem, gain a privilege, keep or add a capability, or run without a seccomp profile. A release that sets one of them in `podSecurityContext` or `securityContext` stops at `helm upgrade`, with the value's place in the message and nothing changed: remove the value, since nothing in the pods needs it.

## What the platform holds

The serve container's memory limit is 2 GiB, and it is the largest value you are likely to change. A result is read in memory, and the platform reads four at once at most: at the default cap of 16 MiB, one result leaves about 167 MiB live while it is read, and the read keeps re-encoded copies beside it. The platform reads the limit when it starts and has Go collect harder from nine tenths of it, which the start log says; the last tenth is for memory Go does not count. More than that, or a live heap over the limit, still ends in the kernel's kill. A `GOMEMLIMIT` in `extraEnv` is used as it is. `config.maxResultBytes` raises the cap up to 256 MiB, at which one result takes about 2.6 GB: whoever raises the cap raises `resources.limits.memory` with it.

An export is made in memory too, two at once at most: a file is 64 MiB or less, and up to 192 MiB is live while one that large is written. The default limit has room for both beside four uploads: on the chart's pod, with its half of a CPU, four of the heaviest results, two exports of the largest file and [the daily check](../30-security/40-the-audit-trail.md#the-daily-check) of 100,000 entries, all at once, peaked at 1,690 MiB. At rest the pod holds about 30 MiB.

**The database needs memory of its own, and the chart sets no limit on it.** The statements that write a result hold it in the database's memory, so four uploads at once count there too. Under the load above, a database limited to 1 GiB, with `shared_buffers` at 32 MB, peaked at 805 MiB. One limited to 256 MiB was killed by a single result of 16 MiB made of many small entries. A limit you set, `cnpg.cluster.resources.limits.memory` with the chart's database, is best at 1 GiB or more, and larger by what you add to `shared_buffers`.

An upload takes one of the four read places before its body arrives, and the body may take 2 minutes to arrive. Four slow uploads can hold every place for that long. An upload that comes after them does not wait for one to free: it is answered `429` `upload.busy`, with `Retry-After: 5`, at once and before its body is read, and its sender sends it again.

## Next

[Roles and members](../20-using/30-roles-and-members.md)
