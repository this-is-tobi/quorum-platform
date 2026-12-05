# What quorum-platform actually bounds

A deployment is a set of choices, and a platform that says what it holds without saying what was chosen asks to be believed. The admin page, `GET /v1/admin/choices` and the start log say the same thing in the same words, each line written once, so that what an admin reads is what the log kept the day the platform started. This page is what each line says of the deployment, what it promises and what it does not.

The page is an admin's alone: its route needs `settings.read`, which only the admin role holds ([roles and members](../20-using/30-roles-and-members.md)), and it answers no secret: no database address or password, no client secret, no session key and no provider key. A person of another role who opens it is told `The admin page did not load: Your role, triager, cannot open the admin page: an admin can. Reload to try again.`

Each line is a name, a colon and what it says. A line the deployment has nothing for is left out: the database's, with no database, and the first admin's, when the variable is not set.

## The lines

### Sign-in

```text
sign-in: the identity provider at keycloak.example.com, a confidential client with PKCE S256; sessions end after 1h idle and 12h at most
```

People sign in through the identity provider, named by its host, which is all the platform can know of the product. The platform is a confidential client, its authorization code is bound with PKCE `S256`, and a session ends after the idle time or the longest it may last, whichever comes first. Where the tokens are kept and how they are renewed is on [the sign-in page](./30-sign-in.md).

On one machine, the line says what is different there:

```text
sign-in: a one-time code printed on the console, for this machine alone; the session cookie of this machine has no __Host- prefix
```

No one can sign in from another machine, and the session's cookie is the one every browser keeps on a loopback `http` address, without the `__Host-` prefix.

### Transport

```text
transport: TLS to the pod, certificate for platform.example.com, expires 2027-03-01
```

There are three lines, and each is said. With a certificate and its key set, the app's port serves TLS and the line names the certificate it serves now, which a rotation in place changes. With no pair and an address that is not the loopback, `TLS ends in front of the platform: the hop to the pod is plaintext`: a state the platform allows, because a gateway in front of it may end TLS, and says, because the hop between the two is then in the clear. On a loopback listener, or with `QUORUM_PLATFORM_LOCAL_PUBLISHED_ON_LOOPBACK`, `plaintext on this machine's loopback`. The internal port, which serves the probes and the metrics, is plaintext in all three and is never routed.

### Database

```text
database: PostgreSQL 18.7, row-level security forced on 15 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS verified
```

What the platform found of the database when it asked, and not what it was told. The tables are those whose rows are held to one organization by row-level security that is **forced**, which binds an owner too. The role is the one the platform connects as, and the line says whether it owns none of the tables and has no `BYPASSRLS`, which is what makes the policies bind it: a role that owns some of them, or is a superuser, says `which owns some of them or has BYPASSRLS`, and that is the line to act on. The last word is `verified` when the connection is encrypted and the server's certificate is checked, `used, not verified` when it is encrypted and not checked, and `not used` when it is neither. [The data model](../95-reference/20-data-model.md) says what each of these is.

### Storage

```text
storage: the volume's encryption is not stated: set QUORUM_PLATFORM_STORAGE_ENCRYPTED (the chart's config.storageEncrypted)
```

The platform cannot see whether the volume under its database is encrypted, so it says what the deployer states: `encrypted at rest, as the deployer states`, or `not encrypted at rest, as the deployer states`, or, when nothing is stated, how to state it. It does not guess.

### Runner, key custody and audit

```text
runner: none: this version reads uploaded results only; runners arrive with 9b, after 0.3.0
key custody: none: the platform holds no provider key in this version
audit: no audit store yet: it arrives in 0.2.0, and the log records each admin action without its content
```

What this version does not do, said where an admin looks. It runs no reviewed code and no runner, so a result is a claim of whoever uploaded it, and every run names its provenance, `upload`, and its uploader ([the run view](../20-using/20-runs-and-history.md#the-run-view)). It holds no key of a model provider, so there is none to leak. It keeps no audit store yet: the log records each admin action, without its content, until the store arrives.

### Quorum

```text
quorum: reads results of quorum 0.18.0 to 0.18.0 (1 release held); a newer one is stored, not read, until the platform is updated
```

The releases of quorum whose results the platform reads, and how many it holds. A result of an older release is refused and a result of a newer one is stored, unread, byte for byte, and read once the platform is updated ([the releases it reads](../95-reference/30-quorum-releases.md)). A platform that holds no release says `reads no release of quorum: every result is stored, not read`.

### Policy

```text
policy: content security policy enforced, 0 reports since start
```

Whether the content security policy of the web app is enforced or only reported, and how many reports of it the platform received since it started. A number that is not zero is a rule the app broke in someone's browser. [The sign-in and the policy page](./30-sign-in.md) says what the policy holds the app to.

### Uploads

```text
uploads: results up to 16.0 MiB, 4 read at once
```

The most a result may hold and how many are read at once: a fifth upload is refused with `upload.busy` before its body is read, and a result over the cap is refused, so that the memory the platform spends on uploads has a bound whoever asks.

### First admin

```text
first admin: named by QUORUM_PLATFORM_BOOTSTRAP_ADMIN until an admin exists; 1 admin now, so it does nothing
```

Present when the variable is set. It names the first person who may sign in as an admin, and does nothing once an organization has one: it is a way in, not a standing role. With no admin yet, the line says `no admin yet`.

## What the page does not say

It says what the platform chose and found, and it is not a proof. It does not say that the identity provider is well run, that the gateway in front of the platform ends TLS properly or that the volume is encrypted when the deployer says so. It says nothing yet of what arrives with a later version: the audit store, the runners, the deletion of what was uploaded.

## Next

[Sign-in and the policy](./30-sign-in.md)
