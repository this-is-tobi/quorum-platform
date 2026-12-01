# Quorum platform :bar_chart:

**Quorum platform** keeps what [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI, finds. quorum reviews a diff with several model calls and writes a result file; the platform is where that file goes to be read. Upload it in the browser, and its findings are a queue to work through: each one is followed from one run to the next as the code changes, and each is decided by a person, with a reason that stays on record.

It is one binary, `quorum-platform`, with its web app inside, over PostgreSQL, where every row is read under row-level security. People sign in through your OpenID Connect provider, Keycloak for one, and on one machine with a one-time code, with no provider at all.

## The rule between the two

**quorum needs nothing of the platform.** The CLI runs, and its result is the same, with or without one. The platform reads quorum's files and never imports its code, runs it or fetches anything of it while it is serving: what it reads of a release is that release's JSON Schemas, vendored with their digests, and an upload is checked against the schemas of the release that wrote it.

## Where it stands

The build, the checks, the release and the docs conventions are in place, and the binary serves the first of its API: its configuration is checked before a port is bound, its probes and metrics have a port of their own, and every route it answers is registered with the permission it needs. The web app is inside it, a frame under a content security policy with a nonce and Trusted Types, which a suite checks in Chromium, Firefox and WebKit. The database is there too, [PostgreSQL with row-level security forced on every table](95-reference/20-data-model.md): the role the server connects as owns none of them, and every query goes through one door that binds the organization. People sign in through the identity provider, [as a backend-for-frontend that keeps every token on the server](30-security/30-sign-in.md), with a session that ends when idle, at its absolute end, or when the provider no longer stands behind it. [Three roles](20-using/30-roles-and-members.md), viewer, triager and admin, are held at the organization's level, and one checked function decides every request against the permission its route names; the first admin is named by the deployment, and the last admin stays. The pages for each part, how to run it, the queue and the roles, arrive with the part they describe.
