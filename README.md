# Quorum platform :bar_chart:

**Quorum platform** is the server that reads the results of [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI: run quorum anywhere, upload its result in the browser, then read its findings, follow them from one run to the next and triage them, signed in through your OpenID Connect provider or, on one machine, with a one-time code.

It is one Go binary with its web app inside, over PostgreSQL. quorum needs nothing of it: the platform reads quorum's result files, and never the other way round.

## Try it

The page that runs the platform on one machine arrives with the platform. For now this repository holds what everything else is built on, the build, the checks, the release and the docs conventions, and a binary that says what it was built from:

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
mise trust && mise install                 # the Go and Bun versions it builds with
mise exec -- make build                    # bin/quorum-platform
./bin/quorum-platform version              # quorum-platform dev
```

`make help` lists every target, and `make ci` runs the checks the pipeline runs.

## Documentation

**Website:** <https://this-is-tobi.com/quorum-platform/introduction>

**Table of Contents** *- md sources*:

*Start here*
- [Introduction](./docs/01-readme.md) *- What the platform is, and what it does with a result*
