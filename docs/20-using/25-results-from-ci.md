# Results from CI

A CI job can send quorum's result to the platform without a person's password or a secret stored in the CI: the job presents the token its CI gives it to the platform, the platform trades that token for one that uploads to one project, and `quorum-runner` does both and prints what the platform made of the result. A person at a terminal can send it too, with no CI at all: the runner shows a code, and the person allows it on the project's page. This page is what a submission is, what a project trusts of a CI so that a job may submit and where an admin sets it, what the run it makes says of the job, where to get the command, how to run it, how a person submits from a terminal, and each line and exit it ends with.

## What a submission is

**A submission is a claim of what the CI ran.** The platform checks who is claiming, and not what is claimed: the token says which repository, which workflow and which event the job ran as, and the platform trusts it when a trust binding of the project says so. It does not run the review again or compare the result with the repository's code, so a job that is trusted can submit any result of a quorum release the platform reads, as a person who uploads one can. The run keeps what the token said of the job beside its result.

A submission makes a run as an upload does, and everything [Runs and history](./20-runs-and-history.md) says of a run holds for it. What differs is who may send it: a job holds no role, and the token it ends with can do one thing, upload to one project.

## What a project trusts

A project trusts a CI through its **trust bindings**, at most 8. A binding names:

| Member | What it holds |
| --- | --- |
| `issuer` | The issuer of the CI's tokens, one of those `QUORUM_PLATFORM_CI_ISSUERS` names: by default GitHub Actions', `https://token.actions.githubusercontent.com` |
| `repository` | `<owner>/<name>`, which people read and the platform never matches, since a repository can be renamed |
| `repositoryId` and `ownerId` | The numeric ids of the repository and of its owner, which no rename or transfer changes, and which a token is matched on. On GitHub, `gh api repos/<owner>/<name> --jq '.id, .owner.id'` prints them |
| `workflow` | The workflow's path, `.github/workflows/<file>.yml` or `.yaml`: a token is matched on the repository's own workflow at that path, so a reusable workflow of another repository does not match |
| `events` | One to four of `push`, `pull_request`, `workflow_dispatch` and `schedule`. `pull_request_target` never submits: it runs with the base repository's secrets on a pull request that may come from a fork |

An admin writes one with `PUT /v1/projects/{project}/trust-bindings/{binding}`, and [the API page](../95-reference/10-api.md) lists its four routes:

```json
{
  "issuer": "https://token.actions.githubusercontent.com",
  "repository": "acme/payments",
  "repositoryId": 74,
  "ownerId": 65,
  "workflow": ".github/workflows/review.yml",
  "events": ["push", "pull_request"]
}
```

A binding is read and written by `projects.write`, which only an admin holds, since who may submit decides what a project holds.

In a private repository whose settings send write tokens to workflows from fork pull requests, a fork's pull request gets a token naming this repository, so a binding on `pull_request` accepts the fork's result: there, bind `push` alone.

### Setting it in the app

An admin sets a project's trust on its settings page, in the section `Results from CI`, between `Details` and `Rules`. The dashboard of an active project no result has reached leads an admin to it with the link `Add one step to its CI`, under its title. The sentence there, and the second of the first steps, name that step to an admin alone. The section says what a CI job does here, then draws each of the project's bindings as what is wired to it: three boxes joined by a short line, the repository with its two ids, the workflow file's whole path and the events, then the project. Under them are the binding's buttons, which name it, `Edit ci` and `Remove ci`:

```text
Results from CI
[ acme/payments    ]--o[ .github/workflows/review.yml ]--o[ Payments                       ]
[ repository id 74 ]   [ on push and pull_request     ]   [ Waiting for a first submission ]
[ owner id 65      ]   [                              ]   [                                ]
[Add a trust binding]  [Edit ci]  [Remove ci]
```

The boxes stand one under the other below 940 pixels, and a screen reader reads them as a list named `Trust binding ci`. With one binding, `Add a trust binding` stands in the row of its buttons; with several, under the last of them.

