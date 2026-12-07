# How the platform is built

The platform is one Go binary, `quorum-platform`, with its web app inside. This page is where the parts are, and what each one is not allowed to know.

## The binary

`quorum-platform serve` runs the `api` role, the one this release serves. `quorum-platform migrate` brings the database's schema to the build's, as the owner, before `serve` starts. `quorum-platform openapi` prints the API's document, and `quorum-platform version` says what it was built from. Its settings are environment variables, [checked before a port is bound](../20-using/40-configuration.md).

## Two ports

| Port | Default | What it serves |
| --- | --- | --- |
| The app's | `127.0.0.1:8080` | The API, the sign-in and the web app. The only port a route or a gateway reaches |
| The internal | `127.0.0.1:9090` | `/livez`, `/readyz` and `/metrics`, never routed |

A request to the app's port goes through the same steps whatever it asks: its id, the security headers, the trace, the metrics and the log line, the recovery of a panic, the check of the Host, the refusal of a path that is no text and the rule for requests that change something. The registry's mux then finds its route, and the route's permission is checked before its handler runs.

**Every route is in one registry**, a Huma operation or a plain handler alike, with the permission it needs. The mux is built from the registry and from nothing else, so a route that is not in it does not exist. The web app has three routes there, all public: `GET /{$}` and `GET /{path...}`, which answer the shell, and `GET /assets/{file...}`, which answers the assets. A path the API or the sign-in own is theirs, and the shell never answers for it: an unknown `/v1/` path is a 404, not a page.

## The web app, inside

The app is a Vue 3 app in TypeScript, in `web/`, built by Vite with Bun, styled with Tailwind, its dialogs, selects, tooltips and toasts Reka UI's, vendored as components under `src/components/ui/`. Its pages are in `src/pages/`, its frame in `src/layouts/`, the state it keeps in `src/composables/`, and what is pure in `src/lib/`. **It is built into the binary**: Vite writes it to `internal/web/dist/app/`, and `//go:embed` takes that folder into `quorum-platform`. There is no web image, no web server beside the platform and no `config.js`: what the app needs to know before anyone signs in, it asks the platform's own origin, at `GET /v1/config`.

```bash
make web          # builds the app into internal/web/dist/app
make build        # builds the app, then the binary that embeds it
make web-lint     # ESLint, vue-tsc and knip
make web-test     # Vitest
make e2e-web      # Playwright, in Chromium, Firefox and WebKit, against bin/quorum-platform; needs Docker
```

The binary serves from a database, so the browser suite needs one: `make e2e-web` needs Docker and the test database, and the suite's configuration starts and migrates it before its servers (`make test-db-up test-db-migrate`: the throwaway PostgreSQL of `compose.test.yaml`, on `127.0.0.1` alone).

The container image builds the app in its own stage, with the Bun the repository pins, and the Go stage takes the result in. A binary built before `make web` serves the API and answers the app's shell with 503, `the web app is not in this build: run make web, then make build`.

The app's types are generated from the API's document, `make generate` writing `web/src/types/api.d.ts`, and `make generate-check` fails when the committed file differs; the web app's own job in CI fails on the same drift. The app talks to the API through one typed client, `web/src/lib/api.ts`, which adds the header the platform asks of a request that changes something and throws a refusal as the problem it is.

