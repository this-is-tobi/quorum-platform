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

The issuer is the realm's address, `https://keycloak.example.com/realms/example`, which `QUORUM_PLATFORM_OIDC_ISSUER` names exactly. A Keycloak whose certificate chains to a cluster's own CA is reached through `QUORUM_PLATFORM_OIDC_CA_FILE`, a PEM bundle such as trust-manager distributes.

## The two secrets

The platform reads the client's secret and its session key from files, each mounted from a Secret, and never from the environment:

```bash
# The client's secret, as Keycloak shows it under Credentials, written to a file first.
kubectl create secret generic quorum-platform-oidc --from-file=client-secret=./client-secret
# 32 random bytes in base64: they seal the tokens each session keeps.
openssl rand -base64 32 > session-key
kubectl create secret generic quorum-platform-session --from-file=session-key=./session-key
rm client-secret session-key
```

`QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE` and `QUORUM_PLATFORM_SESSION_KEY_FILE` name the mounted files. The white space around what a file holds, such as the line break `echo` writes at its end, is not part of it. Both are checked before the platform binds a port: an empty secret, or a key that is not 32 bytes in base64, is refused with every other setting it refuses. A new session key signs everyone out, as [a new session key](../30-security/30-sign-in.md#a-new-session-key) says.

## The database

The platform keeps its data in PostgreSQL, in a database that is UTF8, because the history's text digests rest on that encoding. `database.mode` says where it lives, and either way two roles reach it. The owner, `quorum_platform`, migrates the database and owns every table; it is read by the init container alone. The app role, `quorum_platform_app`, owns nothing: the migrations grant it what it reads and writes, and it is read by the serve container alone.

**With CloudNativePG** (`database.mode: cnpg`, the default), the chart renders a PostgreSQL cluster named `<release>-cnpg` through the operator's `cluster` chart. The operator must be installed in the cluster, and it writes the owner's password in the Secret `<release>-cnpg-app`. The app role's password is yours to give: a `kubernetes.io/basic-auth` Secret that the cluster's managed role names, labelled so that the operator reads it again when it changes.

```bash
openssl rand -base64 24 | tr -d '\n' > app-password
kubectl create secret generic quorum-platform-database-app --type=kubernetes.io/basic-auth \
  --from-literal=username=quorum_platform_app --from-file=password=./app-password
kubectl label secret quorum-platform-database-app cnpg.io/reload=true
rm app-password
```

**With a PostgreSQL you run** (`database.mode: external`, and `cnpg.enabled: false`), create the two roles and the database, then give each role a password with `\password` in `psql`, so that none is written in a statement or in the history:

```sql
CREATE ROLE quorum_platform LOGIN;
CREATE ROLE quorum_platform_app LOGIN;
CREATE DATABASE quorum_platform OWNER quorum_platform ENCODING 'UTF8' TEMPLATE template0;
```

The owner's password goes in a Secret whose key is `password`, named by `database.migrator.existingSecret`, and the app role's in the one `database.app.existingSecret` names. `database.external` holds the server's `host`, `port`, `name` and `sslMode`, which is `verify-full` unless you say otherwise; a server whose certificate chains to your own authority is reached through `database.external.caSecret`.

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
```

```bash
helm install quorum-platform oci://ghcr.io/this-is-tobi/charts/quorum-platform \
  --version 0.1.0 --namespace quorum-platform --create-namespace --values values.yaml
```

The version is pinned on purpose, so that an install never moves by itself: 0.1.0 is the first one published. `helm show chart oci://ghcr.io/this-is-tobi/charts/quorum-platform`, with no `--version`, shows the newest, and the `version` it prints is the one to pin.

A value the chart cannot start without is refused when you install, with a sentence that says what to set: the public address, the issuer, the two Secrets, the Gateway the route attaches to. The chart's own README lists every value.

- **The public address.** `config.publicUrl` is the origin people open, `https://` and a host with no path. A request whose `Host` is another is refused, and the sign-in's callback is this origin's: it is the address in the Keycloak client's redirect URI.
- **The route.** The chart routes through the Gateway API alone, with an `HTTPRoute` that attaches to the Gateway `httpRoute.parentRefs` names. It renders no Ingress.
- **TLS to the pod.** The app's port serves TLS, so the hop from the Gateway to the pod is encrypted as well. The certificate is either issued by cert-manager (`tls.certManager.issuerRef`) for the Service's name `<service>.<namespace>.svc`, or a `kubernetes.io/tls` Secret of your own (`tls.existingSecret`), and the pod reads it again when its files change. A `BackendTLSPolicy` tells the Gateway to check that certificate: against the bundle in the ConfigMap `tls.caConfigMap` names, else against the certificate's own Secret. The internal port, `/livez`, `/readyz` and `/metrics`, is plaintext and is never routed.
- **The Secrets.** Each one is mounted as a file in the container that reads it, and in no other: the OIDC client's secret and the session key in the serve container, the owner's password in the init container. `extraEnv` refuses an entry that reads a Secret.
- **The network.** `networkPolicy.enabled` renders a policy that denies what it does not name: the peers of the Gateway in `ingressFrom`, of your issuer in `egress.oidc`, and, with `external`, of the server in `database.external.peers`.

## What a start does

Each pod migrates the database in an init container, then serves. The init container waits up to 5 minutes for the database, which a new CloudNativePG cluster needs a moment to create; the serve container never waits, and fails at once when a setting or the database is wrong.

The first sign-in is the one `bootstrapAdmin.subject` names: while the organization has no admin of the issuer, that person becomes the first admin when they sign in, and [your first upload](./30-your-first-upload.md) starts there.

## What the platform holds

The serve container's memory limit is 1536 MiB, and it is the largest value you are likely to change. A result is read in memory, and the platform reads four at once at most: at the default cap of 16 MiB, one result leaves about 167 MiB live while it is read, and the read keeps re-encoded copies beside it. The container gets `GOMEMLIMIT` from the limit, so that Go collects before the kernel kills. `config.maxResultBytes` raises the cap up to 256 MiB, at which one result takes about 2.6 GB: whoever raises the cap raises `resources.limits.memory` with it.

An upload takes one of the four read places before its body arrives, and the body may take 2 minutes to arrive. Four slow uploads can hold every place for that long, while the uploads that come after them wait for one to free.

## Next

[Your first upload](./30-your-first-upload.md)