`Add a trust binding`, `Edit ci` and `Remove ci`, for a binding named `ci`, ask an admin who signed in more than 10 minutes ago to [confirm it is them](./32-teams-and-projects.md#confirming-it-is-you) first.

`Add a trust binding` and `Edit ci` open one form. On a window at least 26rem tall its title and buttons stay in view while its fields scroll; on a shorter one, as on a screen zoomed far in, the whole form scrolls. A name the project already holds is refused and never replaced, so an add cannot overwrite a binding by accident, and an edit keeps the name, which is the binding's address. Each field is the member of the binding it is named for:

| Field | What to write |
| --- | --- |
| `Name` | Lowercase letters, digits and hyphens. It starts on the first of `ci`, `ci-2`, `ci-3` the project does not hold |
| `Forge` | The CI's issuer, written `GitHub Actions, token.actions.githubusercontent.com`. It is text while the platform trusts one issuer, and a choice when it trusts several |
| `Repository` | `owner/name`, as on github.com, which people read. It starts on the project's own repository |
| `Repository id` and `Owner id` | The two numbers a token is matched on, which no rename or transfer of the repository changes: a name can pass to someone else, and a token of theirs would then match a binding that was written for you. The form shows the command that prints them, `gh api repos/<owner>/<name> --jq '.id, .owner.id'`, with `Copy the command`; it writes the repository in only when what you typed reads as `owner/name`, since a command is pasted into a shell |
| `Workflow file` | The workflow that submits, `.github/workflows/quorum.yml` to start. A workflow of another repository does not match |
| `Events` | `push` and `pull_request` to start; `workflow_dispatch` and `schedule` are the others. `pull_request_target` is not offered |

The form asks nothing of the browser: the platform judges every field, and says what is wrong in its own words under the field, which is marked invalid and takes the focus (the first of the two ids for the ids, the first event for the events). The name alone is held first, since it is the last part of the route the form sends to: an empty name, or one with a slash, a space or anything but letters, digits and hyphens, is said under `Name` in the platform's words for it, `The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit.`, and no request is made. A refusal that belongs to no field, such as a ninth binding, is said above the buttons. `Save the trust binding` saves, closes the form, says `Saved the trust binding <name>.` to a screen reader, with `The job to copy is below.` when the save is what brings the job, and puts the focus on the saved binding's `Edit ci`; `Cancel` and Escape close it and give the focus back to the button that opened it.

`Remove ci` asks first, `Remove the trust binding ci?`, and says what ends with it: the jobs it accepted can no longer submit, and the submit tokens it gave stop working now. `Remove` in the dialog removes it, says `Removed the trust binding ci.` and puts the focus on `Add a trust binding`; `Cancel` and Escape remove nothing and give the focus back to the `Remove ci` that asked. A refusal stays in the dialog.

**The job to copy** stands under the bindings once the project holds a binding that can match a token, one whose issuer the platform trusts, with the sentences that say where the runner must reach, the platform's public address, and that a self-hosted runner runs a fork's pull request too. It is the YAML of one job, with the platform's address and the project's slug in its last line, in a block a keyboard reaches with Tab, and `Copy the job` copies it whole:

```yaml
  submit:
    needs: review
    if: ${{ !cancelled() && needs.review.result != 'skipped' }}
    runs-on: self-hosted
    permissions:
      id-token: write
    steps:
    - name: Download the result the review job saved, by its artifact id
      if: ${{ needs.review.outputs.result-id != '' }}
      uses: actions/download-artifact@9000827ccba6bdab643e8b6fd33ac0654aef8333 # v8.0.2
      with:
        artifact-ids: ${{ needs.review.outputs.result-id }}
        path: ${{ runner.temp }}
        digest-mismatch: error
    - run: quorum-runner submit --url https://platform.example.com --project acme-payments "$RUNNER_TEMP/quorum-result.json"
```

It goes in the workflow that runs quorum, after a job named `review` that saves the result file `quorum-result.json` as an artifact and says the artifact's id as its output `result-id`: rename them in the copy when yours differ. The job runs when `review` failed too, and downloads only when an artifact was saved. It runs on a runner that has `quorum-runner` on its path, which [Get it](#get-it) says where to find, and its `id-token: write` is the one permission it holds, and the one [Run it](#run-it) needs: the download takes an artifact of this same run by its id, which needs no `actions: read`, and `digest-mismatch: error` fails it when the artifact's digest is not the one GitHub recorded at the upload. The project's slug is in the last line, which is why it never changes: a workflow that names it keeps working.

The action is pinned by its commit, with its version in the comment, and not by its tag: the job holds `id-token: write`, so any step in it can ask for a token that the binding accepts, and a tag that moved would run someone else's code with that permission. Keep the pin, and bump it with the repository's dependency bot.

`runs-on: self-hosted` is the example's: a runner of your own network reaches a platform on it, and can carry `quorum-runner` in its image. A self-hosted runner runs any job that names it, and a fork's pull request runs its own copy of the workflow, so a fork can name it too. The fork's run holds no `id-token: write`, since GitHub makes a fork's write permissions read-only ([What a project trusts](#what-a-project-trusts) has the one exception), but a runner that is not ephemeral keeps what the fork's job left for the jobs after it, this one on the default branch among them, whose token a binding accepts: [Hardening for self-hosted runners](https://docs.github.com/en/actions/reference/security/secure-use#hardening-for-self-hosted-runners). In a repository that takes pull requests from forks, run this job on a runner that takes one job and is removed (a just-in-time runner, as Actions Runner Controller makes), require approval of every outside contributor's run (**Require approval for all external contributors**, since the first-time options skip an author who has had a change merged), or use GitHub's runners when the platform's address is public.

The section says `Waiting for a first submission` while CI has submitted nothing to the project. Once it has, it names the newest run CI submitted, the run linked and its time a time, which stays when its binding is removed, since the run does. With one binding the project's box says it, `last sent run #17, 2h ago`; with several, a line under them does, `Last submission: run #17, 2h ago`, since the platform does not say which binding sent it, and once no binding is left that line stands under `No trust binding yet.` While it waits, the section reads its list again whenever the tab comes back, so that a person who went to see the CI's run finds it changed.

What the section says in the other states:

- **A role that does not manage CI's trust** reads `Your role, <role>, cannot manage CI's trust: an admin can.` in place of the list, and the app asks the platform nothing for it.
- **A platform that trusts no CI issuer** says `This platform trusts no CI issuer, so results arrive by upload, or from a terminal with a person's sign-in. An operator sets QUORUM_PLATFORM_CI_ISSUERS.`, offers no binding to add and draws no job. A binding it already holds reads `Inactive: this platform trusts no CI issuer.` and keeps `Remove ci`.
- **A binding whose issuer is no longer trusted** reads `Inactive: its issuer is not trusted here any more.` It keeps `Edit ci`, which starts on a trusted issuer and says under `Forge` that the binding's issuer is not trusted any more and that saving moves it there, whose ids differ, and `Remove ci`. It matches no token, so no line leads from its workflow to the project, and it counts for neither the job nor the waiting line: while every binding is inactive, neither is drawn.
- **An archived project** reads its bindings as they were, each with its name under its boxes, with no button and no job, under the archived banner, since it takes no new result.
- **A section that did not load** says `Results from CI did not load: <the platform's title> Reload to try again.` with a `Reload` that asks again, and `Loading Results from CI…` once the read has taken 300 ms.

### The exchange

The job's CI gives it a token for an audience it names, and the runner names the platform's own address. The runner sends that token, and the project it submits to, to `POST /v1/token`, which takes RFC 8693's token exchange. The platform answers a **submit token** when:

- the token's issuer is one the platform trusts, its signature is that issuer's, and it was issued in the last 10 minutes;
- it has not been exchanged before: the platform keeps the identifier, the `jti`, of each token it exchanged, so that a token someone copied from a log is no use a second time;
- a binding of the project accepts its claims: the repository's id and its owner's, a listed event, the workflow.

A submit token lasts 10 minutes and uploads a result to that project, and to no other. The runner holds it in memory: no line of the command and no address of a request ever carries it, nor does the CI's token or the token that asked for it.

**What a binding takes back, it takes back at once.** Replacing a binding, which narrows what it trusts, ends every submit token it issued at that moment, and keeps their `jti`s, so that a CI token that was exchanged cannot be exchanged again. Deleting a binding forgets them: its tokens are deleted with it, and with them the identifiers of the CI tokens they came from. So a CI token that was exchanged under a deleted binding can be exchanged again only if an admin creates a binding that accepts it while the token still has minutes left of its 10, and nothing but that re-creation reopens it.

**The exchange is tested on a cluster, behind the chart's network policy.** `make e2e-kind` deploys, beside the platform, a forge of CI tokens that stands for GitHub's, as a Deployment of its own, and sets `config.ciIssuers` and `networkPolicy.egress.ci` to it: the one rule that lets the platform's pods reach it. The test adds a binding for the forge's job through the API, runs `quorum-runner`'s code in the test, and not the built binary, with the platform's public address and the forge's request token, and reads the run: its provenance is `ci`, with the claims the forge's token made. The same file submitted again, with a CI token of its own, ends `already submitted: run #1 of <project> holds these exact bytes`, and the project holds one run. [Trust in CI](../30-security/10-the-boundary.md#trust-in-ci) says what the platform checks, and what it does not.

## What a run from CI shows

A run a job submitted says so in the first of the run page's boxes, `Sent by CI`, with what the job claimed in three lines, and a note under the boxes:

```text
acme/payments, review.yml
pull request 42, commit 1f3a9c2
run 1234 attempt 1 on github.com
What CI says it ran: the platform checked which job submitted, not what it ran.
```

Every part of the three lines is what the job's token claimed, and the platform checked the token and no more: the repository, the workflow's file name, what started the job, the first seven characters of the commit it ran on, the run's id with its attempt, and the forge's host. The note says it again in the words of what a submission is: the platform knows which job submitted, and not what that job ran. What started the job reads:

| The job was started by | The lines say |
| --- | --- |
| A push to a branch | `push to <branch>` |
| A push of a tag | `push of tag <tag>` |
| A pull request | `pull request <number>` |
| A schedule | `schedule on <branch>` |
| A person, from the forge | `run by hand on <branch>` |

A claim is a CI's own word, so the app draws each one as text and nothing else: a character that hides or reorders text is shown as `<U+XXXX>` here as it is everywhere. The repository, the commit and the run are links to the forge's own pages, and so is the pull request of a pull request's job, but only for a forge whose host is a host name or an address, as an operator's issuer names it (`github.com`): a host with a port, a scheme, a path or anything else a link could read as more leaves the words and makes no link. A link goes nowhere the platform does not name in the lines, shows the host in the box it is in, and sends no referrer and no opener.

**The runs' list** says who sent a run in a few words, under what it read: `uploaded by <name>` for a result a person uploaded, `CI · <what started the job>` for one a job submitted, `CI · push to main` for example.

**A finding of such a run** carries `View on <host>` beside its place, a link to the finding's file, and its line when it has one, at the commit the run reviewed up to: the run's head for a range, and the commit of a list of paths. A run that is not a CI job's has none, and neither has one whose host, repository or commit is not what an address is made of, or whose changes are those of a working tree, which no forge holds. The platform sends the three the address is built from, the host, the repository and the commit, and the app builds the address and checks each again.

## A rule needs a review of the default branch

A project's [rule](./10-the-queue-and-triage.md#a-rule-that-resolves) resolves a finding once complete runs on the default branch no longer see it, so **the rule needs a review that runs on push to the default branch**: a workflow that reviews pull requests alone gives it no run to count. The workflow's `push` trigger names the project's default branch, and the project's binding lists `push` among its events. A run of another branch, of a pull request, or one a person uploaded, is not counted. **A push counts for a finding only when it reviewed the finding's file whole**: a run that reviewed a diff says nothing of the files it did not review, and a run that reviewed a file in part is no evidence of what is absent from it, as [the history line](./20-runs-and-history.md#the-history-line) says of each. quorum's guide says how to set the review of a push up: [reviewing pushes to the default branch](https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/80-reports.md#reviewing-pushes-to-the-default-branch).

## Get it

`quorum-runner` is one static binary that links the Go standard library and nothing else, and a release of the platform attaches it, for `linux` and `darwin` on `amd64` and `arm64`, as `quorum-runner_<version>_<os>_<arch>.tar.gz`, with `checksums.txt`, which names the SHA-256 of each archive. An archive holds the binary, `LICENSE` and `NOTICE`. The build is static and its files carry the commit's time and not the build's, so two builds of a release are the same bytes.

Download it from the release with the GitHub CLI, and check it:

```bash
gh release download v<version> --repo this-is-tobi/quorum-platform --pattern 'quorum-runner_*_linux_amd64.tar.gz' --pattern checksums.txt
sha256sum -c checksums.txt --ignore-missing
gh attestation verify quorum-runner_*_linux_amd64.tar.gz --repo this-is-tobi/quorum-platform --signer-repo this-is-tobi/github-workflows
tar -xzf quorum-runner_*_linux_amd64.tar.gz quorum-runner
```

`<version>` is the release's number, `0.3.0` for the release `v0.3.0`. The sums come from the same release as the archives, so they catch a damaged download and not a swapped one; on macOS, `shasum -a 256 -c checksums.txt --ignore-missing` reads them too. The attestation catches a swapped one: it is a signed record that GitHub Actions built the archive from this repository. `--signer-repo` names the repository of the shared workflow that signs it, and without it the check fails.

**The image.** A release also publishes the image `ghcr.io/this-is-tobi/quorum-platform-runner`, for `linux/amd64` and `linux/arm64`, tagged with the version, its minor and major, and `latest`. Its entrypoint is the command and it holds the binary alone over the platform's own base, with no shell: `docker run --rm ghcr.io/this-is-tobi/quorum-platform-runner:<version> version` prints the version. The release's attestations are the build provenance of each archive and a signature of `checksums.txt`, and the image's provenance, signature and SBOM. Check the image as you check an archive:

```bash
gh attestation verify oci://ghcr.io/this-is-tobi/quorum-platform-runner:<version> --repo this-is-tobi/quorum-platform --signer-repo this-is-tobi/github-workflows
```

`make build` writes the command as `bin/quorum-runner` too, beside the platform's own binary, for a person who builds from the source.

## Run it

The command needs the platform's address, the project's slug and the result file:

```bash
quorum-runner submit --url https://platform.example.com --project acme-payments result.json
```

In a GitHub Actions job it reads the two variables the job's runner sets when the job may ask for a token, `ACTIONS_ID_TOKEN_REQUEST_URL` and `ACTIONS_ID_TOKEN_REQUEST_TOKEN`. The job holds them when its permissions hold `id-token: write`:

```yaml
permissions:
  contents: read
  id-token: write
```

Run it after the step that writes `result.json`. A job with no such permission has no token to give, and the runner says so and stops: it never waits for a person where the variable `CI` is set, which GitHub Actions and most CIs set, and the job has no one to ask. At a terminal, with no CI token, it signs a person in instead, as [From a terminal](#from-a-terminal) says. The job's request token is sent to the address `ACTIONS_ID_TOKEN_REQUEST_URL` names, and the runner takes the same two addresses as it does for `--url`: `https`, or `http` on this machine's loopback, and it sends nothing to any other.

| Flag | What it is |
| --- | --- |
| `--url` | The platform's address: a scheme and a host, and no path, query, fragment or credentials. It is `https`, or `http` on this machine's loopback. The runner turns it into its origin, so `https://Platform.example.com/` and `https://platform.example.com:443` read as `https://platform.example.com`, which is the audience the platform compares, as text, with its own `QUORUM_PLATFORM_PUBLIC_URL` read in that form too, so that the address its settings give is the one to use |
| `--project` | The project's slug, as the projects page shows it |
| `--timeout` | How long the whole command may take, retries included, except the wait for a person at a terminal, which the code's 10 minutes bound ([From a terminal](#from-a-terminal)): `5m` by default |
| the file | The one result file, a regular file. It is sent as it is, read from the disk as it goes, and never held whole in memory |

A self-hosted runner that runs in a cluster submits to the public address too, and [Deploy on Kubernetes](../10-getting-started/20-deploy-on-kubernetes.md#the-chart) says what its network must reach. `quorum-runner version` prints the build's version, and `quorum-runner help` the usage. The runner follows no redirect, since a redirect could carry a token to another host. It gives the CI's token request and the exchange 30 seconds each, and the upload 2 minutes, which is the time the platform itself allows a result's body to arrive in, so that a request the platform would take is not cut short by the runner on a slow link. `--timeout` bounds the whole, except the wait for a person at a terminal, which the code's 10 minutes bound ([From a terminal](#from-a-terminal)).

### The step summary

When the job names a file in `GITHUB_STEP_SUMMARY`, the runner adds a line to it once the result is a run of the project: `submitted to the platform as run #17: https://platform.example.com/projects/acme-payments/runs/17`. A summary that cannot be written is a warning on the error output and changes neither the exit nor the run.

## From a terminal

A person submits from their own prompt, with no CI token, and the platform takes the submission as theirs: the run is an `upload` by that person, and the page shows it as it shows any upload. They need a role that uploads on that project, a triager's or an admin's, in the organization or [on the project itself](./32-teams-and-projects.md). The runner asks for it when its error output is a terminal and the variable `CI` is not set (a character device that is not the null device), and at no other time. A command whose error output is piped or redirected, or run where `CI` is set, ends `refused: no CI token here: ...` before it makes any request, since no one is there to read a code.

```text
to submit as yourself, open https://platform.example.com/projects/acme-payments/device and enter WDJB-MJHT
waiting for you to allow it there (the code expires in 10 minutes)
```

The two lines go to the error output. The person opens that address in a browser where they are signed in, as they usually are, types the code and presses `Continue`. The page asks the platform for when that terminal began, which changes nothing, and shows the request before it asks: `quorum-runner asks to submit results to acme/payments as <your name> for 10 minutes. It was started 2m ago.`, then `Allow it only if you started it yourself, on your own machine.` and the two buttons, `Allow` and `Deny`. Neither is the default and Enter in the field of the code is `Continue`, so a person who types a code they were handed and presses Enter has allowed nothing. After it, the page says `Allowed. Go back to your terminal: it submits as <your name> until <time>.` or `Denied. The terminal's request ends.`, and the focus moves to those words.

| The page says | When |
| --- | --- |
| The problem's title under `Code`, `No sign-in waits for this code at this project: check the code on your terminal, or start again.` | The code is wrong, was decided already, or ended |
| `Too many codes tried: wait a few minutes.` | The person's fifth wrong code in 10 minutes was the last that the platform reads |
| `Your role, viewer, cannot submit results: a triager or an admin can.`, and no form | The role holds no `runs.upload` |
| The archived banner, and no form | The project is archived |
| `No such project: <slug> is not one you can read.`, and no form | The platform holds no project of that slug: check `--project`. The terminal does not say it, since [the platform tells no one who is not signed in which projects there are](../30-security/30-sign-in.md#the-device-sign-in): interrupt it and start again |

The runner asks for the token every 5 seconds, and 5 seconds longer each time the platform tells it to slow down. When the person has allowed the code, the next ask answers a submit token that is theirs, for this project, which ends at the time the page named when they allowed the code, counted from the allow and not from the ask, so a few seconds sooner than 10 minutes from the ask that answers it, and the runner uploads the file with it, as it does after an exchange: the rest of the page, the lines and the exits, holds. When the person denied it the runner ends `refused: the sign-in was denied at the platform`, exit `2`. When the code's 10 minutes end first it ends `could not submit: the code expired before it was allowed`, exit `1`. What bounds the wait is the code's life, which the second line says, and not `--timeout`: that bounds the start, and counts again from the moment the token arrives, for the upload. An interrupt while it waits ends `could not submit: interrupted`.

**The sign-in is the person's, and so is what it asks of them.** The runner never sees the person's session, and the code it shows is of no use without it. A person who allows a code they did not start hands whoever started it their uploads to that project for 10 minutes, which no check of the platform can replace. [The device sign-in](../30-security/30-sign-in.md#the-device-sign-in) says what the platform keeps, counts and refuses.

## What it prints

A line of the platform's, a project's name, a refusal's title or a result's note, is text from outside, and the runner prints it as quorum prints a line: each hidden or control character is shown as `<U+XXXX>`, so that a name cannot rewrite the log around it, and a line that would begin a workflow command of GitHub Actions is broken before it does. Its rules are quorum's, and a test holds them to the vectors of each quorum release the platform reads.

**A result that was read** says what the platform made of each profile and the run's address:

```text
submitted run #17 of acme/payments: range 1f3a9c2...7b2e4d0, quorum 0.19.0, a full result
  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap
  https://platform.example.com/projects/acme-payments/runs/17
```

The first line names the run's source as the web app does, and its view, `a full result` or `a public view`. A profile reads `nothing kept`, `(new)` when each kept finding is new, `(seen before)` when each was found before, and counts both otherwise. The gaps of the run read `no gap`, `1 gap` or `3 gaps`.

**A result stored unread**, from a version of quorum the platform does not read, says so, with the platform's note when it has one, and the address:

```text
stored run #17 of acme/payments, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.22.x. It is read once the platform is updated.
  https://platform.example.com/projects/acme-payments/runs/17
```

A result of a pre-release or a build of quorum is stored too, and no update reads it: its note says `quorum 9.0.0-rc.1 is not a release, and this platform reads releases only.` Review with a release for the platform to read what it found.

**The same bytes again** are the run they made, and nothing is written twice:

```text
already submitted: run #17 of acme/payments holds these exact bytes
  https://platform.example.com/projects/acme-payments/runs/17
```

### The exits

| Exit | It means | Its line |
| --- | --- | --- |
| `0` | The result is a run of the project: read, stored unread, or there already | The lines above, on the output |
| `1` | The command could not finish: nothing was refused, and trying again may work | `could not submit: ...`, on the error output |
| `2` | Someone refused: the platform, its token service, a person who denied the sign-in, or the command line | `refused: ...`, on the error output |

The lines of exit `1`:

| Line | When |
| --- | --- |
| `could not submit: the platform did not answer at <url>` | Three attempts met no answer: no connection, or no reply in time, which is 2 minutes for the upload and 30 seconds for every other request |
| `could not submit: the platform answered <status>` | Three attempts met a 408, a 429 or a 5xx, or one met a 4xx that is no problem the runner reads |
| `could not submit: the platform's answer could not be read` | The platform answered with success and a body the runner cannot read |
| `could not submit: the CI did not give a token: it answered <status>` | The CI's token request failed. When it did not answer, or its answer holds no token, the line says that in its place |
| `could not submit: <path> cannot be read` | The file is missing or is no regular file. The runner finds it before it asks the CI for a token, since a token is exchanged once |
| `could not submit: the command took longer than <timeout>` | `--timeout` ended the command. The time is written as quorum writes one: `42s`, `5m00s`, `0.3s` |
| `could not submit: interrupted` | The job cancelled the command, with an interrupt or a termination signal, or a person at a terminal did while it waited for them |
| `could not submit: the code expired before it was allowed` | At a terminal, the code's 10 minutes ended before a person allowed or denied it |

A refusal's line is the title of the platform's problem, so it names what to change: `refused: No trust binding of the project named accepts the CI token's claims.` means no binding of the project matches the job's repository, workflow and event, `refused: The audience is not this platform's address.` that `--url` names another address than the platform's public one, and `refused: acme-payments is archived: it takes no new result.` that the project is archived. A job with no token to give, and no person to ask (no terminal, or `CI` set), ends with `refused: no CI token here: run it in a GitHub Actions job whose permissions hold id-token: write, or on a terminal to sign in as yourself`, and one whose `ACTIONS_ID_TOKEN_REQUEST_URL` is neither `https` nor `http` on this machine's loopback with `refused: ACTIONS_ID_TOKEN_REQUEST_URL must be https, or http on this machine's loopback`, before any request is made. The platform's title is shown as it is, up to 300 characters, and ends in `…` when it is longer. The command line's own mistakes, an address that is not an origin, a missing flag or a second file, are refused the same way, with the usage under them.

### Attempts

A connection that fails, a 408, a 429 and a 5xx are attempted again, three attempts in all. The runner waits as long as the platform's `Retry-After` says, up to 60 seconds, and else 5 seconds, then 10. Each attempt of the exchange asks the CI for a token of its own, since the platform takes each only once; an upload that is attempted again keeps its submit token, and the same bytes are the same run, so an attempt that got through and lost its answer makes no second run. Any other refusal, a 4xx, is final and is not attempted again.

## Next

[Roles and members](./30-roles-and-members.md)
