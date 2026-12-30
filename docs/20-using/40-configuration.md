# Configuration

The platform is set by environment variables, and by nothing else: no config file, no flag but `--role`. With the database set and nothing else, it starts on the loopback, `127.0.0.1:8080`, for one person on one machine. Every other setting has a default that is right for that, and every one can be changed, by the variable that names it.

**Every setting is checked before a port is bound.** The platform reads them all, and when any is wrong it prints each problem as one line, `<VARIABLE>: <what is wrong>: <the fix>`, and exits with code 2. It lists every problem at once, so correcting them is one pass and not one restart each.

```text
QUORUM_PLATFORM_LISTEN: "nonsense" is no host:port address: write it as host:port, like 127.0.0.1:8080 or :8080
QUORUM_PLATFORM_SESSION_IDLE: is 4m, outside 5m to 24h: set a duration from 5m to 24h, such as 1h
QUORUM_PLATFORM_MAX_RESULT_BYTES: is 1048575, outside 1 MiB (1048576) to 256 MiB (268435456) bytes: set a whole number of bytes from 1048576 to 268435456, such as 16777216
```

A variable that is set to nothing counts as unset, so a chart that renders an empty value changes nothing.

## Secrets come from files

**No secret is ever an environment variable.** A secret in the environment is inherited by every child process and is readable in `/proc`, so each secret is a file, and the variable that names it ends in `_FILE`. The variable that would hold the secret itself is refused, whatever it holds:

```text
QUORUM_PLATFORM_OIDC_CLIENT_SECRET: a secret in the environment reaches every child process and /proc: set QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE to a file that holds it
```

The same refusal answers `QUORUM_PLATFORM_SESSION_KEY`, `QUORUM_PLATFORM_TLS_KEY` and `QUORUM_PLATFORM_DATABASE_PASSWORD`, and `PGPASSWORD`, which libpq reads, with the fix `set QUORUM_PLATFORM_DATABASE_PASSWORD_FILE to a file that holds it`. A password written inside `QUORUM_PLATFORM_DATABASE_URL` is refused the same way, in a URL, in its query or in a `password=` pair. The passphrase of a client key is a secret too, and this release reads none, so `PGSSLPASSWORD`, and an `sslpassword` in the URL, in its query or in a key and value pair, are refused with the fix `remove it: this release reads no client key's passphrase`. A refusal never repeats the secret it refuses.

Each `_FILE` is checked at start: it must name a file the platform can open. On Kubernetes a mounted Secret is a symlink to one, which counts. The client's secret and the session key are read by the sign-in alone, before a port is bound, and what is wrong with them is listed with the other settings' problems: a secret file that holds nothing, or a key file that holds no 32 bytes in base64, is refused. The white space around what either file holds, such as the line break `echo` and `kubectl create secret` write at its end, is not part of it.

## Every setting

