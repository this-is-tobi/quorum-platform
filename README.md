# Quorum platform :bar_chart:

**Quorum platform** is the server that reads the results of [quorum](https://github.com/this-is-tobi/quorum), the code-review CLI: run quorum anywhere, upload its result in the browser, then read its findings, follow them from one run to the next and triage them, signed in through your OpenID Connect provider or, on one machine, with a one-time code.

It is one Go binary with its web app inside, over PostgreSQL. quorum needs nothing of it: the platform reads quorum's result files, and never the other way round.

## Try it

[Try it on one machine](./docs/10-getting-started/10-try-it-on-one-machine.md) runs the platform on your machine with Docker Compose and nothing else: PostgreSQL, the platform's image and a migration that runs once. The platform listens on your loopback alone, and signs you in with a one-time code it prints on its console, standard error, beside its log's records and never as one of them.

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
make compose-up      # three random passwords in compose/secrets, then the image, the database, the migration and the platform
```

Open <http://localhost:8080> once the console prints `sign in at http://localhost:8080/sign-in/local with the code ...`, and type the code. `make compose-down` stops it and keeps the database, its passwords and the image; the page says how to remove them. The same page runs the platform from its binary instead, here with the throwaway database the tests use, which needs Docker too:

```bash
mise trust && mise install                 # the Go and Bun versions it builds with
mise exec -- make build                    # the web app, then bin/quorum-platform with it inside
./bin/quorum-platform version              # quorum-platform dev, with no tag in reach; a release prints quorum-platform <version> (<commit>)
make test-db-up test-db-migrate            # a throwaway PostgreSQL on 127.0.0.1:55432 (it needs Docker), migrated
QUORUM_PLATFORM_DATABASE_URL='postgres://quorum_platform_app@127.0.0.1:55432/quorum_platform_e2e?sslmode=disable' \
QUORUM_PLATFORM_DATABASE_PASSWORD_FILE=.tools/test-db.password \
  ./bin/quorum-platform serve              # open http://localhost:8080; the code to sign in with is on the console
```

`make help` lists every target, and `make ci` runs the checks the pipeline runs for the Go code. The web app's are `make web-lint web-test`, and `make e2e-web` runs its browser suite in Chromium, Firefox and WebKit, which `make web-browsers` installs once.

## Documentation

**Website:** <https://this-is-tobi.com/quorum-platform/introduction>

**Table of Contents** *- md sources*:

*Start here*
- [Introduction](./docs/01-readme.md) *- What the platform is, four tracks into the pages, and what it is made of*

*Getting started*
- [Try it on one machine](./docs/10-getting-started/10-try-it-on-one-machine.md) *- Docker Compose, or the binary and a PostgreSQL of your own, and the one-time code the console prints to sign in, for this machine alone*
- [Deploy on Kubernetes](./docs/10-getting-started/20-deploy-on-kubernetes.md) *- The Keycloak client the platform signs people in through, the database, the chart and TLS to the pod*
- [Your first upload](./docs/10-getting-started/30-your-first-upload.md) *- Adding a project, uploading a quorum result, and what each answer means*

*Using it*
- [Projects](./docs/20-using/05-projects.md) *- The projects page, adding a project, a project's settings, and what archiving and restoring one keeps and refuses*
- [The queue and triage](./docs/20-using/10-the-queue-and-triage.md) *- The queue and its filter line, the finding's page, the two axes a person decides on and what each code means, when a judgement expires, two people deciding at once, and the evidence a decision keeps*
- [Dashboards and graphs](./docs/20-using/15-dashboards-and-graphs.md) *- The five tiles and the five graphs of a project's dashboard, what each counts and leaves out, and how every count opens the list it counts*
- [Runs and history](./docs/20-using/20-runs-and-history.md) *- How a verdict becomes a finding of the project, what makes two verdicts one finding, the history of a finding run by run, and why a run that does not see a finding resolves nothing*
- [Roles and members](./docs/20-using/30-roles-and-members.md) *- The three roles and what each holds, the first admin, the last admin, and how a role is given*
- [Configuration](./docs/20-using/40-configuration.md) *- Every setting, why secrets are files, what the platform refuses at start, and what it prints*
- [Themes and accessibility](./docs/20-using/45-themes-and-accessibility.md) *- The theme, the contrast and the density a person chooses, where they are kept, what the system chooses, and the sidebar on wide and narrow screens*

*Security*
- [The boundary](./docs/30-security/10-the-boundary.md) *- What was measured, what the platform bounds and what it does not, and what the admin page states of the deployment, line by line*
- [The threat model](./docs/30-security/20-threat-model.md) *- Each threat this version defends, what holds against it and the tests that hold it, and the threats it does not hold*
- [Sign-in and the policy](./docs/30-security/30-sign-in.md) *- How a person signs in through the identity provider, the session's cookie, the tokens kept on the server, their refresh and the lifetimes; and the content security policy the web app runs under*

*Reference*
- [The API](./docs/95-reference/10-api.md) *- The OpenAPI document, the permission of every route, and the problem every refusal is*
- [The data model](./docs/95-reference/20-data-model.md) *- The tables, the row-level security that holds every row to one organization, the two roles that connect, and the migrations*
- [The quorum releases it reads](./docs/95-reference/30-quorum-releases.md) *- The releases held, what is done with a version it does not hold, the checks a result passes, and how a release is vendored*
- [How the platform is built](./docs/95-reference/40-architecture.md) *- The binary, its two ports, the web app inside it and the packages*
- [Glossary](./docs/95-reference/50-glossary.md) *- The words the pages use in one particular way, and the acronyms they assume*
