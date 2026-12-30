# Quorum platform :bar_chart:

**Quorum platform** is a self-hosted platform over [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI: run quorum anywhere, upload its result, and the platform keeps every run's findings. It follows each finding from one run to the next, lets people triage them with typed reasons that stay on record, and draws what the panel's votes and people's decisions mean, on a dashboard for each project and one across them. It is one Go binary with its web app inside, over PostgreSQL, and quorum needs nothing of it: the platform reads quorum's result files, and never the other way round.

![A project's dashboard in the light theme: how many findings wait for a person, the open ones seated by judgement in a half circle, what else needs a person and where the findings are](./docs/images/dashboard-light.png)

![The same dashboard in the dark theme](./docs/images/dashboard-dark.png)

## Try it in ten minutes

You need Docker with Compose and `make`, and for the last step quorum with a model it can reach: the image builds the web app and the binary itself.

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
sh compose/make-secrets.sh compose/secrets   # three random passwords, each made once and never printed
docker compose up --build                    # the image, PostgreSQL, the migration and the platform
```

`make compose-up` runs the last two lines. When the console prints `sign in at http://localhost:8080/sign-in/local with the code ...`, open <http://localhost:8080> and type the code. The first page asks for a repository: give it one, such as `https://code.example.com/acme/payments`, then drop quorum's result on `Upload`:

```bash
git diff origin/main...HEAD | quorum -f json > result.json
```

The project's dashboard then shows what the panel kept and what nobody has judged yet, and each count opens the list it counts. `make compose-down` stops the platform and keeps the database. [Try it on one machine](./docs/10-getting-started/10-try-it-on-one-machine.md) says what each step does and runs the platform from its binary instead, and [your first upload](./docs/10-getting-started/30-your-first-upload.md) says what each answer to an upload means.

## Deploy on Kubernetes

A cluster needs three things: the Helm chart, a PostgreSQL (CloudNativePG, which the chart renders, or one of your own) and an OpenID Connect provider such as Keycloak, since people sign in through it and never on their own. [Deploy on Kubernetes](./docs/10-getting-started/20-deploy-on-kubernetes.md) starts on the provider's side with the client the platform signs in through, then gives the two secrets, the database and the chart, and what each start does.

## Send results from CI

A CI job submits a result with `quorum-runner`, the second binary this repository builds, which links the Go standard library and nothing else: `make build` writes it as `bin/quorum-runner` beside the platform's own. A release attaches its binaries, for `linux` and `darwin` on `amd64` and `arm64`, with the checksums that name each archive, and publishes its image and the attestations of both. The job presents the token its CI gives it to the platform, the platform trades that token for one that uploads to a single project, and a trust binding of the project says which repository, which workflow and which events may. [Results from CI](./docs/20-using/25-results-from-ci.md) says what a project trusts, and what each line and exit of the command means.

## What it reads

Results of quorum 0.18.0 and later. Each release's JSON Schemas are vendored by their digest and embedded in the binary: no schema is fetched while the platform runs, a later patch of a release held is read with that release's schemas, and a result of a newer minor or major is stored, unread, until the platform holds it. [The quorum releases it reads](./docs/95-reference/30-quorum-releases.md) lists the releases held and the checks a result passes.

## Security in short

Each of these is held by a control that a test runs against: one organization's rows are not read through another's, text a result or a person wrote is drawn as text under an enforced content security policy, no token reaches the browser, an upload is bounded, a submission from CI is held to a trust binding of the project, an archived project takes no new result, a batch of decisions is checked for every project before one is recorded, and an act and its entry in a hash-chained audit trail are written together or not at all. It does not hold a second proof at every act of an admin, which only a change of who can do what asks for, that a result is true, a record that the database's owner cannot rewrite, or the removal of what was uploaded. [What the platform bounds](./docs/30-security/10-the-boundary.md) says each bound with the test that holds it, and what the platform trusts without checking.

## Documentation

**Website:** <https://this-is-tobi.com/quorum-platform/introduction>

**Table of Contents** *- md sources*:

*Start here*
- [Introduction](./docs/01-readme.md) *- What the platform is, four tracks into the pages, and what it is made of*

*Getting started*
- [Try it on one machine](./docs/10-getting-started/10-try-it-on-one-machine.md) *- Docker Compose, or the binary and a PostgreSQL of your own, and the one-time code the console prints to sign in, for this machine alone*
- [Deploy on Kubernetes](./docs/10-getting-started/20-deploy-on-kubernetes.md) *- The Keycloak client the platform signs people in through, the database, the chart and TLS to the pod*
- [Your first upload](./docs/10-getting-started/30-your-first-upload.md) *- Adding a project, uploading a quorum result, reading its dashboard, and what each answer means*

*Using it*
- [Projects](./docs/20-using/05-projects.md) *- The projects page, adding a project, a project's settings, and what archiving and restoring one keeps and refuses*
- [The queue and triage](./docs/20-using/10-the-queue-and-triage.md) *- The queue and its filter line, the finding's page, the three axes a person decides on and what each code means, when a judgement expires, what a suppression hides and what ends it, two people deciding at once, and the evidence a decision keeps*
- [Dashboards and graphs](./docs/20-using/15-dashboards-and-graphs.md) *- Each figure and graph of a project's dashboard and of the projects page, what each counts and leaves out, and how every count opens the list it counts*
- [Runs and history](./docs/20-using/20-runs-and-history.md) *- How a verdict becomes a finding of the project, what makes two verdicts one finding, the history of a finding run by run, and why one run that does not see a finding resolves nothing*
- [Results from CI](./docs/20-using/25-results-from-ci.md) *- What a submission from CI is, what a project trusts of a CI so that a job may submit, `quorum-runner submit`, the lines it prints and what each exit means*
- [Roles and members](./docs/20-using/30-roles-and-members.md) *- The three roles and what each holds, the first admin, the last admin, and how a role is given*
- [Teams and projects](./docs/20-using/32-teams-and-projects.md) *- A role on one project, given to a person or to a team, where a person's role comes from, and what an admin of one project may do and see*
- [Blind labels and exports](./docs/20-using/34-blind-labels-and-exports.md) *- What a person says of a claim before they see the panel's verdict, what is shown and left out until then, which findings come and in which order, what makes a finding's label and how far two people agree, a project's findings as one SARIF file for GitHub code scanning or DefectDojo, and its labels as cases for `quorum bench`*
- [Configuration](./docs/20-using/40-configuration.md) *- Every setting, why secrets are files, what the platform refuses at start, and what it prints*
- [Themes and accessibility](./docs/20-using/45-themes-and-accessibility.md) *- The theme, the contrast and the density a person chooses, where they are kept, what the system chooses, what the marks mean, and the bar on wide and narrow screens*

*Security*
- [The boundary](./docs/30-security/10-the-boundary.md) *- What was measured, what the platform bounds and what it does not, and what the platform page states of the deployment, line by line*
- [The threat model](./docs/30-security/20-threat-model.md) *- Each threat this version defends, what holds against it and the tests that hold it, and the threats it does not hold*
- [Sign-in and the policy](./docs/30-security/30-sign-in.md) *- How a person signs in through the identity provider, the session's cookie, the tokens kept on the server, their refresh and the lifetimes; and the content security policy the web app runs under*
- [The audit trail](./docs/30-security/40-the-audit-trail.md) *- What an entry holds and never holds, how its hash is made, how to check the chain with a tool of your own, and what the chain does not bound*
- [The ASVS checklist](./docs/30-security/50-asvs-checklist.md) *- OWASP's Application Security Verification Standard 5.0.0 answered line by line: what is met and the tests that hold it, what is left to the deployment, and what is not met with what holds instead*

*Reference*
- [The API](./docs/95-reference/10-api.md) *- The OpenAPI document, the permission of every route, and the problem every refusal is*
- [The data model](./docs/95-reference/20-data-model.md) *- The tables, the row-level security that holds every row to one organization, the two roles that connect, and the migrations*
- [The quorum releases it reads](./docs/95-reference/30-quorum-releases.md) *- The releases held, what is done with a version it does not hold, the checks a result passes, and how a release is vendored*
- [How the platform is built](./docs/95-reference/40-architecture.md) *- The binary, its two ports, the web app inside it and the packages*
- [Glossary](./docs/95-reference/50-glossary.md) *- The words the pages use in one particular way, and the acronyms they assume*

## Status

A result reaches the platform by upload, [from the browser, the API or a terminal](./docs/10-getting-started/30-your-first-upload.md), or [from CI](./docs/20-using/25-results-from-ci.md), and a finding is [followed from one run to the next](./docs/20-using/20-runs-and-history.md): one whose line was edited [may be proposed as the older one](./docs/20-using/10-the-queue-and-triage.md#a-proposal), for a person to confirm or split. People [triage findings with typed reasons](./docs/20-using/10-the-queue-and-triage.md), [dashboards](./docs/20-using/15-dashboards-and-graphs.md) count what waits and how judging goes, and [roles are given on projects](./docs/20-using/32-teams-and-projects.md), to people and to teams. A person can [label claims blind and export](./docs/20-using/34-blind-labels-and-exports.md) findings and labels, and what people change or export is recorded in a [hash-chained audit trail](./docs/30-security/40-the-audit-trail.md). The platform runs no review and holds no provider key. Its [browser suite](./docs/20-using/45-themes-and-accessibility.md#how-it-is-checked) checks every view for accessibility in light and dark, at two contrasts and two widths, and fails on any request off the platform's origin.

## Licence

Apache-2.0: [LICENSE](./LICENSE).
