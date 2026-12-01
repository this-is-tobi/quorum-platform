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

Each `_FILE` is checked at start: it must name a file the platform can open. On Kubernetes a mounted Secret is a symlink to one, which counts.

## Every setting

| Variable | Default | Holds |
| --- | --- | --- |
| `QUORUM_PLATFORM_LISTEN` | `127.0.0.1:8080` | The app's address, `host:port`. The API, the sign-in and the web app are on this port and no other |
| `QUORUM_PLATFORM_INTERNAL_LISTEN` | `127.0.0.1:9090` | `/livez`, `/readyz` and `/metrics`. Never routed, and never the same address as the app's |
| `QUORUM_PLATFORM_PUBLIC_URL` | `http://localhost:<port>` on a loopback address, else required | The origin people open, a scheme and a host with no path. It is `https://` unless the host is a loopback name. A request whose `Host` is not this one is refused. The local mode, with no issuer, answers on the loopback names alone, `localhost`, `127.0.0.1` and `[::1]`, each with this port, so there the host is one of the three and any other is refused at start |
| `QUORUM_PLATFORM_TLS_CERT_FILE`, `QUORUM_PLATFORM_TLS_KEY_FILE` | unset: the app's port is plaintext | The certificate and key the app's port serves, in PEM. Both or neither |
| `QUORUM_PLATFORM_ROLE` | `api` | The role of the binary. This release serves `api` alone |
| `QUORUM_PLATFORM_DATABASE_URL` | unset: libpq's `PG*` variables | The connection to PostgreSQL, with no password. `serve` connects as a role that owns no table, `quorum_platform_app`; `migrate` connects as the owner. See [the data model](../95-reference/20-data-model.md#the-two-roles) |
| `QUORUM_PLATFORM_DATABASE_PASSWORD_FILE` | unset | The file that holds the connection's password. A line break at its end is not part of the password |
| `QUORUM_PLATFORM_ORGANIZATION` | `default` | The organization's name: 1 to 100 printable characters. `migrate` writes it, and renames the organization when it changes |
| `QUORUM_PLATFORM_OIDC_ISSUER` | unset: the local sign-in | The OpenID Connect issuer, `https://`, or `http://` on a loopback address (the tests) |
| `QUORUM_PLATFORM_OIDC_CA_FILE` | unset: the system's roots | A PEM bundle the issuer's certificate may chain to, beside the system's roots: a cluster's own CA, as trust-manager distributes it |
| `QUORUM_PLATFORM_OIDC_CLIENT_ID` | `quorum-platform` | The confidential client |
| `QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE` | required with an issuer | The file that holds the client's secret |
| `QUORUM_PLATFORM_SESSION_KEY_FILE` | required with an issuer | The file that holds 32 random bytes, base64, which seal the tokens a session keeps |
| `QUORUM_PLATFORM_SESSION_IDLE` | `1h` | How long a session lives without a request: 5 minutes to 24 hours |
| `QUORUM_PLATFORM_SESSION_MAX` | `12h` | How long a session lives at most: the idle time to 7 days (`168h`) |
| `QUORUM_PLATFORM_BOOTSTRAP_ADMIN` | unset | The subject at the issuer who becomes the first admin |
| `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK` | `false` | The deployer's word that the container's port is published on the host's loopback alone |
| `QUORUM_PLATFORM_MAX_RESULT_BYTES` | `16777216` | The largest result an upload may be: 1 MiB (`1048576`) to 256 MiB (`268435456`) |
| `QUORUM_PLATFORM_CSP_REPORT_ONLY` | `true` | Whether the web app's content security policy is sent as report-only: a browser reports what it would refuse, and refuses nothing. [The policy](../30-security/30-sign-in.md#report-only-until-the-release) says when the default changes |
| `QUORUM_PLATFORM_STORAGE_ENCRYPTED` | unset | `true` or `false`, as the deployer states whether the volume is encrypted at rest. The platform cannot see it, so it says what it was told, and says when it was told nothing |
| `QUORUM_PLATFORM_LOG_FORMAT` | `json` | `json` or `text` |
| `QUORUM_PLATFORM_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `OTEL_*` | unset | OpenTelemetry's own variables. With `OTEL_EXPORTER_OTLP_ENDPOINT` (or its traces form) set, traces are exported over OTLP/HTTP; with neither, there is no exporter and no connection |

Durations are written the way Go writes them, `90m` or `12h`; a number of days is written in hours. A flag outranks a variable in the one place there is a flag: `--role`.

## The sign-in a setting chooses

With no `QUORUM_PLATFORM_OIDC_ISSUER` the platform is in the local mode, where a one-time code stands in for a provider. That mode is for one machine, so the platform refuses to be in it where the network can reach it, unless it is told the network cannot:

```text
QUORUM_PLATFORM_OIDC_ISSUER: is unset, and the platform listens on 0.0.0.0:8080, which is no loopback address: set an OIDC issuer, or listen on 127.0.0.1 (in a container whose port is published on the host's 127.0.0.1 alone, set QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true)
```

With an issuer, the client's secret and the session key are required, and each is a file.

## The two ports, and TLS to the pod

The app's port serves the API. The internal port serves `GET /livez` (`ok` while the process runs), `GET /readyz` (`ready`, or 503 `not ready: <reason>`, as long as the database does not answer or its schema is not this build's: see [what `/readyz` says of the database](../95-reference/20-data-model.md#what-readyz-says-of-the-database)) and `GET /metrics`. The app's port does not answer them: a request there for one of the three paths is shown the web app's shell, like any other path that is not the API's, so a probe or a scrape never has a route to the public side.

**When a certificate and its key are set, the app's port serves TLS**, at Go's defaults and at least TLS 1.2. The platform reads the pair again when its files change, looking at most once a minute, since cert-manager rotates a certificate in place. A pair that does not load, as when the new certificate has arrived and its key has not, leaves the one that worked in place and is tried again at the next look, with a warning in the log. The internal port stays plaintext.

At start, one line says how the hop to the pod is served, and there are three:

| The line | When |
| --- | --- |
| `TLS to the pod, certificate for <name>, expires <date>` | A certificate and its key are set |
| `TLS ends in front of the platform: the hop to the pod is plaintext` | No pair, and an address that is not the loopback. This is allowed, and it is said |
| `plaintext on this machine's loopback` | A loopback listener, or `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK` |

## What the platform prints at start

Its choices, one log record each, before it serves: the role, the address it is opened at and the port of its probes, how the hop to the pod is served, how it is connected to the database, and what it was told about the volume's encryption. A record beside them names the organization it serves. When it is stopped with SIGTERM or SIGINT, `/readyz` turns to 503 `not ready: shutting down` at once, the platform keeps answering for 5 seconds so that whatever routes to it stops, and then it lets requests in flight finish, for up to 20 seconds.

## Next

[The API](../95-reference/10-api.md)
