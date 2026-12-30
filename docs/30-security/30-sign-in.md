# Sign-in and the policy

This page is about what stands between a person's browser and the platform: how a person signs in through the identity provider and stays signed in, how they confirm that it is them before a change of who can do what, how a person signs in on one machine with no provider, how a person allows the sign-in of a terminal that has no browser, and the content security policy the web app runs under.

## Signing in

The platform signs people in through your OpenID Connect provider, Keycloak for one, as a backend-for-frontend: the platform is the provider's client, and the browser is not. **Every token the provider issues stays on the server.** The browser holds one cookie, which names a session and nothing else.

**The client is confidential.** The platform authenticates to the provider's token endpoint with its client's secret, sent as HTTP Basic (`client_secret_basic`), and uses the authorization code flow with PKCE, `S256`. It asks for `openid profile email`, and its redirect URI is the public URL's, exactly: `https://platform.example.com/auth/callback`.

1. The sign-in page's button opens `GET /auth/login?return=<path>`. The platform makes a state, a nonce and a PKCE verifier, keeps them for ten minutes in the database, the state by its hash, gives the browser a cookie that binds the sign-in to it, and sends the browser to the provider's authorization endpoint. When the provider was not reached at start and the request is a browser's navigation, one that asks for an HTML page, the browser is sent to `/sign-in?failed=unavailable`, which says so in the app's words (a [step-up](#confirming-it-is-you)'s address holds the way back too); any other caller is answered 503 `auth.unavailable` as a problem.
2. The person signs in at the provider, which sends the browser back to `/auth/callback`.
3. The platform reads the sign-in it began and deletes it, so a state serves once. It checks that the browser holds the binding cookie and that the answer names the platform's issuer, exchanges the code with the verifier, and verifies the ID token: its signature, issuer, audience, expiry and nonce. It writes the person by issuer and subject, begins a session, and sends the browser back to the path it started from.

`return` is a path of the platform's own origin, or it is the root: an address of another origin, a scheme, a second slash, a backslash or a path of the sign-in itself all become `/`.

**At start the platform reads the provider's discovery document,** and refuses to start, with exit code 2, when the document names another issuer than `QUORUM_PLATFORM_OIDC_ISSUER`, or does not state PKCE S256:

```text
QUORUM_PLATFORM_OIDC_ISSUER: the provider does not state PKCE S256: require it on the client (Keycloak: Advanced, Proof Key for Code Exchange, S256)
```

A provider that does not answer is no reason not to start: `/readyz` answers `not ready: the OIDC issuer did not answer`, the log says why, and the platform asks again every 10 seconds. Every call to the provider goes through one client, which trusts the system's roots and the certificates of `QUORUM_PLATFORM_OIDC_CA_FILE` beside them, waits 10 seconds at most, and follows no redirect.

### When a sign-in is refused

The callback sends the browser to the sign-in page with the cause, `/sign-in?failed=<cause>`:

| Cause | When |
| --- | --- |
| `expired` | No sign-in of this browser's waits for this answer: it took longer than ten minutes, the link was used already, or it was begun in another browser |
| `refused` | The provider refused, with `&code=<word>`: its error code when it is one of RFC 6749's, such as `access_denied`, and `an error` for anything else, so nothing the provider wrote reaches the page |
| `issuer` | The answer names another issuer than the platform's, or names none while the provider states it always does (RFC 9207's `iss`) |
| `exchange` | The provider did not exchange the code |
| `token` | The ID token did not verify: its signature, issuer, audience, expiry or nonce |
| `step-up-person` | A step-up, and another person signed in |
| `step-up-time` | A step-up, and the provider did not say when the person signed in, or said a time from before the question |
| `step-up-strength` | A step-up, and the sign-in is not of the strength `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` names, or the provider says that the person cannot reach it (`unmet_authentication_requirements`) |

Whatever refuses a [step-up](#confirming-it-is-you), its address holds `step-up=true` and the `return` it was begun with too, and the session it was asked from is as it was.

The log has a line for each refusal, with the cause and, for an exchange or a token, what failed. It never holds the code, the state or a token.

The sign-in page has no card and no bar: a half circle of 31 free seats, one of them filled, with the product's name in its hollow, or under it where the window is too narrow to hold both, and below, centred, the title `Sign in to quorum-platform`, the line `Your organization's findings, kept across runs and triaged.` and the button, `Sign in with <the provider's host>`. The seats are decoration, which a screen reader is told nothing of. The cause of a refusal, `Sign-in failed: <cause>.`, is said over the button in an alert with the mark of a refusal, and the words are drawn as text, so nothing the address says reaches the page as markup. `Your session ended: sign in again.` is said the same way with the mark of a piece of news: it is no failure. The one-machine page is built alike, with the field of its code in the button's place.

**A sign-in is bound to its browser.** `GET /auth/login` gives the browser a cookie, `__Host-Http-qp-login`, whose value only that browser holds: the state sent to the provider is its hash. A callback opened in a browser that does not hold it is refused as `expired`, so nobody can send a person a callback of their own and sign them in to someone else's account. That cookie is `SameSite=Lax`, the only one that is, since the callback is a navigation from the provider's site; it lives ten minutes and is cleared at the callback.

**A sign-in begins when the person asks for it.** A provider that holds a session of theirs may sign them in without a word, so when the browser says that a page of another site opened `GET /auth/login` (`Sec-Fetch-Site`), the person is sent to the sign-in page instead, with their `return`, and its button begins it. A person who is signed in already is sent to their `return` and begins nothing, since a second session would leave the first one alive with no browser that holds it: only a [step-up](#confirming-it-is-you) begins another, and it ends the one it was asked from.

**Beginning a sign-in is bounded.** Anyone may begin one before signing in, and each writes a row, so a server begins at most ten a second, after a burst of ten, and the eleventh within the second is refused, 429 `request.throttled` with `Retry-After: 1`. At most 10 000 sign-ins wait for their callback at once, whichever server began them: past that a sign-in is refused, 503 `auth.unavailable`, `Too many sign-ins are under way: try again in a few minutes.`, and the log names the cap. Neither writes anything.

## The session's cookie

```text
Set-Cookie: __Host-Http-qp-session=<32 random bytes in base64url>; Path=/; Max-Age=43200; HttpOnly; Secure; SameSite=Strict
```

- **`__Host-`** holds the cookie to the platform's own origin over https, on the root path and with no `Domain`, so a neighbouring subdomain can neither set it nor read it. The `Http` of the newer prefix holds it to `HttpOnly`, and a browser that does not know that prefix still applies the rules of `__Host-`.
- **`HttpOnly`**: no script reads it, the app's own included.
- **`SameSite=Strict`**: a request another site makes carries no session. The web app's shell is public, so the navigation the provider sends back needs none: the app's own requests that follow it carry the cookie.
- **`Max-Age`** is the session's absolute life, `QUORUM_PLATFORM_SESSION_MAX`, in seconds.

The value is a random id, 32 bytes from the system's source of randomness. The database keys the session by the id's SHA-256, so a copy of the database holds no cookie.

**When the public URL is https and names another host than this machine, every response carries `Strict-Transport-Security: max-age=31536000`.** A browser that opened the platform once reaches it over https alone for a year, so its `Secure` cookie never meets a plaintext origin. On this machine's own names, `localhost`, `127.0.0.1`, `[::1]` and any other loopback address, there is no such header, over https or http: a browser keeps it by host and not by port, so a year of it for `localhost` would force https on every port of the machine, the one-machine mode's `http://localhost:8080` included.

**With an issuer, the public URL is https, on the loopback too.** A browser may drop a `Secure` cookie on an `http` origin, `http://localhost` included: WebKit does, and the sign-in would then fail as `expired`, for want of the cookie that binds it. So the platform refuses to start with an issuer and an `http` public URL, or with none set, since the default is `http://localhost:<port>`:

```text
QUORUM_PLATFORM_PUBLIC_URL: is http://localhost:8443, and the OIDC sign-in's cookies are Secure, which a browser may drop on http, on the loopback too: set QUORUM_PLATFORM_PUBLIC_URL to https://localhost:8443, since the sign-in's cookies need https
```

To try the sign-in on one machine, serve the app's port over TLS, with `QUORUM_PLATFORM_TLS_CERT_FILE` and `QUORUM_PLATFORM_TLS_KEY_FILE`, and open its `https://localhost` address.

## The custom header

A request that changes something, of any method but `GET` and `HEAD`, must carry `X-Quorum-Platform: 1` and, where the browser sends fetch metadata, `Sec-Fetch-Site: same-origin`; otherwise it is refused, 403 `request.cross-site`. A form on another site cannot add a header, and a script on another site cannot add one without a preflight the platform never answers, so the cookie alone changes nothing. Signing out is such a request, so no other site can sign a person out. The callback is exempt: it is a navigation from the provider.

## How long a session lives

| Setting | Default | The session ends |
| --- | --- | --- |
| `QUORUM_PLATFORM_SESSION_IDLE` | `1h` | After this long without a request |
| `QUORUM_PLATFORM_SESSION_MAX` | `12h` | This long after it began, whatever the provider says |

The time of a session's last request is written at most once a minute, so the idle time is counted to within a minute. A request of a session that has ended is answered 401 `auth.session-ended`, the session's row is deleted and its cookie cleared, and the app opens the sign-in page with `Your session ended: sign in again.` Every ten minutes the platform deletes the sessions, the sign-ins and the one-time codes that have ended.

**The defaults are within what NIST asks of a sign-in with two factors.** At its second assurance level, SP 800-63B-4 asks that a session last 24 hours at most, and one hour at most without activity: 12 hours and one hour are within both. A deployment may set longer times, and nothing in the platform holds it to these.

**A person may have any number of sessions at once,** one for each browser they signed in with, and no page lists them. Each ends by its own sign-out, when it is idle, at its end, or when the provider refuses its refresh. An admin who wants somebody out takes their roles away, which every session of theirs reads at its next request, and ends their sessions at the provider.

## Tokens, refresh and rotation

**No token reaches the browser.** The provider's access, refresh and ID tokens are kept in the session's row, sealed with AES-256-GCM under the session key, with the hash of the session's id as associated data, so tokens moved to another session's row do not open there. The row keeps the key's id beside them, the first 8 hex digits of the key's SHA-256.

**When the access token has expired, the next request refreshes it, once.** On one server, the requests of a session that find its access token expired share one refresh and wait for it holding no database connection. Across servers, the session's row is locked for the refresh, so the second server finds the token the first refreshed. The platform keeps the refresh token the provider rotates in. A refresh is the provider's word that the person may still be signed in: when it answers `invalid_grant`, because the person was disabled or signed out there, or because a refresh token was used twice, the session ends. **A person disabled at the provider is out within the access token's life.**

A provider that does not answer a refresh is no word either way: the requests waiting on it are refused together, 503 `auth.unavailable`, `The identity provider did not answer: try again in a few seconds.`, and the session is kept for when it answers. When the call itself failed, the provider out of reach or answering with a 5xx status, then for the next 5 seconds a request of any session that needs a refresh is refused at once, and the provider is not asked again, so a provider that has gone quiet is not waited for by each request in turn. Any other refusal than `invalid_grant` is answered the same way, for that session alone: the others go on refreshing.

**A provider that issues no refresh token ends each session with its access token.** Keycloak issues one to the platform's client, unless the client's Advanced, OpenID Connect Compatibility Modes, `Use refresh tokens` is off. Most other providers issue one only to a client that asks for the scope `offline_access`, and this version asks for `openid profile email` alone. Without a refresh token the platform cannot ask the provider whether the person may stay, so when the access token expires the session ends, 401 `auth.session-ended`, and its person signs in again: a person disabled at the provider is out within the access token's life all the same. The provider is not asked, and no other session waits for it. The log says it once, at the first such sign-in, with the setting to look at:

```text
the identity provider issued no refresh token, so each session ends when its access token expires
```

Rotation needs the provider's side too: [the Keycloak client](../10-getting-started/20-deploy-on-kubernetes.md#the-keycloak-client) revokes a refresh token once it is used.

## A new session key

`QUORUM_PLATFORM_SESSION_KEY_FILE` holds 32 random bytes in base64, such as `openssl rand -base64 32` writes. **A new key ends every session sealed under the old one:** their key's id is no longer the platform's, so the next request of each is answered `auth.session-ended`, and its person signs in again. That is how to sign everyone out at once, and what to do when the key may have been seen.

## Confirming it is you

**A change of who can do what needs a sign-in from the last ten minutes.** Such a change outlives the session that made it: a role given from a browser left open is still there once the browser is closed. Ten operations ask for it, and the document marks each with `x-step-up`:

- a role in the organization (`PUT /v1/admin/members/{principal}`) or on a project (`PUT /v1/projects/{project}/members/{principal}`, `PUT /v1/projects/{project}/teams/{team}`);
- a team made, renamed or deleted (`POST /v1/teams`, `PATCH` and `DELETE /v1/teams/{team}`), and a person put in one or taken out (`PUT` and `DELETE /v1/teams/{team}/members/{principal}`);
- a CI trust binding saved or removed (`PUT` and `DELETE /v1/projects/{project}/trust-bindings/{binding}`).

With an older sign-in each is refused, 403 `auth.step-up-required`, `Confirm it is you first: this needs a sign-in from the last 10 minutes.`, and writes nothing. The question comes last, after the role is checked, so nobody is asked to sign in again for an act they may not do. Every other act asks for the session alone.

What counts is when the person signed in, as the provider says it in the ID token's `auth_time`, and not when the session began: a provider that signs a person in from a session of its own gives a new session here and an old `auth_time`. A request, a refresh and a newer `auth_time` in a refreshed ID token change nothing. `GET /v1/me` answers it as `stepUp`: `secondsLeft`, for how long such a change is still taken, and `how`, `provider` or `code`.

1. `GET /auth/login?step-up=true&return=<path>` begins a sign-in that asks the provider to ask the person again, whatever session it holds of them (`prompt=login` and `max_age=0`), and, when `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` names a strength, to be of it or to fail (`claims`, with `acr` as an essential claim). The platform keeps who asked and from which session with the sign-in it began, since the session's cookie is not sent with the provider's answer.
2. The answer is checked as every sign-in's is. It is then taken when it is of the same person, when its `auth_time` is no more than a minute older than the question, which is what the two clocks may differ by, and when its `acr` is the one named, to the letter.
3. A new session begins and the old one ends, in one transaction, and the browser goes back to `return`. [The audit trail](./40-the-audit-trail.md) records it as `session.began` with `stepUp` `true`.

**The pages ask before they send.** The app counts the seconds `stepUp` gives, and for a change of who can do what with less than 30 of them left it opens a dialog in place of the request, `Confirm it is you`, whose way on is step 1's address. A refusal of the platform's opens the same dialog. The app does not repeat the change once the person is back, since they may have been away for minutes: it puts the focus on the control they had chosen, whose id and page it kept in the tab's `sessionStorage`. Neither that nor the dialog decides anything: the platform checks each change by itself.

**A step-up that is refused ends on the sign-in page,** under the title `Confirm it is you`, which says why and has two ways on, `Sign in again` and `Go back`. A person who is signed in is shown that page for a refused step-up, and in the one-machine mode for the code of one, and is sent on to the app from it otherwise.

**An ordinary sign-in counts too,** for ten minutes, when it is of the strength named. The words `step-up=true` in an address make no session count for more: what a session counts for is what its ID token says.

**Without a strength, the platform cannot tell a passkey from a password.** It checks that the person signed in again, and takes any way the provider allowed. A provider that does not say `auth_time` leaves every sign-in with no known time, and an `auth_time` more than a minute ahead of the platform's clock is no known time either: such a change is then refused, and the step-up with `step-up-time`.

**On one machine** a new one-time code is the step-up: the code typed with a session open begins a new session and ends that one, and its time is the moment it was typed. `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` is refused in this mode, where no provider could be asked for a strength.

## A new issuer

A session belongs to the issuer its person signed in through. **When `QUORUM_PLATFORM_OIDC_ISSUER` changes, every session begun under the previous issuer ends** at its next request, `auth.session-ended`, though the session key stays, and its person signs in through the new one. Signing out of such a session names the new provider's end-session URL with the client's id and no hint: the session's ID token was issued by the previous provider, and it goes to no other.

## Signing out

`POST /auth/logout` deletes the session's row, clears its cookie, and answers where the browser goes next:

```json
{ "endSessionUrl": "https://keycloak.example.com/realms/example/protocol/openid-connect/logout?id_token_hint=<the ID token>&post_logout_redirect_uri=https%3A%2F%2Fplatform.example.com%2F" }
```

The app opens it: the provider ends its own session and sends the person back to the platform's root. The ID token the session kept is the hint, the one token that leaves the server, and it goes only to the provider that issued it. A provider with no end-session endpoint is answered with the root alone.

**A person can always sign out.** The sign-out asks for the session's cookie and nothing more, and asks the provider nothing, so it ends the session in whatever state it is: while the provider does not answer a refresh, once the session has been idle too long or reached its end, and even when its row is already gone, in which case the end-session URL names the client, `client_id=quorum-platform`, in place of the hint. The provider's own session is ended either way. A request with no session's cookie at all is answered 401 `auth.required`.

`GET /v1/me` answers who is signed in: the person's `name`, the `issuerHost` they signed in through, their `subject` there, the `mode`, their `role` in the organization and its `permissions`, which stay empty while they have none there, `projects`, on how many projects they hold a role of their own or a team's, and `stepUp`, for how long [their sign-in is recent](#confirming-it-is-you). Only for a person with no role anywhere, it answers `noAdmin`: whether the organization has no admin that this issuer signs in, which is what tells the no-role page to name the bootstrap variable. [Roles and members](../20-using/30-roles-and-members.md) says what each role holds and who gives it.

The no-role page is built as the sign-in page is. The identity stands on a line of its own in monospace, so that it is copied as it is, and one click selects all of it. It has three buttons: `Copy`, first, which copies the identity; `Check again`, which reads `GET /v1/me` once more and says `Still no role. An admin gives it on the Members page.` when nothing changed; and `Sign out`. The page reads it again, without a click, when its tab regains the focus, so a person an admin has just given a role, in the organization or on one project, is taken on to the projects page as soon as they come back. A read of the session is not asked again while one is under way, and a session that has ended sends the person to the sign-in page.

## The one-machine sign-in

With no `QUORUM_PLATFORM_OIDC_ISSUER`, nothing signs people in but a code: [Try it on one machine](../10-getting-started/10-try-it-on-one-machine.md) runs it. The mode is for the one person who holds the console, so everything about it keeps the network out.

The page is built as the sign-in page is: `One-time code` is a monospace field that a browser may fill as a one-time code, `Sign in` is the button, `Print a new code` is the secondary one, and what became of either is said under them, in a region the page holds before it has anything to say. After a session that ended, `Your session ended: sign in again.` stays over the field for as long as the page is open.

**The code.** Twelve characters of Crockford's base32 from the system's source of randomness, 60 bits, printed in three groups of four on the console, standard error, beside the log's records and never through the logger:

```text
sign in at http://localhost:8080/sign-in/local with the code ABCD-EFGH-JKMN (valid 10 minutes, once)
```

A supervisor that keeps standard error, as `docker logs` or the journal does, keeps that line too, and the code in it signs in until it is used or expires: whoever can read what the supervisor kept within those ten minutes holds the console.

The database keeps its SHA-256 and nothing else, and the platform compares what is typed with each live code's hash without stopping at the first. A code is good for ten minutes and for one sign-in: of any number of requests that bring it at once, one signs in and the others are refused. **A try that matches no live code is counted against every one of them, and five end them all**, a code of no shape included, so an attacker who reaches the port has five guesses at 60 bits for each code a person asks for. Another code is printed when the sign-in page asks, `POST /auth/local/code`, and at most once a minute for the whole platform: it is 429 `auth.code-too-soon` before that. The first is printed at each start. Codes already printed stay good until they are used, end or die of their tries.

**What a refusal says.** A code that is wrong, used, expired or dead of its tries is the same answer, 401 `auth.code-invalid`, `That code is not valid: it may be used, expired or mistyped.`, so the refusal tells nobody which. Like every request that changes something, both routes need the platform's own page: the `X-Quorum-Platform: 1` header, and a same-origin fetch, so a page on another site can neither guess a code nor make the console print one.

**The person.** The code signs one principal in: issuer `local`, subject `admin`, named `Local admin`. At every sign-in the platform gives them the `admin` role, whatever admins the organization has, so that a database that was used under an issuer first, with its admins already, does not lock them out. The role is written for that principal alone, over any lower role it holds, and as the last admin stays, they stay the one admin who can sign in. An admin of an issuer, whom no one can sign in as in this mode, is not counted: [a database that changes mode](../20-using/30-roles-and-members.md#a-database-that-changes-mode) says what that means in each direction.

**Where it answers.** The local routes answer in this mode alone: with an issuer they are 404, `route.not-found`, before their request is read. The platform listens on the loopback, or in a container whose port is published on the host's loopback, and its Host check admits the three loopback names with the port, `localhost`, `127.0.0.1` and `[::1]`, and nothing else, so a name that DNS rebinding points at the machine finds no sign-in.

**The cookie.**

```text
Set-Cookie: qp-session=<32 random bytes in base64url>; Path=/; Max-Age=43200; HttpOnly; SameSite=Strict
```

It differs from the cookie of the other mode, above, in two words: **no `__Host-` prefix and no `Secure`**. Browsers differ on both on `http://localhost`, a Linux WebKit drops a `Secure` cookie on a loopback `http` origin, and the platform cannot see a browser refuse a cookie, so this mode sets the one cookie every browser keeps. It is `HttpOnly`, `SameSite=Strict` and without a `Domain` all the same, and set on a loopback origin alone: a public URL that is none signs no one in, and spends no code. The start log's `sign-in` line says it, as the platform page's does: `a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix`.

Everywhere the platform reads the session's cookie, the sign-out's check included, it reads the name of its mode, so `qp-session` is no session in the other mode, and `__Host-Http-qp-session` is none in this one. The session itself is the same row, of mode `local`, keyed by the cookie's SHA-256, ended when idle, at its absolute end or when it signs out, as in [the other mode's lifetimes](#how-long-a-session-lives). It keeps no token, since there is no provider: signing out answers `/` as where the browser goes next.

## The device sign-in

A terminal with no browser, `quorum-runner` run by a person at their own prompt, submits a result to a project as that person, once the person has allowed it on the project's page. The platform runs the device grant of RFC 8628 itself: an identity provider's own device grant would sign a person in to the provider and not to a project, and the one-machine mode has no provider at all. The person is signed in as usual, through the provider or with the one-time code, and the terminal never sees their session.

1. **The terminal begins.** `POST /auth/device` names the client, `quorum-runner`, and the project, and answers a device code, a user code, the address of the project's page and two numbers: `expires_in`, 600, and `interval`, 5. It is public, it takes the state-change header, and it shares the token service's limit per source. A well-formed start is answered alike whether its project exists, is archived or does not exist, so that a caller who is signed in to nothing cannot tell which projects the organization has. A sign-in begun for a project that does not exist, or that is archived, is kept with no project: its polls wait and end as any other's do, and no person can allow it, not even once the project is added or restored. A mistyped project is said on the page that the person opens, and not on the terminal.
2. **The code.** The device code is 32 random bytes, which only the terminal holds. The user code is eight letters of `BCDFGHJKLMNPQRSTVWXZ`, twenty consonants with nothing to read as a word or to mistake for another, shown as two groups of four, `WDJB-MJHT`. The platform answers no `verification_uri_complete`: a link that carried the code could be phished, and the person types it instead. A code lives 10 minutes, and no other sign-in of the project that waits holds the same user code. **The database keeps the SHA-256 of each and never a code**, the user code normalized first, in upper case with no dash or space, so that a person may type it as they please.
3. **The person looks, then allows it.** The person opens the project's page, `<public URL>/projects/<slug>/device`, and types the code. The page asks the platform what it holds for it, `POST /v1/projects/{project}/device-sign-ins/check`, which answers when the terminal began and changes nothing, and shows the request: `quorum-runner asks to submit results to <project> as <your name> for 10 minutes. It was started <how long ago>.` Then the person chooses `Allow` or `Deny`, two plain buttons with neither the default, so that Enter allows nothing: `POST /v1/projects/{project}/device-sign-ins`. A person who types a code they were handed, and presses Enter, has been shown what it asks and has allowed nothing. The code is in the body of both requests and in no address, so that no gateway's log holds it. Both need `runs.upload` on the project, the permission of the token the decision gives: a triager or an admin, and a viewer is 403 `authz.denied`, which the page says as a role and no form. A project that is archived allows none, 409 `project.archived`. The first decision of a code is the only one: a code that was decided, that ended, or that no sign-in of the project waits under is 404 `device.unknown-code`, whichever it is, for the check as for the decision.
4. **Wrong codes are counted.** The check and the decision share the count. A person's fifth wrong code in 10 minutes, over both, is the last the platform reads: the next, whether it is right or wrong, is 429 `request.throttled` with `Retry-After`, until the oldest of the five is 10 minutes old. The count is **per person and per pod**: it is the person's and not their session's, which a person starts at will, and a pod keeps it in its memory, so a platform of N pods reads up to 5 N, a pod that restarts forgets it, and a pod drops what it kept after 10 minutes. A right code does not count. At 20 to the 8th codes, 5 tries and 10 minutes, a person who is signed in guesses a code that waits with a chance of about one in five billion.
5. **The terminal polls.** `POST /v1/token`, with the device grant, no faster than the interval. A sign-in that waits is 400 `token.authorization-pending`, and one polled before its interval ended is 400 `token.slow-down`, which makes the interval 5 seconds longer from then on. A sign-in that was denied is `token.access-denied`, one that ended unallowed is `token.expired`, and one that was used, or that was never started, is `token.invalid-grant`. An allowed one gives **one submit token, once**: the sign-in moves from allowed to used in the one statement that returns the person, so that two polls at once give one token and the other is refused as a code that was used. Every terminal behind a Gateway has the one address, and counted, the polls of an organization's terminals would spend the allowance of all, so the poll of a sign-in that is pending or allowed, that has not ended, and that comes when its interval has ended is **not counted** against the limit per source, for as long as the pod's allowance of such polls lasts, 1,200 a minute with 100 at once, which is 100 terminals at their interval: a poll past it is counted like any request, so that what is not counted is bounded in total. Every other poll is: one that comes sooner than the interval, whose `slow_down` is only advice to a client that obeys it, so that a terminal that ignores it meets the limit, one of a sign-in that was used, denied or ended, and one of a code that no sign-in holds, so that a flood of made-up codes meets the limit as well. The platform reads the form and looks the sign-in up before it counts the poll for at most 4 requests at once; a fifth is counted first.

**The token is the person's.** It is for the project of the sign-in and it holds `runs.upload`, which is what the route of an upload asks, and nothing else: it cannot allow a code, nor read what a session reads. It lives 10 minutes from the allow, whenever the terminal takes it, so that the time the page names when the person allows a code is the token's end. A run it submits is an `upload` by that person, and the page shows it as it shows any upload. The platform reads the person's role at **each use** of the token, as it reads a session's, so a person whose role no longer holds `runs.upload` finds the token refused, 403 `authz.denied`, or 404 `project.not-found` when no role on the project is left to them, and finds it good again when the role is back, until its ten minutes end.

**What the log holds.** The outcome of a poll, never the code it carried, a hash of it or the token it gave; for a start and a decision, the project's slug, which the line of a start leaves out when the project does not exist or is archived. It never names the person, nor a code typed, right or wrong.

## The policy

The web app's shell, the page every path of the platform shows that is not the API's, the sign-in's or an asset, carries this policy, with a nonce of its own in two places:

```text
Content-Security-Policy: default-src 'none'; script-src 'nonce-<N>' 'strict-dynamic'; style-src 'self' 'nonce-<N>'; img-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; require-trusted-types-for 'script'; trusted-types vue; report-uri /v1/csp-reports; report-to csp
Reporting-Endpoints: csp="/v1/csp-reports"
```

Everything is refused unless a directive allows it. The app's code runs because its script tags carry the nonce; a script that the app's code then loads is trusted by `strict-dynamic`, and nothing else is, so a script an attacker manages to put in a page has no nonce and does not run. The app makes requests to its own origin and draws nothing from any other: no image, no font, no frame, no request to a third party. It loads no font at all, since it uses the system's.

**Every other response carries a policy too**, the API's, the sign-in's and every error's: `default-src 'none'; frame-ancestors 'none'; base-uri 'none'`. A response that is data has nothing to run, so nothing is allowed.

## The nonce

A nonce is a value the policy and the page's own tags share, and an attacker cannot guess. **Each response of the shell holds a fresh one**: 16 bytes from the system's source of randomness, written in base64 without padding, which is 22 characters.

The web app is built with the word `QP_CSP_NONCE` where a nonce goes: Vite writes it into every script, style and preload tag of the shell, and into a meta tag its runtime reads for the tags it adds later. At start the platform splits the built shell on that word once, and each response joins the parts around its own nonce. A build whose shell holds no such word is refused when the platform starts, since under this policy it would be a blank page.

**The shell is never cached**, because its nonce is fresh for each response: `Cache-Control: no-store`. The files under `/assets/` have a hash in their names, so a response never changes and may be kept for good: `Cache-Control: public, max-age=31536000, immutable`.

Reka UI, the library of the app's dialogs, menus and tooltips (the toasts are vue-sonner's), writes one `<style>` element when one of its scrolling lists (a select's or a combobox's) opens; no part the app draws does it today, since every select is the native one. The policy lets such an element run only with the nonce, so the app hands the nonce to the library once, from the meta tag, and a part added later wears it. No template of the app has a `style` attribute: its styles are classes.

## Trusted Types

`require-trusted-types-for 'script'` makes the browser refuse to turn a string into code or markup through the places that do it, such as `innerHTML`: a value goes there only through a policy, and `trusted-types vue` names the one policy that may exist. Vue creates it for the static parts of its compiled templates, and the app's own code never calls one.

The app renders text as text. A lint rule makes `v-html` an error, so no string a model, a diff or a person wrote is ever read as markup.

**The browser suite checks it in Chromium, Firefox and WebKit.** It opens each primitive the app uses, the switcher's popover, the menus, the dialogs, the tooltip and the toast, under the enforced policy. It then writes a string through `innerHTML` and sees the browser refuse it with a `TypeError`. A browser that does not enforce Trusted Types ignores those two directives, and the rest of the policy holds.

Two checks hold the whole suite, not one spec. The first is the page's own: every spec of the suite fails when a page it opened saw a `securitypolicyviolation` event, whatever the spec was about, which is how Chromium is held, since a headless Chromium never delivers its reports. The second is the count of reports: the last spec of each browser reads `quorum_platform_csp_reports_total` and expects none, which holds what Firefox and WebKit sent. The suite also draws a result made of quorum's hostile inputs and of a corpus of markup, scripts and links, and sees that no element, dialog or request off the platform's origin comes of it, and axe finds no WCAG 2.2 AA violation on any view under the same policy: in both themes and both contrasts in Chromium, and in one pass a view, at the light theme and standard contrast, in Firefox and WebKit, but for the finding page in Firefox, which crashes there.

## What is reported

A browser that breaks a rule of the policy tells the platform, at `POST /v1/csp-reports`, in either of the two formats it sends: the older `report-uri`'s, `application/csp-report`, and the Reporting API's, `application/reports+json`. WebKit sends one report of the second shape under the first's media type, which the platform reads too.

- **Counted.** Each report adds one to `quorum_platform_csp_reports_total`, labelled with the directive it names. The label comes from the list of CSP's directives and from nothing else: a name the sender made up counts as `other`, so a stranger cannot grow the metric's labels. With no report, the metric is not in `/metrics` at all.
- **Logged, a little.** One line per report, with the directive and the scheme and host of what was blocked, such as `https://example.com`. Never a path, a query, the page's address or the sample of code the browser attaches.
- **Capped and throttled.** A body over 64 KiB is refused with 413 `request.too-large`. The whole platform takes ten requests a second, each counting at most 20 reports, and the eleventh request of a second is 429 `request.throttled` with `Retry-After: 1`, so the route that anyone can call cannot be used to fill a log.

The route is public and takes no header from the page: the browser sends a report itself, from whichever page broke the policy, so it is one of the two paths that the rule of [the API](../95-reference/10-api.md#what-every-request-goes-through) exempts from the custom header.

## Report-only, to debug a page

`QUORUM_PLATFORM_CSP_REPORT_ONLY` is `false` by default: the policy above is enforced, on one machine, in a container and on a cluster alike, and the chart sets it `false` too. The browser suite runs with it `false`, in Chromium, Firefox and WebKit, and the last spec of each browser holds that the whole suite caused no report.

The variable is there for someone who has to debug a page the policy breaks. Set it to `true` and the platform sends the same policy under `Content-Security-Policy-Report-Only`: a browser reports what it would have refused, and refuses nothing, so a page the policy would break is a line in the metric and not a blank screen. The shell keeps one directive enforced, `frame-ancestors 'none'`, which a report-only policy cannot hold and which no page of the app can break. Read the reports, fix the page, and set it back: while it is `true` the page is not protected, and the platform page's `policy` line says `report-only`.

## Next

[The audit trail](./40-the-audit-trail.md)
