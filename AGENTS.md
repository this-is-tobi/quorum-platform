# AGENTS.md

Guidance for AI coding agents (and anyone using one) working in this repository: quorum-platform, the server that reads the results of [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI. One Go binary serves an OpenAPI-described API, a sign-in that keeps every token server-side and the Vue app it embeds, over PostgreSQL with row-level security on every row. Read `docs/30-security/10-the-boundary.md` before touching anything that signs a person in, stores a result or decides who may see one: it says what the platform bounds and what it does not, and the threat model beside it (`docs/30-security/20-threat-model.md`) names the test that holds each bound. A commit that changes what the platform bounds changes both pages in the same commit.

## Priority order

1. Security fixes and bug fixes before any new feature.
2. Investigate the cost, benefit and implications of a new feature, and say so, before writing code for it. An exploratory question gets a recommendation and the main tradeoff, not an implementation, until agreed.
3. Prefer refactoring or improving an existing feature over adding a new one, unless the new feature is critical for user needs or security.
4. Keep it simple. A dependency is battle-tested and its licence checked (never AGPL) before it is added; what the standard library does, the standard library does.
5. Everything battle-tested: run the tests, run `make check` before a push, don't report something as working without having run it.

## The contracts rule

The CLI needs nothing of the platform, and the platform never imports quorum's code, runs quorum or fetches a contract while it is running. What it reads of quorum is files: each release's JSON Schemas, vendored by release with their digests, embedded in the binary and checked by a test. A new minor or major release of quorum is read once its files are vendored, never before. A later patch of a release held is read with that release's files: a patch of quorum changes neither the schemas of a result nor the checks its code makes.

## Working here while the project is pre-1.0

Breaking changes are welcome when they buy security, performance or room for what comes next: no compatibility shims, no deprecation cycles. Take the cleaner shape outright. This note stops applying the moment the project has real external users; don't assume it still holds without checking.

## Git workflow

- Never mention AI, an agent, or a specific AI tool in a commit message or PR description.
- Conventional Commits, enforced in CI (`lint-commits`). Subject and body lines at most 100 characters, and no body line that starts with one word and a colon: commitlint reads it as a footer.
- Commit locally as normal; small, focused commits are expected. Never `git push`, open a PR, or suggest either without an explicit go-ahead, even once a remote exists.
- Changes to CI/CD (`.github/workflows/*`, the release-please config) get an explicit review before even a local commit. This repo's CI/CD is what would ship a compromised release: treat it with the same care as the product, not as ordinary tooling.
- Before any command that could discard uncommitted work (`git checkout`, `restore`, `reset`, `clean`), run `git status` first.

## Code style

- No comments explaining *what* code does: names should already say that. When the *why* is genuinely non-obvious (a hidden constraint, a bug a naive reading would reintroduce, a tradeoff a future reader would otherwise redo from scratch), write it, at whatever length that takes. Read a few comments near what you're touching before adding your own, and match their depth.
- Errors carry a dotted code (`request.wrong-host`, `upload.too-large`) and are addressed to whoever can act on the message, not a generic wrapped `error`.
- No secret in an environment variable, a log, a response, an error, a status or a metric label. A secret is a file, named by a variable that ends in `_FILE`.
- Match existing patterns before introducing a new one. If two approaches already coexist in the codebase, ask which is preferred rather than adding a third.

## Before implementing

- Read the relevant existing code first. Design rationale lives in the comments, not in the diff that produced them.
- `.local/` holds working notes and decision records and is untracked. Never cite one from a shipped code comment or doc: it won't exist for whoever reads that comment later.
- Examples, fixtures and docs use `example.com` hosts and `https://github.com/example/project`, never a real host, address or key.

## Verifying changes

- `make check` is what runs before a push: CI's tests and linters over the code, in one command. It runs each check's own make target, side by side where they share nothing (then the browser suite and Compose, then the timing tests alone), prints one line a check and the output of those that fail alone, and keeps every log of a run in a directory of its own under `.tools/check/`, which its last line names (the ten runs before it are kept too). `make check CHECKS="web-lint web-test"` runs some by name. A leftover `.only` is refused, as CI refuses it. `make check` lints and tests the web app with `CI` set, and the browser suite's parts refuse one by themselves, so `make e2e-web-parts` does by hand too, while `make web-test` and `make e2e-web` by hand accept one, and in the file that holds it the unit tests' runner then runs only what is marked, saying nothing of the rest. It needs Docker, Helm, `gh` with the network and the browsers (`make web-browsers`), and it refuses to start while the test database already runs, which it would remove. Left to CI: the image builds, the kind test (`make e2e-kind`), the scans, and the checks of commit messages, workflows and the chart's README and schema; a change of the chart's values also needs `make chart-docs`. Run it through the toolchain `mise.toml` pins (`mise exec -- make check`). Capture its exit code directly (`make check > log 2>&1; echo $?`), never infer success from a pipe or a partial log tail.
- `make ci` is four of the Go code's checks alone: format, vet, lint (as the host and as linux) and the race-mode suite, side by side. The timing tests and the sqlc check are Go's too, and are left to `make check`.
- `make web-lint web-test` check the web app, and `make e2e-web` runs its browser suite in Chromium, Firefox and WebKit against `bin/quorum-platform`: a change to `web/` or to what the shell is served under (`internal/web`) runs them. The unit tests run on Bun's own runner, which provides `vitest` itself: `bun run test <files>` in `web/` runs some of them, and `bun test` alone would share one global between files. `make generate` also writes the app's types from `api/openapi.json`, and `make generate-check` fails when either file is stale.
- The tests that touch the database need PostgreSQL, and `make test` starts a throwaway one from `compose.test.yaml` (it needs Docker) and removes it when the tests end; `make test-db-up` and `make test-db-down` do the same by hand. With `QUORUM_PLATFORM_TEST_DATABASE_URL` set to a superuser's URL, `make test` uses that server instead. A test that needs a database and finds none fails, never skips.
- `make test-perf` runs the timing and size tests (build tag `!race`), which `make test` never builds: the race detector would slow what is timed, and only slows the rest. CI runs it in a job of its own.
- `make exports-check` has quorum itself read the cases the platform writes for `quorum bench`: it fetches the newest quorum release the platform holds the contracts of, with `gh`, and runs it once its attestation verifies. The test it runs is skipped by `make test`. A change to `internal/exports/bench.go` or `suite.go` runs it, and CI does for every change to the code.
- CI runs on pull requests, and the `Cache` workflow saves on main what CI's Go jobs compile (`make go-cache`, which runs nothing), one snapshot per `go.sum`, Go release and runner image, so their runs start from it instead of from nothing.
- `make generate` writes the typed queries sqlc makes from `internal/store/queries` and the migrations into `internal/store/db`, and `make generate-check` fails when that directory is stale: its sqlc half is `make sqlc-check`, which CI's test job runs before the suite. Never edit it by hand.
- A page of the docs is held by the tests in `internal/repo`: a link that resolves, a place in the README's table of contents, a `## Next`, and no hidden character. Every `QUORUM_PLATFORM_*` a page names is one `internal/config` reads, and the configuration page's table lists every one it reads (`config.Variables()` is the list, which a test holds to what `Load` asks for). The number of migrations a page quotes is the number there are, and every test the threat model cites is in the tree. No file the repository tracks hides a character.
