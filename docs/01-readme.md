# Quorum platform :bar_chart:

**Quorum platform** is a self-hosted platform over [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI: run quorum anywhere, upload its result, and the platform keeps every run's findings. It follows each finding from one run to the next, lets people triage them with typed reasons that stay on record, and draws what the panel's votes and people's decisions mean, on a dashboard for each project and one across them. It is one Go binary with its web app inside, over PostgreSQL, and quorum needs nothing of it: the platform reads quorum's result files, and never the other way round.

![A project's dashboard in the light theme: how many findings wait for a person, the open ones seated by judgement in a half circle, what else needs a person and where the findings are](./images/dashboard-light.png)

![The same dashboard in the dark theme](./images/dashboard-dark.png)

People sign in through your OpenID Connect provider, Keycloak for one, and on one machine with a one-time code, with no provider at all. Every row is read under row-level security.

Nothing needs reading in order. Pick what you came to do. Each track lists its pages in reading order, and every page outside the reference section ends by naming the one that follows it.

## The rule between the two

**quorum needs nothing of the platform.** The CLI runs, and its result is the same, with or without one. The platform reads quorum's files and never imports its code, runs it or fetches anything of it while it is serving: what it reads of a release is that release's JSON Schemas, vendored with their digests, and an upload is checked against the schemas of the release that wrote it.

## Four tracks

| Track | You want to | Read | Afterwards you can |
| --- | --- | --- | --- |
| **A. Try it** | See the platform on your own machine, with a result of your own | Two pages | Have the platform running on your loopback, signed in with a code the console printed, and a project holding one run of quorum |
| **B. Work through findings** | Add projects, read what the panel kept, decide what is real, and follow a finding across runs | Seven pages | Add and archive a project, read a dashboard and open the list behind each count, decide a finding or a batch with a button and a reason that is kept, read why a run that did not see a finding resolved nothing, read what a CI job's submission prints, and say whether a claim is true before you see the panel's verdict |
| **C. Run it for a team** | Put it on a cluster, sign people in through your provider and give them roles | Four pages | Have a chart installed, people who sign in through your identity provider holding a viewer's, a triager's or an admin's role, everywhere or on the projects you name, and every setting known |
| **D. Know what it bounds** | Decide whether to trust it with your results | Four pages, and the reference | Say what the platform holds, with the test that holds it, and what it does not hold |

### A. Try it

1. [Try it on one machine](./10-getting-started/10-try-it-on-one-machine.md) — Docker Compose, or the binary and a PostgreSQL of your own, and the one-time code the console prints to sign in.
2. [Your first upload](./10-getting-started/30-your-first-upload.md) — add a project, upload a result of quorum, and read what each answer means.

### B. Work through findings

1. [Projects](./20-using/05-projects.md) — the projects page, adding a project, a project's settings, and what archiving and restoring one keeps and refuses.
2. [Dashboards and graphs](./20-using/15-dashboards-and-graphs.md) — each figure and graph of a project's dashboard and of the projects page, what each counts and leaves out, and how every count opens the list it counts.
3. [The queue and triage](./20-using/10-the-queue-and-triage.md) — the queue and its filter, the finding's page, the three axes a person decides on, and the evidence a decision keeps.
4. [Runs and history](./20-using/20-runs-and-history.md) — how a verdict becomes a finding of the project, what makes two verdicts one finding, and the history of a finding run by run.
5. [Results from CI](./20-using/25-results-from-ci.md) — what a project trusts of a CI so that a job may submit, `quorum-runner submit`, and each line and exit it ends with.
6. [Blind labels and exports](./20-using/34-blind-labels-and-exports.md) — what a person says of a claim before they see the panel's verdict: what is shown and left out, which findings come, the one change of mind, what makes a finding's label, and how far two people agree. And a project's findings as one SARIF file, for GitHub code scanning or DefectDojo, and its labels as cases for `quorum bench`: what each file holds, what it leaves out, and how to use it.
7. [Themes and accessibility](./20-using/45-themes-and-accessibility.md) — the theme, the contrast and the density a person chooses, where they are kept, what the marks mean, and the bar on wide and narrow screens.

### C. Run it for a team

1. [Deploy on Kubernetes](./10-getting-started/20-deploy-on-kubernetes.md) — the Keycloak client, the database, the chart and TLS to the pod.
2. [Roles and members](./20-using/30-roles-and-members.md) — the three roles, the first admin, the last admin, and how a role is given.
3. [Teams and projects](./20-using/32-teams-and-projects.md) — a role on one project, given to a person or to a team, and what an admin of one project may do and see.
4. [Configuration](./20-using/40-configuration.md) — every setting, why secrets are files, and what the platform refuses at start.

### D. Know what it bounds

1. [What the platform bounds](./30-security/10-the-boundary.md) — what was measured, what the platform holds and what it does not, and what each line of the platform page says of a deployment.
2. [The threat model](./30-security/20-threat-model.md) — each threat this version defends, what holds against it, and the tests that hold it.
3. [Sign-in and the policy](./30-security/30-sign-in.md) — how a person signs in and stays signed in, and the content security policy the web app runs under.
4. [The audit trail](./30-security/40-the-audit-trail.md) — what an entry holds and never holds, how its hash is made, and how to check the chain with a tool of your own.
5. [The ASVS checklist](./30-security/50-asvs-checklist.md) — OWASP's standard answered line by line: what the platform does, what it leaves to the deployment, and what it does not do.

The reference stands apart: [the API](./95-reference/10-api.md), [the data model](./95-reference/20-data-model.md), [the quorum releases it reads](./95-reference/30-quorum-releases.md), [how the platform is built](./95-reference/40-architecture.md) and [the glossary](./95-reference/50-glossary.md).

A word that seems to mean something particular, a finding, an occurrence, a run, a judgement, is defined once in the [glossary](./95-reference/50-glossary.md#terms), with the acronyms these pages assume.

## What you are about to use

quorum runs wherever you run it, and writes a result file. The platform is where a person uploads that file and reads it:

```mermaid
flowchart LR
    B["browser<br/>a person"]
    G["Gateway<br/>in a cluster"]
    P["quorum-platform<br/>one binary, web app inside"]
    D[("PostgreSQL<br/>every row under<br/>row-level security")]
    I["identity provider<br/>OpenID Connect"]
    B --> G --> P
    B -. "on one machine" .-> P
    P --> D
    P --> I
```

On a cluster, people reach the platform through your Gateway and sign in at your identity provider. On one machine there is no Gateway and no provider: the browser reaches the loopback, and a code the console prints signs you in. Three things are worth knowing early:

- **A result is a file, and the platform reads it with the release of quorum that wrote it.** A result of a pre-release or a build of quorum is stored, byte for byte, and never read. A result of a later patch of a release held is read with that release's files. Of any other release the platform does not hold, a result older than every release held is refused, and a newer one, or one between two held, is stored, then read or refused once the platform holds its release. [What the platform does with a version](./95-reference/30-quorum-releases.md#what-the-platform-does-with-a-version) has each case.
- **A finding is its fingerprint, within a project.** The same finding in a later run is the same finding, with its number and its history, and one run that does not see a finding resolves nothing: a person resolves it, or the project's rule, after a number of complete runs on the default branch that did not see it. [Runs and history](./20-using/20-runs-and-history.md) has the rules.
- **A decision is a record that is added and never changed.** Each is kept with who made it, when, and the occurrence of the run the person was shown. [The queue and triage](./20-using/10-the-queue-and-triage.md#a-decision) says what one holds.