The policy the shell runs under, and how it is checked, is on [the sign-in's page](../30-security/30-sign-in.md).

## The web app's weight

Every `vite build` weighs the bundle against a budget, with a plugin in `web/build/checks.ts`: sizes are gzip at level 9, a KB is 1,024 bytes, and the fonts are weighed raw.

| Part | What it sums | Budget |
| --- | --- | --- |
| Shell | The entry chunk and every chunk in the closure of its static imports | 140 KB |
| A page | Each dynamic entry under `src/pages/`, with the chunks it imports statically that are neither in the shell nor the charts | 40 KB each |
| Charts | The chunk named `charts` | 30 KB |
| CSS | Every `.css` file | 30 KB |
| Fonts | The `.woff2` files, raw | 4 files, 140 KB |

Each build prints one line, which reads like this when no page is loaded lazily:

```text
budget: shell 115.6 of 140 KB · largest page none · charts 0.0 of 30 KB · css 4.4 of 30 KB · fonts 0 files, 0.0 of 140 KB
```

The build fails, with every overrun listed, when a part is past its budget. It fails too when an emitted script holds a `style` attribute, when an emitted style sheet holds a `data:` URL, and when a script of `index.html` carries no `nonce="QP_CSP_NONCE"`: the policy refuses each of them in the browser, and the build says so before a browser has to.

## The packages

| Package | What it is | What it does not know |
| --- | --- | --- |
| `cmd/quorum-platform` | The command line | |
| `internal/config` | The settings, read and checked | The rest of the platform |
| `internal/server` | The two listeners, the middleware, the shutdown | |
| `internal/routes` | The registry and its mux | |
| `internal/api` | The API's operations and its error model | |
| `internal/problem` | The one shape every refusal takes | Everything: it imports nothing of the platform |
| `internal/obs` | Logs, metrics and traces | A body, a cookie, a token |
| `internal/authn` | The sign-in: the OIDC client, the one-time code of the single-machine mode, the sessions, their cookie and their sealed tokens, and `GET /v1/me`. The only package that reads the client's secret and the session key, and the only one that seals | What a role allows: it says who is asking, and the roles decide the rest |
| `internal/authz` | The roles, the permissions each holds, and the one function that decides every request of a route that needs one, from the role the person holds in the organization | How a person signed in: authn says who they are |
| `internal/admin` | What the platform chose and found: the lines of the admin page and of the start log, written once, and the route that answers them | How a choice was made: `internal/config` reads the settings, and this says what they came to |
| `internal/members` | The admin's list of members, the setting of a role, and the first admin named at sign-in | What a role allows: authz decides |
| `internal/projects` | The projects: the admin adds one, and every role that reads lists them and reads one | What a role allows: authz decides |
| `internal/ingest` | The upload of a result: the checks in their order, the run with its exact bytes and what is read of it in one transaction, the runs' routes, and the reading of what was stored unread | What a release writes: `internal/contracts` says, and nothing of a result reaches a response or a log |
| `internal/triage` | The decisions: the two axes, the rules a decision keeps to, the chain of each axis and its conflict, the evidence a decision keeps, and the expiry of a not exploitable judgement | What a finding is: ingest reads it from its runs |
| `internal/findings` | The queue and the finding's page: the filter line and its one parser, the order, the counts and the cursor, and a finding's last occurrence with its decisions and its history | How a decision is made: triage says, and this reads |
| `internal/contracts` | The quorum releases the platform reads: the schemas and the vectors vendored by release with their digests, checked at start, the cross-checks of the family, and the place of a refusal. The only package that reads the vendored files | The network and quorum's code: nothing is fetched while the server runs |
| `internal/web` | The web app's shell and assets, and the shell's policy | The database, and who is asking: the shell is the same for everyone |
| `internal/store` | The migrations, the typed queries and the one door to PostgreSQL: the only package that opens a transaction | Who is asking: it binds the deployment's organization, and the role above it decides the rest |
| `internal/dbtest` | A database of its own for each test, copied from a migrated template | Nothing outside the tests: no package's code but `internal/platformtest`'s imports it |
| `internal/oidctest` | The test OpenID Connect provider the sign-in's tests and CI sign in through | Nothing of a release: no image a release builds holds it |
| `internal/platformtest` | The platform as its packages' tests build it, in one place: the server on a database of its own, a person signed in with a role, a request sent as the page sends it, the log and the clock a test reads and moves | Nothing outside the tests: no package's code imports it, and no binary a release builds links it |
| `internal/repo` | The tests that read the repository itself: the docs, the workflows, the Dockerfile, the chart, Compose, the build tags and the layers of the last paragraph below. It holds no code but tests | Nothing outside the tests: it ships in no binary |

**A test holds these lines.** It reads what each package imports and names, as `go list` says, one row per rule: only `internal/store` imports the database's driver, only `internal/authn` seals and names the secrets' files, only `internal/contracts` reads the vendored contracts, `internal/web` depends on no database, no package's code imports `internal/dbtest` or `internal/platformtest`, the binary links no helper of the tests, and `internal/authn`, `internal/api`, `internal/problem` and `internal/routes` depend on neither `internal/authz` nor `internal/members`: the server hands the sign-in the two functions it asks of the roles.

[The threat model](../30-security/20-threat-model.md) says which tests hold each control, and [the glossary](./50-glossary.md) defines the words these pages use in one particular way.
