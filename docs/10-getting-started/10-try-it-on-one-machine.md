# Try it on one machine

With no identity provider set, the platform is made for one person on one machine: it listens on the loopback, and signs in with a code it prints on its console. This page runs it that way, from the binary and a PostgreSQL of your own. A Compose file that runs both arrives with the deployment's pages, and [Deploy on Kubernetes](./20-deploy-on-kubernetes.md) is the way for a team.

## What you need

- **To build it,** Go and Bun, at the versions `mise.toml` pins: `mise trust && mise install` fetches them.
- **A PostgreSQL 16 or later,** that you can reach on this machine: one you already run, or a throwaway one in Docker, as below.

## Build

```bash
git clone https://github.com/this-is-tobi/quorum-platform.git && cd quorum-platform
mise trust && mise install
mise exec -- make build          # the web app, then bin/quorum-platform with it inside
./bin/quorum-platform version    # quorum-platform dev
```

## A database of your own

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
create database quorum_platform owner quorum_platform;
```

The platform never reads a password from its environment: each is a file, which only you can read.

```bash
umask 077
printf '%s' '<the owner password>' > owner.password
printf '%s' '<the app password>' > app.password
```

## Migrate, then serve

`migrate` builds the schema as the owner, once, and writes the organization:

```bash
QUORUM_PLATFORM_DATABASE_URL='postgres://quorum_platform@127.0.0.1:5432/quorum_platform?sslmode=disable' \
QUORUM_PLATFORM_DATABASE_PASSWORD_FILE=./owner.password \
  ./bin/quorum-platform migrate
```

```text
migrated the database from 0 to 5; organization default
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

The sign-in page that asks for the code arrives with the web app's views. Until then the two requests it makes sign you in from a terminal, the second to see who you are:

```bash
curl -si -c cookies.txt http://localhost:8080/auth/local -H 'X-Quorum-Platform: 1' \
  -H 'Content-Type: application/json' -d '{"code":"ABCD-EFGH-JKMN"}'
curl -s -b cookies.txt http://localhost:8080/v1/me
```

The first answers 204 and sets the session's cookie. A code that signs no one in, wrong, used, expired or dead, is 401 `auth.code-invalid`, whichever it was; a new code asked for within a minute of the last is 429 `auth.code-too-soon`. The second answers who you are: the local admin, whose issuer is `local`, whose subject is `admin`, and who holds the `admin` role, as the one admin the organization keeps.

```json
{"name":"Local admin","issuerHost":"","subject":"admin","mode":"local","role":"admin","permissions":["projects.read","runs.read","findings.read","runs.upload","decisions.write","projects.write","members.read","members.write","settings.read"]}
```

## What is different here

- **Only this machine reaches it.** With no issuer, the platform refuses to start on an address that is not the loopback, and answers requests that name `localhost`, `127.0.0.1` or `[::1]` alone: any other name is refused, so a page on the web cannot reach it through a name it points at your machine. In a container whose port is published on the host's loopback alone, `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK=true` says so, and [the configuration](../20-using/40-configuration.md#the-sign-in-a-setting-chooses) has the refusal.
- **The session's cookie is `qp-session`,** with no `__Host-` prefix and no `Secure`, since browsers differ on both on `http://localhost` and the platform cannot see a browser refuse one. It is `HttpOnly` and `SameSite=Strict` all the same, and set on a loopback origin alone. [Sign-in and the policy](../30-security/30-sign-in.md#the-one-machine-sign-in) says the rest.
- **The local admin is always an admin.** The role is given at every sign-in, whatever admins the database holds, so a database an identity provider was used with first does not lock you out; the admins of that provider are listed, and no one can sign in as them here. In the other direction, the local admin you were becomes an admin row no one can sign in as, which neither stops the first admin an issuer names nor stands in for an issuer's last admin: [a database that changes mode](../20-using/30-roles-and-members.md#a-database-that-changes-mode) says it.
- **Sessions last as in the other mode:** an hour idle and twelve at most, which `QUORUM_PLATFORM_SESSION_IDLE` and `QUORUM_PLATFORM_SESSION_MAX` change. They live in the database, so a restart does not end them; it prints a new code.

## Next

[Deploy on Kubernetes](./20-deploy-on-kubernetes.md)
