# What quorum-platform actually bounds

A platform that says what it holds without saying what was measured asks to be believed. This page says what this version bounds, with the tests that hold each bound and the commands that run them again, and then what it does not bound, in plain words. The last part, [the lines](#the-lines), is what the platform page says of a deployment, each line and what it promises. [The threat model](./20-threat-model.md) is the same account, threat by threat, and [the ASVS checklist](./50-asvs-checklist.md) answers OWASP's standard with it.

## The short answer

This version holds nine things, each by a control that a test runs against:

- **One organization's rows are not read through another's.** Row-level security is forced on every table and the role the platform connects as owns none of them, so a transaction bound to one organization reads and writes that organization's rows alone, whatever its queries ask, and one bound to none reads nothing. The aggregates of the dashboards hold to it: the view they read, `finding_state`, is `security_invoker`, so it reads each table with the caller's rights and the policies of the tables apply to every row it returns.
- **A project is not said to exist to a person who holds no role on it.** Its routes answer as they do for a project that does not exist, and no list, count, median or batch says that something was left out: [a project](#a-project) says how, and what holds it.
- **Text is drawn as text.** A result, a diff and a person's reason never become markup, an image or a request, under a content security policy that is enforced.
- **No token reaches the browser.** The browser holds one cookie that no script reads, every token the provider issues stays on the server, and a session ends when idle, at its absolute end and when the provider no longer stands behind it.
- **An upload is bounded.** A result is read through a cap, four at a time. Only a result of a release the platform holds, or of a later patch of one, is read, once it passes that release's schemas; any other is refused or stored unread, as [what the platform does with a version](../95-reference/30-quorum-releases.md#what-the-platform-does-with-a-version) says.
- **A submission from CI is held to a trust binding of the project.** A job's token is verified against the keys of an issuer the deployment names, and exchanged, once, for a token that uploads to one project for ten minutes, only where a binding of that project accepts the repository's id and its owner's, the workflow and the event. The platform checks who submits and not what the job ran: [Trust in CI](#trust-in-ci) says each check.
- **An archived project takes no new result.** An upload or a decision for it is refused with `409` `project.archived`, the project's state being read with its row held, so that an archive that committed first is seen: [an archived project](#an-archived-project) says how.
- **A batch of decisions is checked for every project before one is recorded, and holds at most 100 findings.** One request decides up to 100 findings of several projects. The person's access to each distinct project the batch names is asked first: a project they cannot read, or that does not exist, makes its items `not-found`, so that a hidden project cannot be told from an absent one, and a project they may read and not decide in refuses the whole request with `403` `authz.denied` before any decision is written. The items are then recorded one transaction each, each reading the project's archived state first, so that a project archived in the meantime refuses its items as `archived`. A check that fails refuses the request, and never allows it. More than 100 findings, or none, or a finding twice, is refused before anything is read.
- **An act and its entry in the audit trail are written together, or neither is.** Who changed a role, a team, a project or a rule, sent a result or decided a finding is one more entry of a chain of hashes, which the role the platform connects as can add to and cannot change or delete from: [the audit trail](#the-audit-trail) says how.

It does not hold, in this version: a second proof at every act of an admin, which only a change of who can do what asks for, that a result is true, a record that the database's owner cannot rewrite, and the removal of what was uploaded. [What it does not bound](#what-it-does-not-bound) says each of them, and what the platform trusts without checking.

## What was measured

Four runs hold the bounds, and each runs again with one command. The counts of the Go suite, the tenancy suite and the kind test are those of the runs on the tree 0.1.0 is released from; the browser suite's row says how it runs since 0.2.0, which is not how it ran then.

| What | Rerun | What it showed |
| --- | --- | --- |
| The tenancy suite, `internal/store/tenancy_test.go`: six tests over a real PostgreSQL | `make test`, which starts a throwaway database from `compose.test.yaml` and needs Docker | 6 tests passed, 51 with their subtests |
| The Go suite as a whole, with the race detector | `make test` | 413 tests passed, 1429 with their subtests, none failed or skipped |
| The browser suite, in Chromium, Firefox and WebKit, against the binary with the web app inside | `make e2e-web` | 689 tests passed in Chromium (every spec, the accessibility file's 532 among them), 89 in Firefox and 97 in WebKit (the specs tagged `@browsers`; Firefox skips its axe scan of the finding page's 6 views and the run page's 2, which crashes it, and Firefox and WebKit each skip 2 tests that only Chromium can run), none failed, and in each browser the last spec, which read zero policy reports |
| The kind test: the chart installed in a cluster of its own, with a test identity provider, a CloudNativePG database and a certificate for the pod | `make e2e-kind`, which makes the cluster and deletes it | 8 tests passed, 12 with their subtests; the whole of `make e2e-kind` took 105 seconds, its images mostly from the build cache |

What each measures:

- **The tenancy suite** reads the database's own catalogue and then queries it as the app's role, tables and views alike (and every view must read with the caller's rights): every table forces row-level security with its policy, no organization bound reads zero rows of every table, another organization's rows are invisible and unwritable, the app's role owns nothing and can neither bypass nor disable the policies, a decision can be neither updated nor deleted by it, and its grants are exactly those of the matrix.
- **The browser suite** runs the whole web app under the enforced policy. Every spec fails when its page saw a policy violation, and the last spec of each browser reads the platform's count of reports and expects none. It draws quorum's hostile inputs and a corpus of markup and scripts as the app shows them, and sees that no element, dialog or request off the platform's origin comes of them. [Sign-in and the policy](./30-sign-in.md#trusted-types) has the rest.
- **The kind test** reads what a deployment shows: its pods are restricted and ready with the schema migrated, a CI job's result arrives through the exchange, behind the network policy, the shell carries the enforced policy with a fresh nonce for each response, the first admin signs in and uploads a result, the route and the policy of the Gateway API name the Service and its port, the platform connects to the database as the app's role over TLS it verified, the two replicas share a sign-in, a session and one audit trail, the app's port serves TLS with a certificate of a throwaway authority the test makes, since the cluster has no cert-manager, the `transport` line reads `TLS to the pod`, and the network policy refuses a pod that is not one of its peers. A forge of CI's tokens runs in the cluster as a Deployment of its own, which only `egress.ci` opens to the platform: `quorum-runner`'s code runs in the test, and not the built binary, with the forge's request token and the platform's public URL, a binding is added through the API, and the exchange answers 200 and makes a run whose provenance is `ci`; the same result sent again is the same run; and a pod that carries the platform's labels reaches the forge's port and no pod outside its peers. No Gateway controller runs in that cluster: the test reads the objects the chart renders for one and the certificate the pod serves, and sends no request through a Gateway. The 8 tests and the 105 seconds of the table are those of 0.1.0's run: the three tests of the exchange and its egress, the arrival of a result, the same result sent again and the egress's own, the test of the step-up and the one of the two replicas came after, and are in none of those counts.

## What it bounds

### Tenants' data

The platform serves one organization for each deployment, and the database holds every row to it all the same, so that a defect in a query is a refusal of the database and not a leak. Row-level security is forced on every table, which binds an owner too. The role the platform connects as owns none of the tables, has no `BYPASSRLS` and is no superuser, and every query goes through one door that binds the organization for the transaction. A query with no organization bound reads nothing. The platform page's [database line](#database) says whether the database the platform found is what this paragraph says, from what it asked and not from what it was told.

### A project

A person holds a role in the organization, which every project inherits, or on one project, their own or through a team. One who holds none on a project is answered 404 `project.not-found` on each of its routes, with the bytes a project that does not exist is answered with, after the same two reads of the database. What spans projects, the list, the queue and its counts, the figures across projects, the graphs, what needs attention and a batch of decisions, reads the projects they hold in the transaction of the rows it narrows, and a read that is given none shows nothing. The size of a batch counts the decisions it made on the finding's own project.

One test holds it for every route that spans projects: it reads the routes' own registry, so that a route added later is in it or fails it, and wants every answer to a person of one project to be the same, to the byte, before other projects exist and once they hold runs, findings, proposals and decisions made in one batch with theirs.

This is the platform's own code and not the database's policy: row-level security holds an organization's rows apart from another's, and does not know a project from the next.

**An admin of one project sees everyone.** To give a role there they read the name and the identity of every person who signed in, the role the organization gave each, since every project inherits it, and every team's name with how many people are in it. They read no role held on another project, a person's or a team's, nor when a person was last seen. An organization whose people must not know of each other needs a platform for each. A person who is no admin of the organization changes neither their own role on a project nor that of a team they are in, so that a role that ends with a team cannot be made one that stays.

### Rendered text

Every string a result, a diff, a scanner or a person wrote reaches the page as text: a lint rule makes `v-html` an error, the control, format and invisible characters are shown as `<U+XXXX>`, and the app draws no image out of such a string, and no link off the platform's origin but the three kinds below (its own routes, built from validated slugs and ids, stay on its origin). The policy that the shell carries allows scripts that hold its nonce and requests to its own origin alone, and it is **enforced** by default, on one machine, in a container and on a cluster. [The policy](./30-sign-in.md#the-policy) says each directive. The build fails on a style attribute, a `data:` URL or a script without its nonce, and the lint refuses the calls that write markup ([what holds the policy](../95-reference/40-architecture.md#what-holds-the-policy) lists them).

The three kinds of link, each a navigation a person follows and never a request the page makes:

- **A project's repository**, on the projects page and the dashboard, from text an admin wrote when the project was added or changed. It is a link only when the text reads `https://<host>/<owner>/<name>` as the platform accepts it: https, a host that names a machine, no credential, port, query or fragment, and exactly two path segments of letters, digits, dots, underscores and hyphens, neither of them a dot or two. The address is rebuilt from the host in lower case and the two segments, read on the text as it was typed, and any other text is drawn as the text it is, with no link. It carries `rel="noopener noreferrer"` and `referrerpolicy="no-referrer"`, as every link off the platform's origin does.
- **The forge of a CI job's run**, on the run's page and on a finding's page, from the claims the job's token made and from the finding's file. It is built only from a host that is a host name or an address (dotted labels of letters, digits and hyphens, with no port, path, credential or scheme), a repository of `owner/name` of letters, digits, dots, hyphens and underscores with neither part a dot or two, a commit of 40 or 64 lower-case hexadecimal characters, a whole number above zero for a pull request, for the run and for its attempt, and the finding's file written a segment at a time as URI components, with no empty segment and no `.` or `..`, and its line as a whole number after `#L`. A part that fails leaves the words and no link. It carries `rel="noopener noreferrer"` and `referrerpolicy="no-referrer"`, as every link off the platform's origin does, and its host is in the words around it. [What a run from CI shows](../20-using/25-results-from-ci.md#what-a-run-from-ci-shows) says where each goes.
- **Quorum's guide under `Rules`**, on a project's settings page: the address of the section of quorum's documentation on reviewing pushes to the default branch, which the words there point to. It is a fixed address, a constant of the app that is built from no text a result, a diff, a scanner or a person wrote and from no part of the page's own address, so that nothing but the app's own code can change it. It carries `rel="noopener noreferrer"` and `referrerpolicy="no-referrer"`, as every link off the platform's origin does, and the browser suite holds it to be the one link off the origin that section draws.

**How the app draws is part of that bound.** Each choice leaves the browser one fewer place to ask or to be told what to draw:

- **The charts are SVG from the app's own templates.** No chart library draws them, so no library's code reads a label, and each label reaches the page as text like any other.
- **The browser makes no request off the origin.** The fonts, the icons and every script are bundled into the build and served by the binary itself, so the page asks for nothing from a CDN, a font host or an analytics service, and `connect-src` and `font-src` have no other origin to name; `script-src` names a nonce and `strict-dynamic`, which trust a script by its nonce and not by its origin, so what keeps every script on the origin is the bundle and the browser suite's check that no request leaves the origin.
- **One Trusted Types policy, `vue`.** It is the one Vue makes and it returns the string it is given: what holds a hostile string out of the page is that the app never hands it one, as [the limits below](#what-it-does-not-bound) say.
- **No inline `style` attribute.** The policy refuses one, and the lint and the build's check hold the app to it before a browser meets it.

### Sessions and sign-in

People sign in through the identity provider, which the platform asks as a confidential client with PKCE `S256`, and the platform keeps every token it gets: the browser holds a cookie that names a session, `HttpOnly`, `SameSite=Strict` and, with a provider, `Secure` and held to the platform's own origin by the `__Host-` prefix. A sign-in begins when the person asks for one, and not when a page of another site does. A session ends when idle, at its absolute end and when the provider no longer stands behind it. A request that changes something carries a header that only the platform's own page adds. On one machine a one-time code signs in the one local admin, and the platform answers on the loopback's names alone. [Sign-in and the policy](./30-sign-in.md) is the whole account.

### Uploads

A result is read in memory through a cap, 16 MiB unless the deployment says otherwise, by at most four reads at once, and the fifth is refused at once with `429` `upload.busy`. A document that holds more values than its size allows or nests deeper than 128 levels is refused before it is decoded. What passes is read only when the platform holds the release of quorum that wrote it, or an earlier patch of the same minor, and then against the schemas of the release held; a result of an older release is refused, and any other is stored, byte for byte, unread, and said ([what the platform does with a version](../95-reference/30-quorum-releases.md#what-the-platform-does-with-a-version)). A result of a judgment, which measures the panel and not the code, is refused with `422` `upload.judged` before its schema is read. What a schema cannot hold, the cross-checks, is checked in code, in `internal/contracts` (`check.go`, but `checkEntries`, `checkProviders` and `checkExtraBodies` are in `providers.go` and `checkLengths` is in `lengths.go`), and a result that breaks one is refused with `422` `upload.not-valid` at the place and in the words of the rule: `checkProfiles` (every verdict and every gap names a profile of the result), `checkConfidence` (a kept finding alone holds a confidence), `checkScanners` (a scanner's verdict names a report of its own profile), `checkPublicDiscarded` (a public view withholds the finder's discarded findings), `checkSource` (source ids are full commit ids), `checkDocuments`, `checkReports`, `checkOneProfile`, `checkEntries`, `checkProviders`, `checkExtraBodies`, `checkLengths` and `checkRanks`. `TestEveryCrossCheckRefusesInItsWords` holds each one's words, and [the releases it reads](../95-reference/30-quorum-releases.md#what-is-checked-and-in-what-order) lists the checks in their order.

### Exports

A file of a project's findings is made whole in memory, then recorded in the audit trail with its SHA-256, and only then sent: an entry that cannot be written means no file. It is made for a person who holds `findings.export` on the project, and never for a CI job's token. A file of SARIF holds at most 25,000 findings, 9.5 MB once gzipped and 64 MiB as it is sent, a file of cases for `quorum bench` at most 1,000 cases and 1 MiB, and each counts what is past that. Two are made at once, whatever their format, the third request is refused at once with `503` `export.busy`, and a client that reads nothing keeps a place for two minutes at most, after which the platform ends its connection.

What a model, a scanner or a person wrote is written plain, as quorum's own SARIF writes it: no text in it is a mention, a reference or an address that a viewer would link, no character in it is hidden, a file's name cannot make its address lead elsewhere, and a job that prints the file runs no workflow command of it. It holds no voter's reasoning, and does not say who decided what.

A file of cases is a suite that `quorum bench` reads, so its claims stay as the panel read them, a mention and an address with them, but for a hidden character, which is shown. Every text in it is a quoted string of YAML, on one line: what a model wrote adds no key, no case and no comment to it. The file is held to quorum's schema of a suite before it is recorded, and one the schema refuses is never sent.

`TestNoFileLeavesWithoutItsEntry`, `TestTheSARIFStaysWithinGitHubsBounds`, `TestTheSARIFStaysWithinThePlatformsMemory`, `TestAThirdExportWaits`, `TestAPlaceIsFreeAgainWhenTheClientReadsNothing`, `TestTextIsInertInTheSARIF`, `TestEveryLocationIsValidWhateverTheFinding`, `TestTheYAMLSaysWhatIsChecked`, `TestTheSuiteStaysWithinQuorumsBounds`, `TestTheClaimIsTheOneThePanelRead`, `TestTheCasesAreRecorded` and `TestTheCasesAreOfTheProjectAlone` hold it: the two on a SARIF file's bounds run with `make test-perf`, without the race detector, and the others with `make test`.

### Trust in CI

A CI job submits a result by presenting the token its CI gives it to the platform, and the token service, `POST /v1/token`, trades it for a token that uploads. It checks in the order below, the first check to fail answers, and nothing is stored before the last:

- **The source and the form.** A source is held to 60 requests a minute, with a burst of 20, and the form is read under a cap of 16 KiB and within 10 seconds. The start of a device sign-in is counted before its form is read, and it is answered alike for a project that exists, one that is archived and one that does not exist, so that no one learns from it which projects there are. One request of the token service is left out of the count: the poll of a device sign-in that is pending or allowed, that has not ended, and that comes when the interval it was given, 5 seconds and 5 more for each `slow_down`, has ended, so that the terminals of an organization, which poll every 5 seconds from the one address of the Gateway, do not spend its allowance. Those polls have an allowance of their own, **each pod's: 1,200 a minute, with 100 at once**, which is 100 terminals at their interval; a poll that finds it empty is counted like any request, so that the polls left alone are bounded in total and not only one sign-in by one, and nothing fails open. Everything else is counted: a poll that comes sooner (which is told `slow_down` as before, or refused when its source has nothing left), a sign-in that was used, denied or ended, a code that no sign-in holds, any other request, and one whose lookup fails, so that a client that ignores its interval, or a flood of made-up codes, meets the limit. To tell the poll apart the form is read, and the sign-in looked up, before the request is counted, and **at most 4 requests of the token service at once** are read that way: a fifth, which finds the four places taken, is counted before its form is read, as every other request is, and nothing waits for a place. A source is the host of the address a request comes from and nothing a client writes, since no forwarded header is read: behind a Gateway that is the Gateway's address, so the 60 and the burst of 20 are shared by every runner the Gateway carries, and a fleet of runners is sized by them. Each pod counts its own, so with N replicas a source gets up to N times the limit. The form's `audience` must then be the platform's public URL and its `resource` a project of that address, before the token is looked at.
- **The issuer.** The token's own word for its issuer only picks one of the issuers the deployment names (`QUORUM_PLATFORM_CI_ISSUERS`, at most 4, GitHub Actions' by default): a token that names another is refused, and no request is made to it. A setting names the issuer and not where its keys are: they are fetched from the `jwks_uri` of the issuer's discovery document and never from an address a token names, a `jwks_uri` on another host than the issuer's is refused, and an issuer's keys are fetched at most once a minute. A token whose issuer's keys cannot be had is not trusted: the answer is `503`, never an acceptance.
- **The token.** It is signed with RS256, by a key its issuer publishes, for the platform's public URL as its one audience, and it was issued within the last 10 minutes, a bound with no leeway. The platform's clock is given a minute of leeway on the token's own times: a token is valid from a minute before the time it says it was issued or becomes valid, and until a minute after it expires. The token of a `pull_request_target` run never exchanges, since that run holds the base repository's secrets on a pull request that may come from a fork.
- **A binding.** The bindings of the project are read as they stand, with no lock, and a token that none accepts is answered `token.no-binding` there. A binding accepts a token when its issuer, the repository's id and the repository owner's id are the binding's, its event is one the binding lists, and its `job_workflow_ref` is the repository's own workflow at the binding's path, at the ref the token names. The repository's name is never compared, so a rename changes nothing, and a reusable workflow of another repository matches nothing. An admin types both ids: a binding learned from the first submission would trust whoever submitted first. A project that does not exist and a binding that refuses are answered alike. A token that a binding accepts takes the project's row for share, which a binding being changed holds, and is matched again, so that a binding that was narrowed gives no token that outlives the change.
- **Once.** The platform keeps the `jti` of each token it exchanged: the insert that writes the submit token records it under a unique constraint, so that a token a binding accepts exchanges once, and a second time it is answered `token.replayed`. One copied from a log is no use. A token that no binding accepts records nothing, and is answered `token.no-binding` whether or not it was sent before.

A token that passes ends with a submit token: ten minutes, no refresh token, kept as its hash alone, and good for an upload to that project and for nothing else. A binding that is replaced ends every submit token it issued at that moment, and one that is deleted takes them with it.

**A submission is a claim of what CI ran.** The platform checks who is claiming, and not what is claimed: it does not run the review again or compare the result with the repository's code, so a job a binding trusts submits any result of a release the platform reads, as a person who uploads one does. The run keeps what the token said of the job, draws it as text, and says so in a note under it: `What CI says it ran: the platform checked which job submitted, not what it ran.` [What a run from CI shows](../20-using/25-results-from-ci.md#what-a-run-from-ci-shows) says where each claim goes.

**The network.** To verify a CI token the platform fetches its issuer's discovery document and keys over HTTPS, from each issuer `QUORUM_PLATFORM_CI_ISSUERS` names, by default `token.actions.githubusercontent.com`. For CI, those issuers are the only addresses it reaches, and for GitHub Actions they are outside your network: the chart's network policy has one rule for them, `egress.ci`, which names the issuers' addresses (their pods, for one in the cluster) or, with `HTTPS_PROXY`, the proxy they go through. The identity provider and an OTLP endpoint have rules of their own, `egress.oidc` and `egress.otel`. The platform sends nothing of the token or the result to an issuer. The kind test holds the rule: the issuer it trusts is a forge of its own in the cluster, which no rule but `egress.ci`'s opens, so that the first exchange of the test's run, which fetches the forge's keys, could not have answered without it. `TestAnExchangeNeverReachesAnAddressTheTokenNames`, `TestACITokenExchangesOnce`, `TestMatchHoldsToTheImmutableClaims`, `TestACIResultArrivesThroughTheExchange`, `TestASecondSubmissionOfTheSameResultIsTheSameRun` and `TestThePlatformReachesTheCIIssuerOnlyThroughItsEgress` hold it; [the threat model](./20-threat-model.md) lists it as T4, T24 and T30.

### An archived project

An admin archives a project (`POST /v1/projects/{project}/archive`) to retire it: it takes no new result, and what it holds stays as it was. An upload for it is refused with `409` `project.archived` before the result is parsed, and is checked again in the transaction that takes the run's number, which holds the project's row, so that an archive that committed first is seen and one that comes later waits for the upload. A decision reads the project's state in its own transaction with the row held for share: an archive waits for the decisions in flight, and a decision that follows it is refused. A decision, in turn, waits for a write that holds the project's row: an upload's transaction, or an edit of the project. Neither writes anything, and a read that fails refuses the write and never lets it through. Every read is answered as it was, and the organization's totals leave the project out until it is restored. A result stored unread before the archive is still read when the platform gains its release: that is no new result. `TestAnArchivedProjectRefusesUploadsAndDecisions` and `TestAnArchiveThatCommitsFirstRefusesTheWrite` hold it; [the threat model](./20-threat-model.md) lists it as T27.

### The audit trail

Every act that changes something, a person's, a CI job's, a rule's or the platform's own, writes its entry as the last statement of its own transaction: an entry that cannot be written fails the act, and an act that is refused leaves none. An operation of the API that writes is in a test's table with the entry it leaves, or with why it leaves none, and one that is in neither fails the test. An entry holds codes, ids, numbers and hashes, and never a note, a claim, code or a token, and it names a person by the platform's id alone. The entries make one chain, each with the hash of the one before, and the app's role may read an entry and insert one, and may neither update nor delete one. Once a day the platform computes every hash again and compares the chain with where the last whole one ended, and a chain that does not hold is said in the log, in the metrics, on the platform page and in the API, until its rows are put back. [The audit trail](./40-the-audit-trail.md) lists every act that is recorded, says what each finding of a check means, and shows how to check the chain with a tool of your own.

`TestEveryOperationThatWritesLeavesItsEntry`, `TestAnActWhoseEntryFailsIsUndone`, `TestARefusedActLeavesNoEntry`, `TestNoEntryHoldsATokenANoteOrAClaim`, `TestTheChainHoldsUnderConcurrentActs`, `TestTheAppCannotChangeAnEntry`, `TestEachWayOfAlteringTheChainIsFound` and `TestAlteringOneEntryFailsTheScheduledCheck` hold it; [the threat model](./20-threat-model.md) lists it as T16.

### A change of who can do what

The ten operations that change who can do what, the roles, the teams and the CI trust bindings, need a sign-in from the last ten minutes: with an older one, or one whose time the provider did not say, they are refused with `403` `auth.step-up-required` and write nothing. Requests and refreshes keep a session alive and do not make its sign-in recent. The person signs in again, at the provider or with a new code on one machine, and the platform takes the answer when it is of the same person, says a time no older than the question, and is of the strength the operator names, if any. It then begins a new session and ends the old one; whatever it refuses leaves the session as it was. The question is asked last, of a person who may do the act: anyone else is refused as on every other route. `TestAnActOnAccessNeedsARecentSignIn` compares the ten with the registry's own, and `TestTheStepUpRefusesAnotherPerson`, `TestTheStepUpRefusesAnOldOrMissingAuthTime` and `TestASignInBelowTheNamedStrengthDoesNotStepUp` hold the rest; [the threat model](./20-threat-model.md) lists it as T3.

### The pods

The chart's two containers run as a user that is not root, with a root filesystem nothing writes, no capability, no way to gain a privilege and the runtime's seccomp profile, so that a flaw in the platform's process starts from there. No value of the chart loosens it: one that does is refused before anything is installed, and a value taken away with a `null` is too. The pods hold no token of the cluster's API either, unless `serviceAccount.automountServiceAccountToken` gives them one. `TestTheChartRendersHardenedPods`, `TestTheSchemaRefusesToLoosenThePods` and `TestTheValidationRefusesEachMissingValueWithItsFix` hold it, and the kind test installs the chart in a namespace that enforces Kubernetes' `restricted` level. What you render beside it is yours: `extraObjects`, and the database's pods, which CloudNativePG makes.

What one of the two pods knows, the other does: a sign-in begun on one ends on the other, a session holds on both and ends on both, and what is done on both at once makes one audit trail. `TestBothReplicasServeAndShareASession` holds it on a cluster.

## What it does not bound

Each is true of this version as it stands. None of them is promised to a later one.

- **A change of who can do what needs a recent sign-in, and its strength is the operator's to name.** Without `QUORUM_PLATFORM_OIDC_STEP_UP_ACR` the platform checks that the person signed in again within ten minutes, and takes any way their provider allowed: it cannot tell a passkey from a password. With it, the platform takes the provider's word for the strength. Every other act, a decision or a project added for one, is made with the session the person has, with no second proof that they are at the keyboard. [Confirming it is you](./30-sign-in.md#confirming-it-is-you) lists the ten acts.
- **A result is a claim of whoever uploads or submits it.** The platform checks that a result is a result of a release it reads, and not that it is true or that it was made of the code it names. A job that a binding trusts can submit any such result. Every run names how it reached the platform, `upload` with the person who uploaded it or `ci` with the claims of the token that submitted it, and [the run view](../20-using/20-runs-and-history.md#the-run-view) shows both.
- **A label is blind to what the platform shows.** It cannot know what a person read elsewhere, nor that they opened the finding's page first: nothing records what was read. It holds back the verdict until the answer is kept, and leaves out the findings the person decided on. A person who labels [skips what they have read](../20-using/34-blind-labels-and-exports.md#what-you-are-shown).
- **A binding trusts a workflow, not a branch.** It matches the repository's ids, the workflow's path and the events it lists, and no ref: a run of that workflow on any branch of the repository, by whoever the forge lets run it, submits to the project. Who may push or run there is the forge's to say, and the platform cannot see it. A forge's issuer is trusted as the sign-in provider is: whoever controls it writes a token for any repository.
- **The one-time code reaches as far as the console does.** On one machine, the code is printed on standard error, and whatever keeps standard error, a terminal's scrollback, `docker logs` or the journal, keeps it. Whoever reads the line within its ten minutes holds the local admin's session, which is the admin role. Whoever only reaches the loopback port has five tries, at 60 bits for each code, before every code ends. The session's cookie has no `__Host-` prefix and no `Secure`, since a browser may drop one on `http://localhost`. The one-machine mode is for one person's machine.
- **A deployment without a certificate sends the session's cookie over a plaintext hop.** With `tls.enabled: false`, or a binary run behind a front that ends TLS, the hop between the Gateway and the pod is in the clear, and anyone who can read the cluster's network reads it. The platform allows this, and says so: the platform page's `transport` line reads `TLS ends in front of the platform: the hop to the pod is plaintext`. The chart serves TLS to the pod by default.
- **The Trusted Types policy of the web app lets anything through.** `require-trusted-types-for 'script'` makes the browser refuse a string turned into markup anywhere but through a policy, and the one policy that may exist, `vue`, is made by Vue and returns the string it is given. What holds a hostile string out of the page is that the app never gives it one, and that is the lint rule on `v-html` and the browser suite's corpus, not the policy.
- **A cluster admin holds what the platform holds.** Whoever can read the cluster's Secrets, run a command in a pod or read the database's volume reads the session key, the client's secret, the database's passwords and every result. The platform holds no key against them.
- **The identity provider's own security is the provider's.** The platform believes the provider's word about who a person is. Whoever controls the provider, or a client of it, signs in as any person it names, and the first admin is named by a subject the provider issues.
- **Backups are the deployer's.** The chart makes no backup of the database and encrypts none: the volume's encryption is what the deployer states, which the platform page repeats and cannot check, and a copy of the database holds what the database holds.
- **The audit trail does not bound the database's owner.** The chain has no key: whoever owns the database can rewrite an entry, every hash after it and the checks kept, and the chain then holds. It bounds the application, whose role can only add, and a hand edit that did not recompute the rest. Signed checkpoints kept outside the cluster are what would bound the owner, and this version has none. Reading leaves no entry either, but for a file that is exported, nor does a refused sign-in or a refused request.
- **An exported file is out of the platform's hands.** It says where the code is weak, to whoever holds it, and the platform can neither take it back nor see who reads it. The audit trail says who took it and when, and its SHA-256 says whether a file that turns up is that one. With `suppressed=true` it also holds the notes people wrote with their decisions, as they wrote them, with a name when the note gives one.
- **The log names no person and can be edited.** It has one line for each request, with the method, the route's pattern, the status, the duration and the request's id, and the platform's own lines, among them what it chose at its start, its warnings, what it did with a stored result or a report of the policy, and the cause of each request that failed on its side, under the request's id, or of a task of its own that did. A cause is the error as the database, the network or Go word it: it can name a host, the database's user and name, a table or a constraint, a project's slug, a run's number or a release, and for a panic the value it was given and the stack, and it holds no password and none of the values PostgreSQL reports of a row. No line names a person, which a test reads in every call that writes one (`TestNoLogCallNamesAPerson`) and another searches for in the log of a run (`TestNoPersonReachesTheLog`), and a log can be edited by whoever holds it: who did what is in [the audit trail](#the-audit-trail).
- **Nothing can be deleted from the platform.** No route deletes a project, a run, a finding, a decision or a person, and the app's role holds no `delete` on their tables. What the platform deletes is what ended: sessions, sign-ins and one-time codes. A person's data cannot be erased from the platform itself. An entry of the audit trail names a person by the platform's id alone.

## The worlds of this version

- **One machine.** One person, the loopback, a one-time code and no provider, which [Try it on one machine](../10-getting-started/10-try-it-on-one-machine.md) runs with Docker Compose or from the binary. The page is served under the same enforced policy.
- **A cluster without runners.** The chart, a Gateway, an identity provider and a PostgreSQL, which [Deploy on Kubernetes](../10-getting-started/20-deploy-on-kubernetes.md) installs. People upload results of quorum, run elsewhere, in the browser, and a CI job submits one with `quorum-runner` where a binding trusts it. No code of a reviewed repository runs in the platform, no provider key is held and no model decides anything: what the platform shows of a finding is what quorum wrote, and what a person decided.

## The lines

A deployment is a set of choices. The platform page, `GET /v1/admin/choices` and the start log say the same thing in the same words, each line written once, so that what an admin reads is what the log kept the day the platform started. This part is what each line says of the deployment, what it promises and what it does not.

The page is an admin's alone: its route needs `settings.read`, which only the admin role holds ([roles and members](../20-using/30-roles-and-members.md)), and it answers no secret: no database address or password, no client secret, no session key and no provider key. A person of another role who opens it is told `The platform's choices did not load: Your role, triager, cannot open the platform page: an admin can. Reload to try again.`

Each line is a name, a colon and what it says. A line the deployment has nothing for is left out: the database's and the audit trail's, with no database, and the first admin's, when the variable is not set.

### Sign-in

```text
sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most
```

People sign in through the identity provider, named by its host, which is all the platform can know of the product. The platform is a confidential client, its authorization code is bound with PKCE `S256`, and a session ends after the idle time or the longest it may last, whichever comes first. Where the tokens are kept and how they are renewed is on [the sign-in page](./30-sign-in.md).

On one machine, the line says what is different there:

```text
sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix
```

No one can sign in from another machine, and the session's cookie is the one every browser keeps on a loopback `http` address, without the `__Host-` prefix.

### Transport

```text
transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01
```

There are three lines, and each is said. With a certificate and its key set, the app's port serves TLS and the line names the certificate it serves now, which a rotation in place changes. With no pair and an address that is not the loopback, `TLS ends in front of the platform: the hop to the pod is plaintext`: a state the platform allows, because a gateway in front of it may end TLS, and says, because the hop between the two is then in the clear. On a loopback listener, or with `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK`, `plaintext on this machine's loopback`. The internal port, which serves the probes and the metrics, is plaintext in all three and is never routed.

### Database

```text
database: PostgreSQL 18.7, row-level security forced on 26 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS verified
```

What the platform found of the database when it asked, and not what it was told. The tables are those whose rows are held to one organization by row-level security that is **forced**, which binds an owner too. The role is the one the platform connects as, and the line says whether it owns none of the tables and has no `BYPASSRLS`, which is what makes the policies bind it: a role that owns some of them, or is a superuser, says `which owns some of them or has BYPASSRLS`, and that is the line to act on. The last word is `verified` when the connection is encrypted and the server's certificate is checked, `used, not verified` when it is encrypted and not checked, and `not used` when it is neither. [The data model](../95-reference/20-data-model.md) says what each of these is.

### Storage

```text
storage: the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)
```

The platform cannot see whether the volume under its database is encrypted, so it says what the deployer states: `encrypted at rest, as the deployer states`, or `not encrypted at rest, as the deployer states`, or, when nothing is stated, how to state it. It does not guess.

### Runner, key custody and audit

```text
runner: none: this version validates nothing itself; results arrive by upload or from CI
key custody: none: the platform holds no provider key in this version
audit: every act is recorded in a hash chain, checked each day; checked 2026-01-02 03:04 UTC, 1204 entries, the chain holds
```

What this version does not do, and what it keeps of what was done, said where an admin looks. It runs no reviewed code and no runner, so a result is a claim of whoever uploaded or submitted it, and every run names its provenance, `upload` with its uploader or `ci` with the claims of the job's token ([the run view](../20-using/20-runs-and-history.md#the-run-view)). It holds no key of a model provider, so there is none to leak. Who did what is in [the audit trail](./40-the-audit-trail.md), and the line says what the last check of its chain found: `the chain holds` with how many entries, `the chain is broken at entry 812 (changed)`, with [what to do then](./40-the-audit-trail.md#when-the-chain-is-broken), or `not checked yet`, before the first check. The start log is written before the check that the start makes, so its line is what the one before found. The log beside it names no person, as [what it does not bound](#what-it-does-not-bound) says.

### Quorum

```text
quorum: reads results of quorum 0.18.0 to 0.22.x (6 releases held); a newer one is stored, not read, until the platform is updated
```

The releases of quorum whose results the platform reads, and how many it holds. The `x` is every later patch of the last release, read with the files of the last patch held. A result of an older release is refused and a result of a newer minor or major is stored, unread, byte for byte, and read once the platform is updated ([the releases it reads](../95-reference/30-quorum-releases.md)). A platform that holds no release says `reads no release of quorum: every result is stored, not read`.

### Policy

```text
policy: content security policy enforced, 0 reports since start
```

Whether the content security policy of the web app is enforced or only reported, and how many reports of it the platform received since it started. A number that is not zero is a rule the app broke in someone's browser. [The sign-in and the policy page](./30-sign-in.md) says what the policy holds the app to.

### Uploads

```text
uploads: results up to 16.0 MiB, 4 read at once
```

The most a result may hold and how many are read at once: a fifth upload is refused with `upload.busy` before its body is read, and a result over the cap is refused, so that the memory the platform spends on uploads has a bound whoever asks.

### CI's trust

```text
ci: CI tokens from token.actions.githubusercontent.com, checked against the keys it publishes, which the platform fetches; a submit token lives 10 minutes
```

The host of each CI issuer the platform trusts, with its port when the issuer's URL names one, and how long a submit token lives. With none trusted it says `no CI issuer is trusted: results arrive by upload, or from a terminal with a person's sign-in`. It is what the platform was set to, and not that the issuer answers or that the network policy lets the platform reach it: a token whose issuer cannot be reached is refused with `503`.

### First admin

```text
first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 1 admin now, so it does nothing
```

Present when the variable is set. It names the first person who may sign in as an admin, and does nothing once an organization has one: it is a way in, not a standing role. With no admin yet, the line says `no admin yet`.

### What the lines do not say

They say what the platform chose and found, and they are not a proof. They do not say that the identity provider is well run, that the gateway in front of the platform ends TLS properly or that the volume is encrypted when the deployer says so.

## Next

[The threat model](./20-threat-model.md)
