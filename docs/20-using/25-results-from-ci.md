# Results from CI

A CI job can send quorum's result to the platform without a person's password or a secret stored in the CI: the job shows the token its CI gives it, the platform trades that token for one that uploads to one project, and `quorum-runner` does both and prints what the platform made of the result. This page is what a submission is, what a project trusts of a CI so that a job may submit, where to get the command, how to run it, and each line and exit it ends with.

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

A binding is read by `projects.write`, which only an admin holds, since who may submit decides what a project holds.

### The exchange

The job's CI gives it a token for an audience it names, and the runner names the platform's own address. The runner sends that token, and the project it submits to, to `POST /v1/token`, which takes RFC 8693's token exchange. The platform answers a **submit token** when:

- the token's issuer is one the platform trusts, its signature is that issuer's, and it was issued in the last 10 minutes;
- it has not been exchanged before: the platform keeps the identifier, the `jti`, of each token it exchanged, so that a token someone copied from a log is no use a second time;
- a binding of the project accepts its claims: the repository's id and its owner's, a listed event, the workflow.

A submit token lasts 10 minutes and uploads a result to that project, and to no other. The runner holds it in memory: no line of the command and no address of a request ever carries it, nor does the CI's token or the token that asked for it.

**What a binding takes back, it takes back at once.** Replacing a binding, which narrows what it trusts, ends every submit token it issued at that moment, and keeps their `jti`s, so that a CI token that was exchanged cannot be exchanged again. Deleting a binding forgets them: its tokens are deleted with it, and with them the identifiers of the CI tokens they came from. So a CI token that was exchanged under a deleted binding can be exchanged again only if an admin creates a binding that accepts it while the token still has minutes left of its 10, and nothing but that re-creation reopens it.

## Get it

`quorum-runner` is one static binary that links the Go standard library and nothing else, and a release of the platform attaches it, for `linux` and `darwin` on `amd64` and `arm64`, as `quorum-runner_<version>_<os>_<arch>.tar.gz`, with `checksums.txt`, which names the SHA-256 of each archive. An archive holds the binary, `LICENSE` and `NOTICE`. The build is static and its files carry the commit's time and not the build's, so two builds of a release are the same bytes.

A person the repository admits downloads from the release with the GitHub CLI, signed in as someone who can read it, which is the way to get the command while the repository is private:

```bash
gh release download v<version> --repo this-is-tobi/quorum-platform --pattern 'quorum-runner_*_linux_amd64.tar.gz' --pattern checksums.txt
sha256sum -c checksums.txt --ignore-missing
tar -xzf quorum-runner_*_linux_amd64.tar.gz quorum-runner
```

`<version>` is the release's number, `0.3.0` for the release `v0.3.0`. The sums come from the same release as the archives, so they catch a damaged download and not a swapped one; on macOS, `shasum -a 256 -c checksums.txt --ignore-missing` reads them too.

**The image and the attestations are published with a public repository.** From the first release after it is public, a release also publishes the image `ghcr.io/this-is-tobi/quorum-platform-runner`, for `linux/amd64` and `linux/arm64`, tagged with the version, its minor and major, and `latest`. Its entrypoint is the command and it holds the binary alone over the platform's own base, with no shell: `docker run --rm ghcr.io/this-is-tobi/quorum-platform-runner:<version> version` prints the version. The release's attestations are published with it: the build provenance and a signature of `checksums.txt`, which cover each archive, and the image's provenance, signature and SBOM. A private repository has none of them, since a signature writes the repository's name to a public log and GitHub's artifact attestations of a private repository are an Enterprise Cloud feature. A release made while it is private carries the archives and the checksums alone, and the next one made once it is public carries the rest.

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

Run it after the step that writes `result.json`. A job with no such permission has no token to give, and the runner says so and stops. The job's request token is sent to the address `ACTIONS_ID_TOKEN_REQUEST_URL` names, and the runner takes the same two addresses as it does for `--url`: `https`, or `http` on this machine's loopback, and it sends nothing to any other.

| Flag | What it is |
| --- | --- |
| `--url` | The platform's address: a scheme and a host, and no path, query, fragment or credentials. It is `https`, or `http` on this machine's loopback. The runner turns it into its origin, so `https://Platform.example.com/` and `https://platform.example.com:443` read as `https://platform.example.com`, which is the audience the platform compares, as text, with its own `QUORUM_PLATFORM_PUBLIC_URL` read in that form too, so that the address its settings card gives is the one to use |
| `--project` | The project's slug, as the projects page shows it |
| `--timeout` | How long the whole command may take, retries included: `5m` by default |
| the file | The one result file, a regular file. It is sent as it is, read from the disk as it goes, and never held whole in memory |

