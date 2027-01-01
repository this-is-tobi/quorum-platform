# Your first upload

The platform reads what quorum writes. This page signs in, adds the first project and uploads the first result, in the web app, then reads the project's dashboard, and last shows the requests the app makes, which a terminal can make as well. It follows [Try it on one machine](./10-try-it-on-one-machine.md) or [Deploy on Kubernetes](./20-deploy-on-kubernetes.md), and needs a platform that is running and a person who holds the admin role: the first admin is the one [the bootstrap variable names](../20-using/30-roles-and-members.md#the-first-admin), or the local admin on one machine.

## Sign in

Open the platform's address. A person who is not signed in is sent to the sign-in page, in one of two forms:

- **With an identity provider,** the page reads `Sign in to quorum-platform` and offers one button, `Sign in with <the provider's host>`. It sends you to the provider and brings you back to the page you asked for. When the provider's answer is refused, the page says why, in one line that begins `Sign-in failed:`: `it took longer than 10 minutes, or the link was used already`, `the answer names another identity provider than this platform's`, `the identity provider did not exchange the code`, `the identity provider's token did not verify`, or `the identity provider refused it (<its error code>)`. When the provider did not answer at all, it says `The identity provider did not answer: try again in a few seconds.`
- **On one machine,** the page reads `Sign in on this machine` and asks for `One-time code`: the code [the platform printed on its console](./10-try-it-on-one-machine.md#the-code). `Sign in` uses it, and `Print a new code` asks for another, once a minute.

A session that ends while you work sends you back to the page with `Your session ended: sign in again.`, and the page you were on is where you return to.

### A person with no role

The first time someone signs in, the organization gives them no role. They see who they are and what an admin needs to give them one:

```text
No role yet
You are signed in as <name>, and this organization gives you no role yet.
An admin can give you one; they need your identity:
<the provider's host> · <subject>
```

While the organization has no admin at all, the page adds the way to name the first: `No admin exists yet: whoever deploys the platform names the first one with QUORUM_PLATFORM_BOOTSTRAP_ADMIN (the chart's bootstrapAdmin.subject).`

## Run quorum

quorum writes its result as JSON when stdout is no terminal, and with `-f json` wherever it is one. The platform takes the file as it is:

```bash
git diff origin/main...HEAD | quorum -f json > result.json
```

A result of a review is what the platform reads. The result of a judgment, which measures the panel and not the code, is refused: see [what each answer means](#what-each-answer-means). The platform reads the releases of quorum that [the releases it holds](../95-reference/30-quorum-releases.md) lists, and says which when it starts.

## The first run

An admin who signs in to a platform with no project lands on the first run, the projects page of a platform that holds none: every seat of its half circle is free, and under it stand three steps to a first judgement.

```text
No project yet
Your organization's findings, kept across runs and judged by people. Three steps lead to the first one.
1  Add a repository
   Repository, Name, Slug, Default branch
   [Add the project]
2  Send a first result
   Run quorum with -f json and upload the file, or add one job to its CI.
3  Read and judge
   The dashboard shows what the panel kept, and what nobody has judged.
Reads results of quorum 0.18.0 to 0.22.x · your sign-in: <the provider's host>
```

The line at the foot says which releases of quorum the platform reads (`0.18.0 to 0.22.x` here, the `x` for every later patch of the last), and how you sign in: the provider's host, or `a one-time code on this machine`. Anyone but an admin reads the first run's half circle, its title and the first of the two sentences under it, then `An admin adds the first repository.` in place of the steps and that line.

The second step names two ways to send a first result: the upload that the next section describes, and a step in the project's CI, which [Results from CI](../20-using/25-results-from-ci.md) sets up from the project's settings. The form of the first step is the one `Add a project` opens on the projects page. The name and the slug are filled from the repository as you type it, until you write your own: the name is the repository's `<name>` as it is written (`payments` for `https://code.example.com/acme/payments`), the slug `<owner>-<name>` in lower case (`acme-payments`); the default branch is `main`.

`Add the project` adds it and leads to the project's dashboard, which reads `Waiting for a first run`. The three steps stay under that head, the first one `done` with the repository and its branch under it, and `Send a first result` the current one, until a run of the project has been read. Every project no run has reached shows them, the first one or the tenth.

Every project after the first is added from the projects page: `Projects` in the bar at the top, then `Add a project`, which opens the same four fields in a dialog, or `Add a project` at the end of the project switcher's list. [Projects](../20-using/05-projects.md) says what the page holds, and what a project's settings and its archive are.

## The upload page

On a project's pages, `Upload` in the bar leads to `/projects/<project>/upload`, a page that reads `Upload a result`. Under the title it says what to do, then, to an admin, who manages CI's trust, that CI can send results with no upload, in a sentence whose last three words, `set it up`, lead to [`Results from CI`](../20-using/25-results-from-ci.md) in the project's settings; anyone else reads the first sentence alone. The project is the address's, and the bar says it. The drop zone holds the `Choose a file` button, and beside it from 940 pixels, under it on a narrower screen, `To make one` gives the command that writes a result and says which releases of quorum the platform reads. The command compares against the project's default branch, and against `main` when the branch is more than letters, digits, `.`, `_`, `-` and `/` with a letter or a digit first, since the line is pasted into a shell. The address `/upload` goes to the upload of the project you visited last, and stays on `/upload` when you visited none, or the one you visited takes no result: there a `Project` select lists the projects that take results and that you may upload to, and choosing one leads to that project's upload. With no project at all, `/upload` goes to the first run (`/`), and with every project archived, to the projects page. Your name, at the right of the bar, opens a menu that says how you signed in, with your role in the organization, or `a role on 2 projects` when you hold none there, and holds `Sign out`. The upload page of a project reads:

```text
Upload a result
Run quorum anywhere, then drop the file it wrote. CI can send results with no upload: set it up.

Drop result.json here        To make one
[Choose a file]              git diff origin/main...HEAD \
                               | quorum -f json > result.json
                             A result quorum 0.18.0 to 0.22.x wrote is read. A newer release's is
                             stored, and read once the platform is updated.
```

An archived project takes no new result: the page says `<project> is archived: it takes no new result.` in place of the zone, with `Restore` for an admin, which restores the project and puts the focus on `Choose a file`. A role that cannot upload reads `Your role, viewer, cannot upload: a triager or an admin can.` in its place too.

Drop the file on the zone or choose it with the button. The page says what it is doing, `Reading <file name>…` and `Uploading <size>…`, and then what became of the file, in the platform's own words, with `Upload another` under them, which brings the zone back:

- **Stored.** A title, `Stored run #7 of example-project`, with `range aaaaaaa...ccccccc, quorum 0.18.0, a full result.` under it, then a line for each profile, such as `code-review`, a seat for each finding it kept (or a bar for each line once a profile kept more than 14) and `1 kept, 1 new · 0 seen before · 0 unreviewed · 0 discarded`, and a link, `Open run #7`, to the run's page in the project the result went to.
- **A duplicate.** `This result is run #7 already: it was stored once, and nothing changed.`
- **Stored, not read.** The platform's `note`, as it sent it: `Stored, not read: quorum <version> is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.` For a pre-release or a build of quorum, which no update reads: `Stored, not read: quorum <version> is not a release, and this platform reads releases only.`
- **Refused.** `Refused:` and the title of the platform's problem, as it sent it: [what each answer means](#what-each-answer-means) lists them. The one sentence the app writes itself is for a role that cannot upload, which it says before you try: `Your role, viewer, cannot upload: a triager or an admin can.`
- **Not reached.** `The upload did not reach the platform: <what failed>. Try again.`

An answer can come when the page has no place left for it: you moved to another page or to another project's upload, or the project was archived, or your role to upload was lost, while the file went up. It is then said in a toast, which names the project the file was sent to, `Upload to example-project: Refused: The file is not JSON.` (a stored run's title names its project already), and holds `Open run #7` where the answer names a run. The toast stays 8 seconds, and longer while the pointer is over it. A press on its words leaves a dialog that is open, and what you typed there, as they are; `Open run #7` leaves that page for the run's. Nothing is said once you have signed out or your session has ended.

A file name, a project's name and anything else a result or a person wrote is shown as text, with each control character, each invisible formatting character and each unpaired surrogate written as `<U+XXXX>`: what you read is what is there.

## The dashboard

After the first result is read, the project's dashboard, at `/projects/<project>`, is where the findings are read first. It is drawn here from the browser suite's fixture, a project named `payments` of four runs and nineteen decisions, in the light and the dark theme, which a person chooses in the menu at the right of the bar:

![The dashboard of the payments project in the light theme](../images/dashboard-light.png)

![The dashboard of the payments project in the dark theme](../images/dashboard-dark.png)

At the head, the page says how many findings wait for a person, seats every open one that is not suppressed in a half circle and leads to the next one to judge. Under it come what else needs a person, where the findings are, what each run kept, what each profile found, the last run, how the judging goes and how far the labels are; a graph's `Table` button swaps its drawing for the numbers it is drawn from. Each count of the half circle's key, each profile and each count above zero in a table is a link to the queue filtered to the findings it counts, as is each folder of a project too large for a map by file, and the list says as many as the count did. [Dashboards and graphs](../20-using/15-dashboards-and-graphs.md) says what each counts, and [the queue and triage](../20-using/10-the-queue-and-triage.md) is where a person decides what is real.

## From a terminal

The requests the pages make, for a script or a pipeline. The session is the cookie that signing in gave.

### Add the project

A project is a repository the organization follows, and what results are uploaded to. Adding one needs the admin role, and the request, like every request that changes something, carries `X-Quorum-Platform: 1`. The session is the cookie signing in gave, here kept in `cookies.txt`:

```bash
curl -s -b cookies.txt http://localhost:8080/v1/projects -H 'X-Quorum-Platform: 1' \
  -H 'Content-Type: application/json' \
  -d '{"repository":"https://code.example.com/example/project","name":"Example project","slug":"example-project","defaultBranch":"main"}'
```

```json
{"slug":"example-project","name":"Example project","repository":"https://code.example.com/example/project","defaultBranch":"main","createdAt":"2026-12-02T09:30:00Z"}
```

- **The repository** reads `https://<host>/<owner>/<name>`, with no credentials, port, query or fragment, and at most 200 characters. A final `.git`, as in the address a forge gives to clone a repository, is dropped. Anything else is 422 `project.repository-invalid`.
- **The slug** is what the project's routes call it by: lower-case letters, digits, dots, underscores and hyphens, from 1 to 64 characters, starting and ending with a letter or a digit. Another project of the organization with the same slug is 409 `project.slug-taken`.
- **The name** is what people read, from 1 to 100 characters with no control character: one that holds a line break, a tab or U+0000 is 422 `request.invalid`.
- **The default branch** is `main` when it is left out.

### Upload the result

The body is the file's bytes, exactly as quorum wrote them: the platform takes them as they are, and does not need them parsed or reformatted first.

```bash
curl -s -b cookies.txt http://localhost:8080/v1/projects/example-project/runs -H 'X-Quorum-Platform: 1' \
  -H 'Content-Type: application/json' --data-binary @result.json
```

Uploading needs the triager or the admin role. The platform checks the bytes before it stores anything, in this order: their size, that the project takes results, whether they are a run of the project already, that they are JSON, that they are a quorum result, the release that wrote them, that they are no judgment's, and that they are the structure that release writes and meet the rules a schema cannot hold. [The releases page](../95-reference/30-quorum-releases.md#what-is-checked-and-in-what-order) lists the checks.

```json
{"run":{"number":1,"quorumVersion":"0.18.0","view":"full","source":{"kind":"range"},"status":"read"},"status":"read","duplicate":false,"profiles":[{"profile":"code-review","kept":1,"new":1,"seen":0,"unreviewed":0,"discarded":0}]}
```

### What each answer means

| Answer | It means |
| --- | --- |
| 201, `status: read` | A new run of the project, numbered in the order the project received its results. Its exact bytes are kept, and what it holds is read: the profiles it ran, how many findings each has kept, left unreviewed and discarded, of the kept ones how many are new and how many were seen before, and what it reviewed of each file. |
| 200, `duplicate: true` | These exact bytes are a run of the project already: that run is answered, and nothing changed. The same result uploaded to another project is a run of that project. |
| 202, `status: stored-unread` | The result is of a version of quorum the platform does not read. It is kept with its bytes and nothing more is read of it. One of a release the platform does not list, a newer minor or major than the ones it holds among them, is read when the platform is updated to hold the release; one of a pre-release or a build is never read. `note` says which in words. A later patch of a release the platform holds is read at once, and answered 201. |
| 409 `project.archived` | `<slug> is archived: it takes no new result.` The project takes no result while it is archived, a duplicate of a run it holds included: an admin restores it on [the projects page](../20-using/05-projects.md). |
| 413 `upload.too-large` | `The result is over the platform's cap of <cap>.` The cap is [`QUORUM_PLATFORM_MAX_RESULT_BYTES`](../20-using/40-configuration.md), 16 MiB by default. |
| 422 `upload.not-json` | `The file is not JSON.` An empty file is not, which is what `quorum ... > result.json` leaves after a run that failed. |
| 422 `upload.too-complex` | `The result holds more values, or nests deeper, than the platform reads in one upload.` A result holds at most one value for each 32 bytes of the cap, and 128 levels, which no result of quorum comes near. |
| 422 `upload.not-a-result` | `The file is not a quorum result: it has no meta.version, or one that is no semantic version.` |
| 422 `upload.older-release` | `The result is of quorum <version>, older than <first>, the first release this platform reads: review again with quorum <first> or later.` |
| 422 `upload.judged` | `A judgment's result measures the panel, not the code: upload a review's result.` |
| 422 `upload.not-valid` | `The result is not one quorum <version> writes, at <path>.`, or, for a rule a schema cannot hold, the rule's words after the place. |
| 429 `upload.busy` | `The platform is reading 4 results already: try again in a few seconds.` The answer carries `Retry-After: 5`. |
| 404 `project.not-found` | `No such project.` |
| 403 `authz.denied` | The role cannot upload: a viewer reads, and a triager or an admin uploads. |

**A refusal names its cause and nothing of the document.** The place in `upload.not-valid` is written as quorum writes the places of its own refusals: the keys of a result that are a name of its own, such as `kept`, `votes` and `angle`, written as they are, and a key a person chose, of a record, written `*` when it is not 1 to 64 letters, digits, underscores, dollars and hyphens. A value is never repeated, in an answer or in the log.

### What the platform keeps

- **The exact bytes.** Every run keeps the bytes it was uploaded as, gzipped, with their SHA-256: `GET /v1/projects/example-project/runs/1/result` answers them byte for byte as an attachment named `run-1.json`, whatever was read of them.
- **What was read.** `GET /v1/projects/example-project/runs/1` answers the run: how it reached the platform, who uploaded it, its source, its release and view, its status, when it started and how long it took, when the platform received it and how long reading it took, and the result's `meta` as it was stored. `GET /v1/projects/example-project/runs` lists the runs, the newest first, 50 to a page unless `limit` says otherwise, and answers `next`, the cursor of the page after, while there is one.
- **U+0000.** A text a table cannot hold, the character U+0000 that a result may hold in a vote's reasoning, an evidence or a gap's detail, is stored as the eight characters `<U+0000>`. The bytes are kept as they were.
- **A public view.** A result that says it is a public view, with `meta.view` `public`, is checked against the view's schema and marked `public`. Its profiles' discarded counts are the ones the view states, which include the findings it withheld.

## Next

[Projects](../20-using/05-projects.md)
