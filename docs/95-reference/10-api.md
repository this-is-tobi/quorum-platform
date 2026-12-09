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
| `GET /v1/config` | `public` | What the app needs before anyone signs in: the platform's `version`, the `mode` (`oidc` or `local`), the identity provider's `issuerHost` in the OIDC mode, the `quorum` releases it reads (`first` and `last`: [the releases held](./30-quorum-releases.md#the-releases-read)) and whether the policy is `cspReportOnly` |
| `POST /v1/csp-reports` | `public` | Nothing, 204: a browser's report of a rule of the content security policy it saw broken, in `report-uri`'s format or the Reporting API's. At most 64 KiB, and ten requests a second for the whole platform. See [the policy](../30-security/30-sign-in.md#what-is-reported) |
| `GET /auth/login` | `public` | A sign-in begun: 302 to the identity provider's authorization endpoint, `return` naming the path to come back to. Ten a second on a server, and 10 000 waiting at once. While the provider has not answered, 302 to `/sign-in?failed=unavailable` for a browser's navigation and 503 `auth.unavailable` for any other caller. In the local mode, 404 |
| `GET /auth/callback` | `public` | Where the provider sends the browser back: 302 to the path the sign-in began at, with the session's cookie, or to `/sign-in?failed=<cause>`. In the local mode, 404. See [signing in](../30-security/30-sign-in.md#signing-in) |
| `POST /auth/local` | `public` | The local mode's sign-in: `{ "code": "ABCD-EFGH-JKMN" }` answers 204 with the session's cookie, `qp-session`, or 401 `auth.code-invalid`. With an identity provider, 404. See [the one-machine sign-in](../30-security/30-sign-in.md#the-one-machine-sign-in) |
| `POST /auth/local/code` | `public` | Nothing, 204: a new one-time code printed on the console, never in the response. At most one a minute, else 429 `auth.code-too-soon` with `Retry-After`. With an identity provider, 404 |
| `POST /auth/logout` | `session` | The session ended and its cookie cleared, and `endSessionUrl`, where the browser goes to be signed out at the provider too. Its check asks for the session's cookie alone, so it ends a session in any state |
| `GET /v1/me` | `session` | Who is signed in: their `name`, the `issuerHost` and their `subject` there, the `mode`, and their `role` and `permissions`, empty while they have none, and then `noAdmin`, whether the organization has no admin this issuer signs in |
| `GET /v1/admin/choices` | `settings.read` | What the platform chose, as fields and as `lines`, the lines the start log prints and [the admin page](../30-security/10-the-boundary.md) draws as they come. It holds no secret: no database address or password, no client secret and no session key |
| `GET /v1/admin/members` | `members.read` | The people who signed in, by name: each one's `id`, `name`, `issuerHost` and `subject`, their `role` (`viewer`, `triager`, `admin` or `none`) and when they were last seen |
| `PUT /v1/admin/members/{principal}` | `members.write` | A person's role set, `{ "role": "viewer" }`, `triager`, `admin`, or `none`, which takes it away, and the person answered as the list shows them. A person the organization does not know is 404 `member.not-found`, and the last admin lowered or removed is 409 `member.last-admin`. See [roles and members](../20-using/30-roles-and-members.md) |
| `GET /v1/projects` | `projects.read` | The projects of the organization, by slug: each one's `slug`, `name`, `repository`, `defaultBranch` and `createdAt`, `archivedAt` and `archivedBy` (the person's `name`, as a decision shows its decider) once it is archived, and its `counts`: the `open` findings and the `undecided` ones, each as `{ count, filter }` with the queue that lists it, `oldestUndecidedDays` and the `lastRun` it received, of any status, with its `gaps` when it was read. Every project's counts are read in one statement, of one snapshot. `archived` says which: `exclude` (the default) leaves the archived ones out, `include` lists every project and `only` the archived ones; any other word is 422 `request.invalid` |
| `POST /v1/projects` | `projects.write` | A project added, `{ "repository", "name", "slug", "defaultBranch" }`, 201 with the project. The repository reads `https://<host>/<owner>/<name>` (else 422 `project.repository-invalid`), the slug is not another project's (else 409 `project.slug-taken`), the name holds no control character (else 422 `request.invalid`), and the branch is `main` when it is left out |
| `PATCH /v1/projects/{project}` | `projects.write` | A project changed, `{ "name", "repository", "defaultBranch" }`, each left out kept and at least one needed (else 422 `request.invalid`, `body: name, repository or defaultBranch, at least one.`), 200 with the project. Each is held to what adding a project holds it to, a repository that does not read right is 422 `project.repository-invalid`, and a field the schema does not list, the slug included, is 422 `request.invalid`: a slug is never changed. A project that is archived is 409 `project.archived` |
| `POST /v1/projects/{project}/archive` | `projects.write` | A project archived, 200 with the project, which holds `archivedAt` and `archivedBy`. It is idempotent: a project archived already keeps the time and the person of the first archive. An archived project takes no new result and is read as it was: [what an archive refuses](../30-security/10-the-boundary.md#an-archived-project) |
| `POST /v1/projects/{project}/restore` | `projects.write` | A project restored, 200 with the project, neither `archivedAt` nor `archivedBy` kept. A project that is active is answered unchanged |
| `GET /v1/projects/{project}` | `projects.read` | A project, or 404 `project.not-found`, with `archivedAt` and `archivedBy` once it is archived, and its `summary`: its last run that was read, how many findings are open (with the queue that lists them) and how each profile holds them (each with its own queue), how they are triaged and how long a person takes to decide, the oldest open finding in days, and how the kept findings moved, and the tiles of the dashboard: the `undecided` and `unreviewed` findings with the queue that lists each, `judgedLast7Days`, `noDecisionAfter14Days`, the `oldestUndecided` finding and, of the last run, its `kept` findings and its `gaps`. Every number of it is read from one snapshot of the database. See [dashboards and graphs](../20-using/15-dashboards-and-graphs.md) |
| `POST /v1/projects/{project}/runs` | `runs.upload` | A quorum result uploaded, the body its bytes as quorum wrote them: 201 for a new run, read; 200 with `duplicate: true` for bytes that are a run of the project already; 202 for a result of a release the platform does not hold yet, stored unread. A project that is archived takes none: 409 `project.archived`, before the result is read. The cap is [`QUORUM_PLATFORM_MAX_RESULT_BYTES`](../20-using/40-configuration.md), the body may take 2 minutes to arrive, and four are read at once. See [your first upload](../10-getting-started/30-your-first-upload.md) and [the releases read](./30-quorum-releases.md#what-is-checked-and-in-what-order) |
| `GET /v1/projects/{project}/runs` | `runs.read` | A page of the runs of the project, `limit` of them (1 to 200, 50 by default) after the `cursor` a page gave, the newest first, answered as `{ "rows": [...], "next": "..." }`, `next` absent on the last page and a `cursor` that is none 422 `request.invalid`: each one's `number`, `source`, `quorumVersion`, `view`, `status` (`read`, `stored-unread` or `refused`), `receivedAt` and `kept` |
| `GET /v1/projects/{project}/runs/{run}` | `runs.read` | A run by its number: its `provenance`, who it was `uploadedBy`, its `profiles` (the counts of each, and the `votes` the panel cast on it), its `source`, `quorumVersion`, `view` and `status`, its `refusal` (`code` and `title`) when it was refused when read, when it started, how long it took, when it was received and how long reading took, and the result's `meta` as it was stored. Another project's run, or none, is 404 `run.not-found` |
| `GET /v1/projects/{project}/runs/{run}/result` | `runs.read` | The exact bytes of the run, as they were uploaded, `Content-Disposition: attachment; filename="run-<number>.json"`, checked against their digest before they are served |
| `GET /v1/projects/{project}/findings` | `findings.read` | The queue: the project's findings as their last occurrence says, in the order of level and then the most recently seen, `q` the filter line as the person typed it, `cursor` and `limit` the page. The `rows`, each with the ids of the decisions that hold its two axes and the run it shows, `shown` of `total`, `discardedHidden`, `lastRun` and `next`. The filter has nine words, the last four, `level`, `run`, `new` and `age`, new in 0.2.0. An unknown filter word is 422 `filter.unknown`, a value it does not take, or a line with U+0000 or bytes that are no text in it, 422 `filter.invalid`; a cursor that is none a page gave, 422 `request.invalid`. See [the queue](../20-using/10-the-queue-and-triage.md#the-queue) |
| `GET /v1/projects/{project}/findings/{finding}` | `findings.read` | A finding by its number: what it is, its last occurrence with its run's number, view, head, `failOn` and related code, its `judgement` and `lifecycle`, its `decisions` and its `history`. Another project's finding, or none, is 404 `finding.not-found` |
| `POST /v1/projects/{project}/findings/{finding}/decisions` | `decisions.write` | A decision recorded, `{ "axis", "value", "reason", "locations", "note", "follows", "run", "elapsedMs" }`, 201 with the decision; it keeps the occurrence of the run named in `run`, or the last one when none is. The rules answer 422 `decision.invalid`, and a decision that does not follow the one that holds its axis 409 `decision.conflict` with that decision as `current`. A project that is archived takes no decision: 409 `project.archived`. See [a decision](../20-using/10-the-queue-and-triage.md#a-decision) |
| `GET /v1/stats/summary` | `findings.read` | The overview's tiles, of every project: `projects`, the open findings, the undecided ones (each with the queue that lists it), `judgedLast7Days`, `medianDecisionMs`, `noDecisionAfter14Days` (`count` of `of`) and `runsLast7Days` (`count`, `withGap`, `storedUnread`). See [the aggregates](#the-aggregates) |
| `GET /v1/stats/open` | `findings.read` | The open findings in groups, `by` `project` or `profile`: each group's `key`, `label` and its open, undecided, true, not exploitable, false and unreviewed counts, the most undecided first. `by=profile` needs `project`, and `by=project` takes none: else 422 `request.invalid` |
| `GET /v1/stats/runs` | `runs.read` | The last runs that were read of the `project` it names, which it needs, `last` of them (1 to 100, 20 by default), the oldest first: what each kept, how many of those it found first, what it did not see again, the gaps it lists, what it reviewed of its files, how long it took and, in a full result, the tokens and cost it states |
| `GET /v1/stats/age` | `findings.read` | The open undecided findings in four bins of whole days since first seen, `0-7`, `8-30`, `31-90` and `91-`, of the `project` it names or of every project without it |
| `GET /v1/stats/judgement-time` | `findings.read` | For each of the last `weeks` weeks (1 to 52, 12 by default), Monday to Monday in UTC, of the `project` it names or of every project without it, the findings whose first judgement by a person was made in it, and the median and the 90th percentile of the time from a finding being first seen to that judgement |
| `GET /v1/stats/held` | `findings.read` | How often the kept findings a person judged held, in groups `by` `agreement`, `level` or `profile` of the `project` it names, which it needs, each with the Wilson interval of its share once it holds 5 judgements, and the kept findings the graph leaves out: `notCounted.undecided` with the queue that lists it (`status:all judgement:undecided list:kept`), and `notByAPerson` |
| `GET /v1/attention` | `findings.read` | What wants a person first, at most 8 items: runs that were refused or stored unread, a run whose result lists gaps, findings new in the last run that nobody judged and open findings undecided for more than 30 days |

`GET /auth/login` and `GET /auth/callback` are navigations, not calls of the API, and are not in the document; the other routes are.

## The aggregates

The dashboards are drawn from seven read operations that answer what the findings and the runs add up to, so that no page counts what the server can.

**One state.** Each answer is read in one repeatable-read snapshot of the database, and carries `asOf`, the time every number of it is of, so that the parts of one answer never disagree. What a finding is now, its last occurrence, the judgement and the lifecycle that no later decision follows, is defined once, in the [view `finding_state`](./20-data-model.md#what-a-finding-is-now), and every count reads it: a count and the list that shows it cannot mean different things by "open" or "undecided". A not exploitable judgement whose 180 days have run out reads as undecided in every count, as in the queue.

**A count carries the filter that lists it.** Where a queue lists exactly the findings a count counts, the count is an object, `{ "count": 12, "filter": { "project": "acme-payments", "q": "status:open judgement:undecided age:8-30" } }`: `q` is the line the queue's `q` takes, and `project` is the project's slug, absent for the queue across projects. The open findings of a summary, `{ total, byProfile, filter }`, and each profile's `{ profile, count, filter }` are counts of this shape too. A count that no filter lists carries none, and the web app draws it as a number, never as a link. A test asks the queue each filter of every count and holds the two numbers equal.

**The project.** `project` names a project by its slug. A slug the organization does not hold is 404 `project.not-found`, as it is for another organization's project, and a request that needs a project and names none is 422 `request.invalid`. The operations that take it optionally answer for every project without it, the archived ones left out: with `project` naming an archived project, they answer for it as they did before it was archived. Every operation but `/v1/stats/runs`, which needs `runs.read`, needs `findings.read`.

**Judgements counted.** The held graph and the judgement time count what a person judged: true, not exploitable and false, a rule's or a model's none, an unreviewed finding judged true never, so that a share is not drawn from the platform's own guesses. A group with fewer than 5 judgements has no interval, and a week with fewer than 5 first judgements says `belowMinimum`.

**Refusals.** A `by` that is not a word of the operation, a `last` or `weeks` out of its range and a missing `project` are 422 `request.invalid`.


## Permissions

**Every route names the permission it needs.** The server's mux is built from one registry and from nothing else, so a handler that was never registered answers nothing, and a route that names no permission, or one nothing defines, cannot be registered at all: the server does not start. A permission is `public`, `session` (anyone signed in, with a role or without), or an atom of the roles' table. In the document the permission is each operation's `x-permission`.

A route whose permission nothing checks is refused, never served. A route that needs a session answers 401 `auth.required` to a request with none, and 401 `auth.session-ended` to one whose session has ended. The sign-out is the one route of a session's permission that asks for the session's cookie alone, so a person can always sign out. A route that needs an atom of the roles' table is decided by one checked function before its handler runs: it reads the role the person holds in the organization at each request, so a role that was lowered ends the next request, and answers 403 `authz.denied` when the role does not hold the permission, the same for every project, which inherits it. For a route of a project, the project the path names and the role are read in one transaction, so they are one snapshot, and a read that fails refuses the request and never lets it through. [Roles and members](../20-using/30-roles-and-members.md#the-permissions) lists what each role holds. A public route never makes the platform look a session up.

## What every request goes through

- **The Host.** A request whose `Host` is not the platform's public address is answered 421 `request.wrong-host`, so a name that DNS rebinding points at the platform finds no API.
- **A path of text.** A path that, decoded, holds U+0000 or bytes that are no UTF-8 names no route, whatever it would name otherwise: it is answered 404 `route.not-found` before a session is looked up or a handler reads it, so no project's slug the database cannot hold as text ever reaches it.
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
| `project.not-found` | 404 | `No such project.` |
| `run.not-found` | 404 | `No such run.` |
| `finding.not-found` | 404 | `No such finding.` |
| `project.slug-taken` | 409 | `Another project of the organization is called <slug>.` |
| `project.archived` | 409 | `<slug> is archived: it takes no new result.` |
| `project.repository-invalid` | 422 | `The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.` |
| `upload.too-large` | 413 | `The result is over the platform's cap of <cap>.` |
| `upload.too-complex` | 422 | `The result holds more values, or nests deeper, than the platform reads in one upload.` |
| `upload.not-json` | 422 | `The file is not JSON.` |
| `upload.not-a-result` | 422 | `The file is not a quorum result: it has no meta.version, or one that is no semantic version.` |
| `upload.older-release` | 422 | `The result is of quorum <version>, older than <first>, the first release this platform reads: review again with quorum <first> or later.` |
| `upload.judged` | 422 | `A judgment's result measures the panel, not the code: upload a review's result.` |
| `upload.not-valid` | 422 | `The result is not one quorum <version> writes, at <path>.`, or, for a rule a schema cannot hold, `The result is not one quorum <version> writes, at <path>: <the rule's words>.` |
| `upload.busy` | 429 | `The platform is reading 4 results already: try again in a few seconds.`, with `Retry-After: 5` |
| `filter.unknown` | 422 | `Unknown filter <word>: use status, judgement, profile, list, file, level, run, new or age.` |
| `filter.invalid` | 422 | `Filter <word> takes <what it takes>.`, such as `Filter status takes open, resolved or all.`, or `The filter line may not hold U+0000 or bytes that are no text.` |
| `decision.invalid` | 422 | `<field>: <rule>`, such as `locations: checked-elsewhere needs 1 to 16, each path:start-end` |
| `decision.conflict` | 409 | `Someone decided this finding since you opened it.`, with `current`, the decision that won |
| `member.not-found` | 404 | `No such member.` |
| `member.last-admin` | 409 | `The organization keeps at least one admin.` |
| `request.cross-site` | 403 | `This request did not come from the platform's own page.` |
| `request.wrong-host` | 421 | `This address is not the platform's.` |
| `request.too-large` | 413 | `The request is over the platform's cap of <cap>.` |
| `request.timeout` | 408 | `The request did not arrive within <timeout>: try again.` |
| `request.invalid` | 400 or 422 | `The request is not valid: <where and why>.` |
| `request.throttled` | 429 | `Too many reports: try again in a second.`, or, beginning a sign-in, `Too many sign-ins begin at once: try again in a second.` |
| `internal` | 500 | `Something went wrong on the platform's side; its log holds request <id>.` |
| `request.abandoned` | 499 | `The request was abandoned by its client.` |

`<cap>` is the operation's limit, written in bytes, KiB or MiB. A refusal of an upload names its cause and nothing of the document: `<path>` is a place in it, written as [the releases page](./30-quorum-releases.md#what-is-checked-and-in-what-order) says, and `<version>` a semantic version of at most 64 characters. `request.invalid` names where the request is wrong and why, as Huma finds it, and never repeats the value the client sent. The codes of the routes that arrive later are added here with them.

A request whose client went away before its answer, as a person who moves on while a page loads, is no failure of the platform's: it is 499 `request.abandoned`, which no client reads, so it is seen in the log and the metric alone. Its log line is at INFO, `a request was abandoned by its client` with the request's id, and the request's own line and `quorum_platform_http_requests_total` carry the code 499, so that an alert on ERROR lines or on 5xx does not count it. A deadline that passed, or a cancellation the request's own context did not see, stays `internal`.