`quorum-runner version` prints the build's version, and `quorum-runner help` the usage. The runner follows no redirect, since a redirect could carry a token to another host. It gives the CI's token request and the exchange 30 seconds each, and the upload 2 minutes, which is the time the platform itself allows a result's body to arrive in, so that a request the platform would take is not cut short by the runner on a slow link. `--timeout` bounds the whole.

### The step summary

When the job names a file in `GITHUB_STEP_SUMMARY`, the runner adds a line to it once the result is a run of the project: `submitted to the platform as run #17: https://platform.example.com/projects/acme-payments/runs/17`. A summary that cannot be written is a warning on the error output and changes neither the exit nor the run.

## What it prints

A line of the platform's, a project's name, a refusal's title or a result's note, is text from outside, and the runner prints it as quorum prints a line: each hidden or control character is shown as `<U+XXXX>`, so that a name cannot rewrite the log around it, and a line that would begin a workflow command of GitHub Actions is broken before it does. Its rules are quorum's, and a test holds them to the vectors of each quorum release the platform reads.

**A result that was read** says what the platform made of each profile and the run's address:

```text
submitted run #17 of acme/payments: range 1f3a9c2...7b2e4d0, quorum 0.19.0, a full result
  security: 2 kept (1 new, 1 seen before) · code-review: 1 kept (new) · no gap
  https://platform.example.com/projects/acme-payments/runs/17
```

The first line names the run's source as the web app does, and its view, `a full result` or `a public view`. A profile reads `nothing kept`, `(new)` when each kept finding is new, `(seen before)` when each was found before, and counts both otherwise. The gaps of the run read `no gap`, `1 gap` or `3 gaps`.

**A result stored unread**, from a release of quorum the platform does not hold yet, says so, with the platform's note when it has one, and the address:

```text
stored run #17 of acme/payments, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.19.0. It is read once the platform is updated.
  https://platform.example.com/projects/acme-payments/runs/17
```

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
| `2` | Someone refused: the platform, its token service, or the command line | `refused: ...`, on the error output |

The lines of exit `1`:

| Line | When |
| --- | --- |
| `could not submit: the platform did not answer at <url>` | Three attempts met no answer: no connection, or no reply in time, which is 2 minutes for the upload and 30 seconds for every other request |
| `could not submit: the platform answered <status>` | Three attempts met a 408, a 429 or a 5xx, or one met a 4xx that is no problem the runner reads |
| `could not submit: the platform's answer could not be read` | The platform answered with success and a body the runner cannot read |
| `could not submit: the CI did not give a token: it answered <status>` | The CI's token request failed. When it did not answer, or its answer holds no token, the line says that in its place |
| `could not submit: <path> cannot be read` | The file is missing or is no regular file. The runner finds it before it asks the CI for a token, since a token is exchanged once |
| `could not submit: the command took longer than <timeout>` | `--timeout` ended the command. The time is written as quorum writes one: `42s`, `5m00s`, `0.3s` |
| `could not submit: interrupted` | The job cancelled the command, with an interrupt or a termination signal |

A refusal's line is the title of the platform's problem, so it names what to change: `refused: No trust binding of the project named accepts the CI token's claims.` means no binding of the project matches the job's repository, workflow and event, `refused: The audience is not this platform's address.` that `--url` names another address than the platform's public one, and `refused: acme-payments is archived: it takes no new result.` that the project is archived. A job with no token to give ends with `refused: no CI token here: run it in a GitHub Actions job whose permissions hold id-token: write`, and one whose `ACTIONS_ID_TOKEN_REQUEST_URL` is neither `https` nor `http` on this machine's loopback with `refused: ACTIONS_ID_TOKEN_REQUEST_URL must be https, or http on this machine's loopback`, before any request is made. The platform's title is shown as it is, up to 300 characters, and ends in `…` when it is longer. The command line's own mistakes, an address that is not an origin, a missing flag or a second file, are refused the same way, with the usage under them.

### Attempts

A connection that fails, a 408, a 429 and a 5xx are attempted again, three attempts in all. The runner waits as long as the platform's `Retry-After` says, up to 60 seconds, and else 5 seconds, then 10. Each attempt of the exchange asks the CI for a token of its own, since the platform takes each only once; an upload that is attempted again keeps its submit token, and the same bytes are the same run, so an attempt that got through and lost its answer makes no second run. Any other refusal, a 4xx, is final and is not attempted again.

## Next

[Roles and members](./30-roles-and-members.md)