| Variable | Default | Holds |
| --- | --- | --- |
| `QUORUM_PLATFORM_LISTEN` | `127.0.0.1:8080` | The app's address, `host:port`. The API, the sign-in and the web app are on this port and no other |
| `QUORUM_PLATFORM_INTERNAL_LISTEN` | `127.0.0.1:9090` | `/livez`, `/readyz` and `/metrics`. Never routed, and never the same address as the app's |
| `QUORUM_PLATFORM_PUBLIC_URL` | `http://localhost:<port>` on a loopback address with no issuer, else required | The origin people open, a scheme and a host with no path. It is `https://` unless the host is a loopback name and there is no issuer: with an issuer it is `https://` on the loopback too, since the sign-in's cookies need https. A request whose `Host` is not this one is refused. The local mode, with no issuer, answers on the loopback names alone, `localhost`, `127.0.0.1` and `[::1]`, each with this port, so there the host is one of the three and any other is refused at start |
| `QUORUM_PLATFORM_TLS_CERT_FILE`, `QUORUM_PLATFORM_TLS_KEY_FILE` | unset: the app's port is plaintext | The certificate and key the app's port serves, in PEM. Both or neither |
| `QUORUM_PLATFORM_ROLE` | `api` | The role of the binary. This release serves `api` alone |
| `QUORUM_PLATFORM_DATABASE_URL` | unset: libpq's `PG*` variables | The connection to PostgreSQL, with no password. `serve` connects as a role that owns no table, `quorum_platform_app`; `migrate` connects as the owner. See [the data model](../95-reference/20-data-model.md#the-two-roles) |
| `QUORUM_PLATFORM_DATABASE_PASSWORD_FILE` | unset | The file that holds the connection's password. A line break at its end is not part of the password |
| `QUORUM_PLATFORM_DATABASE_WAIT` | `1m` | How long `serve` waits at its start for a database that does not answer, from `0`, which does not wait, to `10m`. A database that refuses the connection, for a wrong password or a database that does not exist, is not waited for |
| `QUORUM_PLATFORM_ORGANIZATION` | `default` | The organization's name: 1 to 100 printable characters. `migrate` writes it, and renames the organization when it changes |
| `QUORUM_PLATFORM_OIDC_ISSUER` | unset: the local sign-in | The OpenID Connect issuer, `https://`, or `http://` on a loopback address (the tests) |
| `QUORUM_PLATFORM_OIDC_CA_FILE` | unset: the system's roots | A PEM bundle the issuer's certificate may chain to, beside the system's roots: a cluster's own CA, as trust-manager distributes it |
| `QUORUM_PLATFORM_OIDC_CLIENT_ID` | `quorum-platform` | The confidential client |
| `QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE` | required with an issuer | The file that holds the client's secret |
| `QUORUM_PLATFORM_SESSION_KEY_FILE` | required with an issuer | The file that holds 32 random bytes, base64, which seal the tokens a session keeps |
| `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` | unset: the strength is not checked | The `acr` a person's sign-in must be of before they change who can do what, one word of the provider's `acr_values_supported`, such as `gold`: at most 200 visible characters, with no space. Refused with no issuer. See [confirming it is you](../30-security/30-sign-in.md#confirming-it-is-you) |
| `QUORUM_PLATFORM_SESSION_IDLE` | `1h` | How long a session lives without a request: 5 minutes to 24 hours, and no longer than `QUORUM_PLATFORM_SESSION_MAX` |
| `QUORUM_PLATFORM_SESSION_MAX` | `12h` | How long a session lives at most: the idle time to 7 days (`168h`) |
| `QUORUM_PLATFORM_BOOTSTRAP_ADMIN` | unset | The subject at the issuer who becomes the first admin, at their sign-in and while the organization has no admin of the issuer. Once an admin of the issuer exists it does nothing, and the local mode does not read it. See [roles and members](./30-roles-and-members.md#the-first-admin) |
| `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK` | `false` | The deployer's word that the container's port is published on the host's loopback alone |
| `QUORUM_PLATFORM_MAX_RESULT_BYTES` | `16777216` | The largest result an upload may be: 1 MiB (`1048576`) to 256 MiB (`268435456`). The cap also bounds what a result holds: at most one JSON value for each 32 bytes of it, and 128 levels, since a result decoded costs far more memory than its bytes, and four are read at once. A lowered cap binds a result stored unread too: one over it is refused when it is read. Memory is sized from it: [the releases page](../95-reference/30-quorum-releases.md#what-is-checked-and-in-what-order) says how much |
| `QUORUM_PLATFORM_CI_ISSUERS` | `https://token.actions.githubusercontent.com`, GitHub Actions' | The CI issuers whose tokens the platform trusts: a comma-separated list of at most 4 issuer URLs of at most 512 bytes each, each `https://` with no user, query or fragment, or `http://` on a loopback address (a forge in the tests), none twice. `none` trusts no issuer and turns the exchange off, so that results arrive by upload, or from a terminal with a person's sign-in. To check a token the platform fetches the issuer's discovery document and keys over HTTPS, through `HTTPS_PROXY` when it is set, and trusts the system's roots for it and, in the OIDC mode, the CA file of `QUORUM_PLATFORM_OIDC_CA_FILE` too. [Deploy on Kubernetes](../10-getting-started/20-deploy-on-kubernetes.md#the-chart) says what the network policy allows it |
| `QUORUM_PLATFORM_CSP_REPORT_ONLY` | `false` | Whether the web app's content security policy is only reported: a browser then reports what it would refuse, and refuses nothing. It is enforced unless this is `true`, which is for debugging a page the policy breaks: [the policy](../30-security/30-sign-in.md#report-only-to-debug-a-page) says how |
| `QUORUM_PLATFORM_STORAGE_ENCRYPTED` | unset | `true` or `false`, as the deployer states whether the volume is encrypted at rest. The platform cannot see it, so it says what it was told, and says when it was told nothing |
| `QUORUM_PLATFORM_LOG_FORMAT` | `json` | `json` or `text` |
| `QUORUM_PLATFORM_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `OTEL_*` | unset | OpenTelemetry's own variables. With `OTEL_EXPORTER_OTLP_ENDPOINT` (or its traces form) set, traces are exported over OTLP/HTTP; with neither, there is no exporter and no connection |

Durations are written the way Go writes them, `90m` or `12h`; a number of days is written in hours. A flag outranks a variable in the one place there is a flag: `--role`.

`migrate` reads two of these settings and no other: the database's, `QUORUM_PLATFORM_DATABASE_URL` and `QUORUM_PLATFORM_DATABASE_PASSWORD_FILE` (with libpq's `PG*` variables), and `QUORUM_PLATFORM_ORGANIZATION`. It is an init container's command on a cluster, which holds the migrator's password and none of the app's settings, so a public URL, an issuer or a certificate that is missing or wrong is `serve`'s to refuse, never `migrate`'s. A secret in the environment is refused by both, in the same words.

An idle time is never longer than a session's most, since the session would end at its most before it could be idle that long. An idle time over the default most, with no most set, is refused:

```text
QUORUM_PLATFORM_SESSION_IDLE: is 24h, longer than the most a session lives, which is 12h while QUORUM_PLATFORM_SESSION_MAX is unset: set QUORUM_PLATFORM_SESSION_MAX to 24h or more, up to 7 days (168h), or an idle time of 12h at most
```

## The sign-in a setting chooses

With no `QUORUM_PLATFORM_OIDC_ISSUER` the platform is in the local mode, where a one-time code stands in for a provider. That mode is for one machine, so the platform refuses to be in it where the network can reach it, unless it is told the network cannot:

```text
QUORUM_PLATFORM_OIDC_ISSUER: is unset, and the platform listens on 0.0.0.0:8080, which is no loopback address: set an OIDC issuer, or listen on 127.0.0.1 (in a container whose port is published on the host's 127.0.0.1 alone, set QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true)
```

In that mode the platform prints a code on its console at start, standard error, beside the log's records and never as one of them, and answers on the loopback names alone. [Try it on one machine](../10-getting-started/10-try-it-on-one-machine.md) runs it, and [the one-machine sign-in](../30-security/30-sign-in.md#the-one-machine-sign-in) says what it holds to.

With an issuer, the client's secret and the session key are required, and each is a file. The platform reads the issuer's discovery document at start, and refuses to start when the document names another issuer, or does not state PKCE S256; an issuer that does not answer leaves it running and not ready until it does. [Signing in](../30-security/30-sign-in.md#signing-in) says how.

With an issuer, the public URL is `https://`, on the loopback too. The sign-in's cookies are `Secure`, which a browser may drop on `http://localhost`, and the sign-in would then fail as if it had expired. So an `http://` public URL is refused, and so is the default, which is one:

```text
QUORUM_PLATFORM_PUBLIC_URL: is unset, and its default, http://localhost:8080, is http, where a browser may drop the OIDC sign-in's Secure cookies, on the loopback too: set QUORUM_PLATFORM_PUBLIC_URL to https://localhost:8080, since the sign-in's cookies need https
```

To try the sign-in through an issuer on one machine, serve the app's port over TLS, with `QUORUM_PLATFORM_TLS_CERT_FILE` and `QUORUM_PLATFORM_TLS_KEY_FILE`, and open its `https://localhost` address. [Sign-in and the policy](../30-security/30-sign-in.md) says what the cookies hold to.

## The two ports, and TLS to the pod

The app's port serves the API. The internal port serves `GET /livez` (`ok` while the process runs), `GET /readyz` (`ready`, or 503 `not ready: <reason>`, as long as the database does not answer or its schema is not this build's, see [what `/readyz` says of the database](../95-reference/20-data-model.md#what-readyz-says-of-the-database), with an issuer, until the issuer has answered: `the OIDC issuer did not answer`, and while `serve` waits for the database at its start: `the platform is starting`) and `GET /metrics`. While several reasons hold, `/readyz` names each, the database's first, joined by `; `. The app's port does not answer them: a request there for one of the three paths is shown the web app's shell, like any other path that is not the API's, so a probe or a scrape never has a route to the public side.

**When a certificate and its key are set, the app's port serves TLS**, at Go's defaults and at least TLS 1.2. The platform reads the pair again when its files change, looking at most once a minute, since cert-manager rotates a certificate in place. A pair that does not load, as when the new certificate has arrived and its key has not, leaves the one that worked in place and is tried again at the next look, with a warning in the log. The internal port stays plaintext.

At start, the `transport` line says how the hop to the pod is served, and there are three:

| The line | When |
| --- | --- |
| `TLS to the pod, certificate for <name>, expires <date>` | A certificate and its key are set |
| `TLS ends in front of the platform: the hop to the pod is plaintext` | No pair, and an address that is not the loopback. This is allowed, and it is said |
| `plaintext on this machine's loopback` | A loopback listener, or `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK` |

`GET /v1/admin/choices` answers the same three as the `state` of its transport: `tls`, `tls-in-front` and `loopback`. On a cluster the chart sets the two variables to the pair it mounts while `tls.enabled` is `true`, which is its default, so the line reads the first row; with `tls.enabled: false` it reads the second. [Deploy on Kubernetes](../10-getting-started/20-deploy-on-kubernetes.md#tls-to-the-pod) says what the certificate is and what the Gateway checks it against.

## Where each setting is shown

An admin reads what the platform chose on the platform page, `/settings/platform`, titled `What the platform chose`: each line the API sends for a choice and the start log prints below, word for word, beside its name, under three headings, `Who gets in`, `What comes in` and `What is kept`. A name that has several lines is listed once, with each of them under it. A line that names a setting says which one overrides it. A line whose name the page does not know is under `Other` with that name, and a heading with no line is not drawn.

| Under | Name | What it says | The setting that changes it |
| --- | --- | --- | --- |
| `Who gets in` | `Sign-in` | The identity provider's host and PKCE, and how long a session lives; or the one-time code of the local mode | `QUORUM_PLATFORM_OIDC_ISSUER`, `QUORUM_PLATFORM_SESSION_IDLE`, `QUORUM_PLATFORM_SESSION_MAX` |
| `Who gets in` | `First admin` | How the first admin is named, and whether it still does anything; shown only while the variable is set | `QUORUM_PLATFORM_BOOTSTRAP_ADMIN` |
| `Who gets in` | `Step-up` | That a change of who can do what needs a sign-in from the last 10 minutes, and the strength it must be of, if one is named | `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` |
| `Who gets in` | `Transport` | How the hop to the pod is served: TLS with its certificate and expiry, TLS ended in front, or the loopback | `QUORUM_PLATFORM_TLS_CERT_FILE`, `QUORUM_PLATFORM_TLS_KEY_FILE`, `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK` |
| `Who gets in` | `Content security policy` | Whether it is enforced, and the reports received since the start | `QUORUM_PLATFORM_CSP_REPORT_ONLY` |
| `What comes in` | `quorum releases` | The releases of quorum it reads, and how many it holds | None: the releases are vendored in the binary |
| `What comes in` | `Uploads` | The largest result and how many are read at once | `QUORUM_PLATFORM_MAX_RESULT_BYTES` |
| `What comes in` | `CI's trust` | The hosts of the CI issuers whose tokens the platform checks, against the keys each publishes, and how long a submit token lives; or that no issuer is trusted, so that results arrive by upload, or from a terminal with a person's sign-in | `QUORUM_PLATFORM_CI_ISSUERS` |
| `What comes in` | `Runner` | None in this version: it validates nothing itself, and results arrive by upload or from CI | None |
| `What is kept` | `Database` | The server's version, the tables under forced row-level security, the role the platform connects as and its TLS | `QUORUM_PLATFORM_DATABASE_URL` |
| `What is kept` | `Storage` | What the deployer stated of the volume's encryption, or that nothing was stated | `QUORUM_PLATFORM_STORAGE_ENCRYPTED` |
| `What is kept` | `Keys` | None in this version: the platform holds no provider key | None |
| `What is kept` | `Audit` | That every act is recorded in [the audit trail](../30-security/40-the-audit-trail.md), and what the last check of its chain found | None |

Last on the page, `How long a decision holds` is no line of the log: the organization's expiries, `Not exploitable holds for <n> days.` and `A suppression holds for <n> days.`, 180 each until an admin sets others, with `Save`. An admin (`settings.write`) edits them; a role that reads the page and may not write reads `A not exploitable judgement holds 180 days; a suppression 180 days.`, with the days the organization holds. The days are an organization's choice that the database keeps, [not a setting of the deployment](./10-the-queue-and-triage.md#when-a-judgement-expires).

The page reads nothing else and holds no secret: no database address or password, no client secret and no session key. A choice the platform makes no line for, such as the database's and the audit trail's with no database, is not listed. The page is an admin's (`settings.read`); another role that opens it is told which role can. The bar shows it, as `Platform`, outside a project and to an admin alone.

## What the platform prints at start

Its choices, one log record each, named `choice` and holding the one line that says it, before it serves: the role, when one is set, and the address it is opened at and the port of its probes, then the lines [the platform page](#where-each-setting-is-shown) draws, which are the same words written once: how people sign in, what a change of who can do what asks of them, how the hop to the pod is served, how it is connected to the database, what it was told about the volume's encryption, what it does not do in this version, the releases of quorum it reads ([the releases page](../95-reference/30-quorum-releases.md#the-releases-read) says which), what the content security policy does, what an upload may hold, which CI issuers it trusts and, when it is set, how the first admin is named. A record beside them names the organization it serves. With an issuer, the sign-in's line names its host and the session's lifetimes:

```text
sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most
step-up: a change of who can do what needs a sign-in from the last 10 minutes; its strength is not checked, set QUORUM_PLATFORM_OIDC_STEP_UP_ACR to name one
```

In the local mode the sign-in's line says what is different there, and the code itself follows the records on the console, as one line of its own and never one of the log's records:

```text
sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix
```

Every record follows `QUORUM_PLATFORM_LOG_FORMAT` and `QUORUM_PLATFORM_LOG_LEVEL`, those made outside a request included. When it is stopped with SIGTERM or SIGINT, `/readyz` turns to 503 `not ready: shutting down` at once, the platform keeps answering for 5 seconds so that whatever routes to it stops, and then it lets requests in flight finish, for up to 20 seconds.

## Next

[Themes and accessibility](./45-themes-and-accessibility.md)
