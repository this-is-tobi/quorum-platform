# The API

The platform's API is described by one OpenAPI 3.1 document, and the document is written from the Go code that serves it: each operation is a Go function with typed inputs and outputs, and the types are the schemas. Nothing is written twice, so the document cannot drift from the server, and the web app's types are generated from it in turn.

```bash
quorum-platform openapi          # prints the document
make generate                    # writes it to api/openapi.json
make generate-check              # fails when api/openapi.json differs from the code
```

`api/openapi.json` is committed, and a test fails when it differs from what `quorum-platform openapi` prints: `api/openapi.json differs from the code: run make generate`. The document's `info.version` is `v1`, the API's own, whichever release serves it.

**The platform serves no documentation page, no `/openapi.json` route and no schema link.** The library the API is built on offers all three, and they are off: a docs page loads scripts from a third party, and a route that describes the API is one more thing to leave open. A response has no `Link` header and no `$schema` member.

## The routes so far

| Method and path | Permission | What it answers |
| --- | --- | --- |
| `GET /v1/config` | `public` | What the app needs before anyone signs in: the platform's `version`, the `mode` (`oidc` or `local`), the identity provider's `issuerHost` in the OIDC mode, the `quorum` releases it reads (`first` and `last`, empty until the platform holds any) and whether the policy is `cspReportOnly` |
| `POST /v1/csp-reports` | `public` | Nothing, 204: a browser's report of a rule of the content security policy it saw broken, in `report-uri`'s format or the Reporting API's. At most 64 KiB, and ten requests a second for the whole platform. See [the policy](../30-security/30-sign-in.md#what-is-reported) |
| `GET /auth/login` | `public` | A sign-in begun: 302 to the identity provider's authorization endpoint, `return` naming the path to come back to. Ten a second on a server, and 10 000 waiting at once. In the local mode, 404 |
| `GET /auth/callback` | `public` | Where the provider sends the browser back: 302 to the path the sign-in began at, with the session's cookie, or to `/sign-in?failed=<cause>`. In the local mode, 404. See [signing in](../30-security/30-sign-in.md#signing-in) |
| `POST /auth/local` | `public` | The local mode's sign-in: `{ "code": "ABCD-EFGH-JKMN" }` answers 204 with the session's cookie, `qp-session`, or 401 `auth.code-invalid`. With an identity provider, 404. See [the one-machine sign-in](../30-security/30-sign-in.md#the-one-machine-sign-in) |
| `POST /auth/local/code` | `public` | Nothing, 204: a new one-time code printed on the console, never in the response. At most one a minute, else 429 `auth.code-too-soon` with `Retry-After`. With an identity provider, 404 |
| `POST /auth/logout` | `session` | The session ended and its cookie cleared, and `endSessionUrl`, where the browser goes to be signed out at the provider too. Its check asks for the session's cookie alone, so it ends a session in any state |
| `GET /v1/me` | `session` | Who is signed in: their `name`, the `issuerHost` and their `subject` there, the `mode`, and their `role` and `permissions`, empty while they have none |
| `GET /v1/admin/members` | `members.read` | The people who signed in, by name: each one's `id`, `name`, `issuerHost` and `subject`, their `role` (`viewer`, `triager`, `admin` or `none`) and when they were last seen |
| `PUT /v1/admin/members/{principal}` | `members.write` | A person's role set, `{ "role": "viewer" }`, `triager`, `admin`, or `none`, which takes it away, and the person answered as the list shows them. A person the organization does not know is 404 `member.not-found`, and the last admin lowered or removed is 409 `member.last-admin`. See [roles and members](../20-using/30-roles-and-members.md) |

`GET /auth/login` and `GET /auth/callback` are navigations, not calls of the API, and are not in the document; the other routes are.

## Permissions

**Every route names the permission it needs.** The server's mux is built from one registry and from nothing else, so a handler that was never registered answers nothing, and a route that names no permission, or one nothing defines, cannot be registered at all: the server does not start. A permission is `public`, `session` (anyone signed in, with a role or without), or an atom of the roles' table. In the document the permission is each operation's `x-permission`.

A route whose permission nothing checks is refused, never served. A route that needs a session answers 401 `auth.required` to a request with none, and 401 `auth.session-ended` to one whose session has ended. The sign-out is the one route of a session's permission that asks for the session's cookie alone, so a person can always sign out. A route that needs an atom of the roles' table is decided by one checked function before its handler runs: it reads the role the person holds in the organization at each request, so a role that was lowered ends the next request, and answers 403 `authz.denied` when the role does not hold the permission, the same for every project, which inherits it. [Roles and members](../20-using/30-roles-and-members.md#the-permissions) lists what each role holds. A public route never makes the platform look a session up.

## What every request goes through

- **The Host.** A request whose `Host` is not the platform's public address is answered 421 `request.wrong-host`, so a name that DNS rebinding points at the platform finds no API.
- **State changes.** A request of any method but `GET` and `HEAD` must carry `X-Quorum-Platform: 1`, and where the browser sends fetch metadata, `Sec-Fetch-Site: same-origin`; otherwise it is answered 403 `request.cross-site`. The policy's reports (`POST /v1/csp-reports`) and the sign-in's callback are the two paths that are exempt.
- **The headers.** Every response carries `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, `Cross-Origin-Opener-Policy: same-origin`, `Permissions-Policy: camera=(), microphone=(), geolocation=()`, `Cache-Control: no-store`, and `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'`, errors and refusals included. A response that needs another policy or another cache rule, such as the web app's shell, replaces it. When the public URL is https and its host is not this machine's, every response carries `Strict-Transport-Security: max-age=31536000` too; on a loopback host, over https or http, none does.
- **The id.** Every response carries `X-Request-Id`. The log line of the request has the same `id`, with the method, the route's pattern, the status and the time, and never the path, the query, a cookie or a body.

## A refusal is a problem

Every error the platform's own code answers is an RFC 9457 problem, answered as `application/problem+json`, with a dotted `code` a program can match on and a `title` a person reads:

```json
{
  "type": "about:blank",
  "title": "No such project.",
  "status": 404,
  "code": "project.not-found"
}
```

Two answers are no problem, and are plain text: a 404 for a `GET` of a path under `/v1/`, `/auth/` or `/assets/` that holds nothing, which the web app's handler answers in place of the shell, and the 503 of a build without the web app, which says what to run. Each carries the headers above. The router's own refusals are problems: a path no route holds is 404 `route.not-found`, and a method a path does not take is 405 `route.method-not-allowed`, with an `Allow` header that names the methods it does take. A `GET` of a path no route holds is the web app's, so there it is another method that meets them. A problem may carry a `detail` for what a title cannot say. The web app shows the `title` as the API sends it. A request that Huma itself refuses has a code too, and a failure the platform will not describe is `internal`, with no cause: its title names the request, and the log holds the cause under that request's id.

| Code | Status | Title |
| --- | --- | --- |
| `auth.required` | 401 | `Sign in first.` |
| `auth.session-ended` | 401 | `Your session ended: sign in again.` |
| `auth.unavailable` | 503 | `The identity provider did not answer: try again in a few seconds.`, or, when 10 000 sign-ins wait at once, `Too many sign-ins are under way: try again in a few minutes.` |
| `auth.code-invalid` | 401 | `That code is not valid: it may be used, expired or mistyped.` |
| `auth.code-too-soon` | 429 | `A new code was printed less than a minute ago.` |
| `authz.denied` | 403 | `Your role cannot do this.` |
| `route.not-found` | 404 | `No such route.` |
| `route.method-not-allowed` | 405 | `This route does not take <method>.`, or `that method` where the method is none of HTTP's own |
| `member.not-found` | 404 | `No such member.` |
| `member.last-admin` | 409 | `The organization keeps at least one admin.` |
| `request.cross-site` | 403 | `This request did not come from the platform's own page.` |
| `request.wrong-host` | 421 | `This address is not the platform's.` |
| `request.too-large` | 413 | `The request is over the platform's cap of <cap>.` |
| `request.timeout` | 408 | `The request did not arrive within <timeout>: try again.` |
| `request.invalid` | 400 or 422 | `The request is not valid: <where and why>.` |
| `request.throttled` | 429 | `Too many reports: try again in a second.`, or, beginning a sign-in, `Too many sign-ins begin at once: try again in a second.` |
| `internal` | 500 | `Something went wrong on the platform's side; its log holds request <id>.` |

`<cap>` is the operation's limit, written in bytes, KiB or MiB. `request.invalid` names where the request is wrong and why, as Huma finds it, and never repeats the value the client sent. The codes of the routes that arrive later are added here with them.
