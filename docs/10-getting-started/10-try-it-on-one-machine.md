# Try it on one machine

With no identity provider set, the platform is made for one person on one machine: it listens on the loopback, and signs in with a code it prints on its console. The shortest way to it is Docker Compose, which starts PostgreSQL and the platform together, and ten minutes are enough to go from a clone to a result read on a dashboard. [Deploy on Kubernetes](./20-deploy-on-kubernetes.md) is the way for a team.

## The ten minutes

1. **Clone and start it.** `git clone`, then `make compose-up`, which makes the passwords with `compose/make-secrets.sh` and runs `docker compose up --build`. [With Docker Compose](#with-docker-compose) says what each step does, and the first build takes a few minutes.
2. **Sign in.** When the console prints `sign in at http://localhost:8080/sign-in/local with the code ...`, open <http://localhost:8080> and type the code. [The code](#the-code) says the rest.
3. **Add a repository.** The first page, `Welcome to quorum-platform`, asks for a repository and fills the name and the slug from it. [The first run](./30-your-first-upload.md#the-first-run) says what it holds.
4. **Upload a result.** Run quorum with `-f json` and drop its file on `Upload`: [the upload page](./30-your-first-upload.md#the-upload-page) says what each answer is.
5. **Read the dashboard.** The project's dashboard shows what the panel kept and what nobody has judged, and each count opens the list it counts: [the dashboard](./30-your-first-upload.md#the-dashboard) is drawn there.

The rest of this page runs the platform from the binary and a PostgreSQL of your own, and says what is different on one machine.

## With Docker Compose

You need Docker with Compose, and `make`. Nothing else: the image builds the web app and the binary itself, so no Go or Bun is needed on your machine. The first build takes a few minutes.

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
make compose-up
```

`make compose-up` does five things, in this order, and stops at the first that fails:

1. It makes three random passwords in `compose/secrets/`, the database superuser's, the owner's and the app's, each one only when its file is missing. The directory is yours alone, and the files in it are readable: Compose mounts each file as it is, and the containers' users are not you, so on Linux a file only you could read would be closed to them. What keeps everyone else on your machine out is the directory, which must stay closed: a `compose/secrets/` that its group or others can reach is refused, with the `chmod 700` that closes it. It never prints a password, and it never replaces a file that is there: a new password beside the volume that holds the old would be a database that refuses the platform. A file it keeps that others cannot read is kept as it is, with a warning on standard error that names the file, its mode and the `chmod 644` that opens it: Docker Desktop reads such a file, and on Linux the containers cannot.
2. It builds the platform's image from this directory.
3. It starts PostgreSQL, whose first start makes the two roles, the owner `quorum_platform`, which is no superuser and bypasses no row-level security, and `quorum_platform_app`, the role the platform serves as, and their UTF8 database. On Linux, the script that makes them, `compose/initdb/10-app-role.sh`, is mounted read-only into the database's container, whose user is not you, so a clone made under a `umask` that closes files to others, such as `077`, stops this first start: `chmod -R o+rX compose/initdb` opens it.
4. It migrates the database once, as the owner, and the migration ends.
5. It serves the platform on `http://localhost:8080`, which your machine's loopback alone reaches.

It runs in the foreground, until `make compose-down` in another terminal ends it. Each line it prints begins with the name of the container that wrote it. The migration says `migrated the database from 0 to 19; organization default` (and, on every later start, `the database is already at 19; organization default`). The first time, PostgreSQL logs one `ERROR` about the relation `goose_db_version`, which does not exist: the migration looks for its own bookkeeping table before it makes it, and nothing is wrong. The platform then logs what it chose, one record for each, and last, on its console and never as one of those records, the line that signs you in:

```text
platform-1  | sign in at http://localhost:8080/sign-in/local with the code ABCD-EFGH-JKMN (valid 10 minutes, once)
```

Open that address and type the code: the page `Sign in on this machine` asks for it as `One-time code`. The case, the dashes and the spaces do not matter, [the code](#the-code) says the rest. With the code spent, you are the local admin, and you land on the first run, where [your first upload](./30-your-first-upload.md) begins. The sidebar's `Platform` page, at `/settings/platform`, says what the platform chose, and two of its lines are what Compose makes of this machine:

```text
transport: plaintext on this machine's loopback
database: PostgreSQL 18.7, row-level security forced on 25 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS not used
```

The database line says `TLS not used` because Compose sets `PGSSLMODE=disable`: the platform reaches PostgreSQL on a private network of the project's, which no port of your machine reaches, so there is nothing for TLS to cross. The version and the number of tables are what the database holds, and may differ.

To run it detached, make the passwords and start the project in the background; the console's line is then in the platform's log:

```bash
make compose-secrets
docker compose up --build --detach
docker compose logs platform
```

[Your first upload](./30-your-first-upload.md) adds a repository and uploads a result of quorum.

CI runs this same path on a Linux runner for every change to the code: `make compose-check`, which signs the local admin in, adds a project and submits a result from a terminal.

### Stop it

```bash
make compose-down
```

`make compose-down` removes the containers and the network, and keeps three things: the database's volume, `quorum-platform_db-data`, which holds your projects, `compose/secrets/`, and the image `quorum-platform:compose` that `make compose-up` built. The volume and the passwords go together, since the passwords were given to the volume when it was made: a new password beside the old volume is a database that refuses the platform. `make compose-up` starts again where you left off: it migrates nothing, and prints a new code. To start from nothing, remove all three:

```bash
docker compose down --volumes
rm -r compose/secrets
docker image rm quorum-platform:compose
```

### What Compose runs

- **Three services, in a project named `quorum-platform`,** so that `make compose-down` removes this project's containers and no other project's. `db` is PostgreSQL 18, from an image pinned by its digest. `migrate` runs the platform's `migrate` once, after `db` answers. `platform` runs `serve`, after `migrate` ends well.
- **The platform's port is published on `127.0.0.1:8080` alone.** Inside its container the platform listens on every address, which it refuses without an identity provider unless it is told that the port is published on the host's loopback alone: `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true` says so, and [the configuration](../20-using/40-configuration.md#the-sign-in-a-setting-chooses) has the refusal. The database and the migration publish no port.
- **No container is more than it needs to be.** Each runs as a user that is not root, on a read-only root file system, with every capability dropped and no way to gain one. PostgreSQL is given two places to write besides its volume, `/tmp` and its sockets' directory, and nothing else.
- **No secret is in an environment.** The three passwords are files under `/run/secrets`, and a setting that ends in `_FILE` names each. The superuser's password is read by the PostgreSQL image alone: the platform never connects as the superuser, which only makes the roles and the database.
- **The build never sees the passwords:** `compose/secrets/` is in `.dockerignore` as it is in `.gitignore`.
- **The page is served under the enforced policy.** Compose sets no `QUORUM_PLATFORM_CSP_REPORT_ONLY`, and the binary run by hand sets none either, so the default holds: [the policy](../30-security/30-sign-in.md#the-policy) says what it holds the app to.

[The boundary](../30-security/10-the-boundary.md) says what each line of the platform page promises. What the one-machine mode bounds is [below](#what-is-different-here): one person, on this machine, with no identity provider to answer for them.

## From the binary

The same platform, without Docker for the platform itself: you build it, and you bring a PostgreSQL.

### What you need

- **To build it,** Go and Bun, at the versions `mise.toml` pins: `mise trust && mise install` fetches them.
- **A PostgreSQL 16 or later,** that you can reach on this machine: one you already run, or a throwaway one in Docker, as below.

### Build

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
mise trust && mise install
mise exec -- make build          # the web app, then bin/quorum-platform with it inside
./bin/quorum-platform version    # quorum-platform dev, with no tag in reach
```

`make build` stamps the build with `git describe --tags --dirty`, so a clone with no tag in reach prints `quorum-platform dev`, and one with a tag prints its name. A release's image prints the version and the commit it was built from, as `quorum-platform <version> (<commit>)`.

### A database of your own

The platform keeps its data in a database that two roles reach. The owner migrates it, and owns every table; the app's role only reads and writes through the grants the migration gives it, and row-level security binds it, so it can never read another organization's rows. [The data model](../95-reference/20-data-model.md#the-two-roles) says why.

Use a PostgreSQL you already run, or start a throwaway one in Docker, on the loopback alone:

```bash
docker run -d --name quorum-platform-db -p 127.0.0.1:5432:5432 -e POSTGRES_PASSWORD='<the superuser password>' postgres:18-alpine
docker exec -it quorum-platform-db psql -U postgres    # a prompt as its superuser, once it has started
```

As the database's superuser, make both roles and the database:

```sql
create role quorum_platform login nosuperuser nobypassrls password '<the owner password>';
create role quorum_platform_app login nosuperuser nobypassrls password '<the app password>';
create database quorum_platform owner quorum_platform template template0 encoding 'UTF8';
```

The database is made UTF8 from `template0`, since the history's text digests rest on the encoding, as [the deploy page](./20-deploy-on-kubernetes.md#the-database)'s statement and Compose's script make it.

The platform never reads a password from its environment: each is a file, which only you can read.

```bash
umask 077
printf '%s' '<the owner password>' > owner.password
printf '%s' '<the app password>' > app.password
```

### Migrate, then serve

`migrate` builds the schema as the owner, once, and writes the organization:

```bash
QUORUM_PLATFORM_DATABASE_URL='postgres://quorum_platform@127.0.0.1:5432/quorum_platform?sslmode=disable' \
QUORUM_PLATFORM_DATABASE_PASSWORD_FILE=./owner.password \
  ./bin/quorum-platform migrate
```

```text
migrated the database from 0 to 19; organization default
```

`serve` connects as the app's role, and needs nothing else:

```bash
QUORUM_PLATFORM_DATABASE_URL='postgres://quorum_platform_app@127.0.0.1:5432/quorum_platform?sslmode=disable' \
QUORUM_PLATFORM_DATABASE_PASSWORD_FILE=./app.password \
  ./bin/quorum-platform serve
```

It listens on `127.0.0.1:8080`, with its probes on `127.0.0.1:9090`, and says what it chose, one record each. The line that matters here says how you sign in:

```text
a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix
```

## The code

Last at start, the platform prints one line on its console, standard error, beside the log's records and never as one of them:

```text
sign in at http://localhost:8080/sign-in/local with the code ABCD-EFGH-JKMN (valid 10 minutes, once)
```

- **It is shown on the console, never as a log record.** The code goes to standard error, where the log's records go too, but never through the logger, whose records are kept and shipped. A supervisor that keeps standard error, as `docker logs` or the journal does, keeps the code's line as well, and whoever reads it there can use the code until it is used or expires. The database keeps its SHA-256 and nothing else.
- **It is used once.** A code signs the local admin in, and then it is spent. It is good for 10 minutes, and five wrong tries kill every code still live.
- **Another is one request away.** The sign-in page's `Print a new code` asks for one, at most once a minute, and prints it on the console. The codes already printed stay good until they are used, end or die of their tries.
- **How you type it does not matter.** The case, the dashes and the spaces are ignored, and, as Crockford's base32 has it, an `O` is read as a zero and an `I` or an `L` as a one: the alphabet has no `I`, `L`, `O` or `U` to mistake.

The sign-in page asks for the code, as the first part of this page shows. The two requests it makes sign you in from a terminal as well, the second to see who you are:

```bash
curl -si -c cookies.txt http://localhost:8080/auth/local -H 'X-Quorum-Platform: 1' \
  -H 'Content-Type: application/json' -d '{"code":"ABCD-EFGH-JKMN"}'
curl -s -b cookies.txt http://localhost:8080/v1/me
```

The first answers 204 and sets the session's cookie. A code that signs no one in, wrong, used, expired or dead, is 401 `auth.code-invalid`, whichever it was; a new code asked for within a minute of the last is 429 `auth.code-too-soon`. The second answers who you are: the local admin, whose issuer is `local`, whose subject is `admin`, and who holds the `admin` role, as the one admin the organization keeps.

```json
{"name":"Local admin","issuerHost":"","subject":"admin","mode":"local","role":"admin","permissions":["projects.read","runs.read","findings.read","runs.upload","decisions.write","projects.write","projects.manage","members.read","members.write","settings.read","settings.write","audit.read"],"noAdmin":false}
```

## Submit from a terminal

On one machine no CI sends the result: you do, from your own prompt, and the platform needs no identity provider for it. `quorum-runner` run at a terminal, with no CI token, signs you in to a project and uploads as you. `make build` writes it as `bin/quorum-runner` beside the platform's binary (`make compose-up` builds the image alone), and [Get it](../20-using/25-results-from-ci.md#get-it) says where a release holds it:

```bash
bin/quorum-runner submit --url http://localhost:8080 --project acme-payments result.json
```

```text
to submit as yourself, open http://localhost:8080/projects/acme-payments/device and enter WDJB-MJHT
waiting for you to allow it there (the code expires in 10 minutes)
```

Open that address in the browser you signed in with, [with the console's code](#the-code), type the code and press `Continue`. The page says what the terminal asks, to submit results to the project as you for 10 minutes, and how long ago it began, and it asks again with `Allow` and `Deny`, neither of them the default, so that pressing Enter allows nothing. Allow it only if you started it yourself, on your own machine. The terminal asks every 5 seconds, and longer if the platform asks it to slow down, so it ends a few seconds after `Allow` with the run's lines and exit `0`. The run is an upload by the local admin, as one dropped on `Upload` is. [Results from CI](../20-using/25-results-from-ci.md#from-a-terminal) says each line and exit, and [the device sign-in](../30-security/30-sign-in.md#the-device-sign-in) what the platform checks.

The code the terminal shows is not the console's: it is for that one sign-in and lives 10 minutes. Your fifth wrong code in 10 minutes is the last the platform reads, until the oldest of the five is 10 minutes old. Where the variable `CI` is set the runner never waits for a code, since a job has no one to type it: it ends `refused: no CI token here: ...` at once.

## What is different here

- **Only this machine reaches it.** With no issuer, the platform refuses to start on an address that is not the loopback, and answers requests that name `localhost`, `127.0.0.1` or `[::1]` alone: any other name is refused, so a page on the web cannot reach it through a name it points at your machine. In a container whose port is published on the host's loopback alone, `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true` says so, and [the configuration](../20-using/40-configuration.md#the-sign-in-a-setting-chooses) has the refusal.
- **The session's cookie is `qp-session`,** with no `__Host-` prefix and no `Secure`, since browsers differ on both on `http://localhost` and the platform cannot see a browser refuse one. It is `HttpOnly` and `SameSite=Strict` all the same, and set on a loopback origin alone. [Sign-in and the policy](../30-security/30-sign-in.md#the-one-machine-sign-in) says the rest.
- **The local admin is always an admin.** The role is given at every sign-in, whatever admins the database holds, so a database an identity provider was used with first does not lock you out; the admins of that provider are listed, and no one can sign in as them here. In the other direction, the local admin you were becomes an admin row no one can sign in as, which neither stops the first admin an issuer names nor stands in for an issuer's last admin: [a database that changes mode](../20-using/30-roles-and-members.md#a-database-that-changes-mode) says it.
- **Sessions last as in the other mode:** an hour idle and twelve at most, which `QUORUM_PLATFORM_SESSION_IDLE` and `QUORUM_PLATFORM_SESSION_MAX` change. They live in the database, so a restart does not end them; it prints a new code.

## Next

[Your first upload](./30-your-first-upload.md)
