# Roles and members

Signing in says who a person is. What they may do is their role, which the organization gives them, and one function decides it for every request of the platform before the route's handler runs. A handler never decides access itself, and a route that names no permission is not served at all.

## The three roles

A person holds one role at most, at the organization's level, and every project of the organization inherits it. Each role holds what the one before it does.

| Role | What it lets a person do |
| --- | --- |
| `viewer` | Read the projects, their runs and their findings |
| `triager` | A viewer's, and upload a result, and decide a finding |
| `admin` | A triager's, and add a project, read and set the members' roles, and read what the platform chose |

A person who holds none is signed in and nothing more: see [a person with no role](#a-person-with-no-role).

## The permissions

Each route names the permission it needs, and the permission is one of three kinds: `public`, which anyone may use, `session`, which anyone signed in may, with a role or without, and an atom of this table, which a role holds.

| Permission | What it opens | `viewer` | `triager` | `admin` |
| --- | --- | --- | --- | --- |
| `projects.read` | The list of projects and each one | yes | yes | yes |
| `runs.read` | A project's runs, each run and its stored result | yes | yes | yes |
| `findings.read` | A project's findings and each finding | yes | yes | yes |
| `runs.upload` | Uploading a result to a project | no | yes | yes |
| `decisions.write` | Recording a decision on a finding | no | yes | yes |
| `projects.write` | Adding a project, changing it, archiving it and restoring it | no | no | yes |
| `settings.read` | What the platform chose, which [the platform page](../30-security/10-the-boundary.md), `/settings/platform`, shows | no | no | yes |
| `members.read` | The list of members and their roles | no | no | yes |
| `members.write` | Giving a member a role, changing it or taking it away | no | no | yes |

[The API](../95-reference/10-api.md#the-routes-so-far) names the permission of each route it holds, and the document's `x-permission` names it on each operation. The routes of the projects, the runs, the findings and the decisions are each under the permission above.

**A request is refused, never guessed.** A request with no session is answered 401 `auth.required`. A request whose person's role does not hold the permission is answered 403 `authz.denied`, with the title `Your role cannot do this.`, and the same for every project of the organization, since a project inherits the role. A role that cannot be read, because the database did not answer, is a 500 and never a role.

## A person with no role

Anyone the identity provider lets in is written down at their first sign-in, and holds no role until an admin gives them one. They are signed in: `GET /v1/me` answers who they are with an empty `role` and no permissions, and they can sign out. Every route that needs a role is answered 403 `authz.denied`.

They need an admin to give them one, and the admin needs to know who they are: the members' list, the `Members` page at `/settings/members`, shows each person's name, the host of the issuer they signed in through and their subject there.

## Giving a role

An admin reads the people who signed in with `GET /v1/admin/members`, which answers one entry each, and sets a role:

```json
[
  { "id": "6f0c9a3e-2b4d-4f1a-9c1e-3d7a5b8e1f20", "name": "Ada", "issuerHost": "keycloak.example.com", "subject": "ada", "role": "none", "lastSeenAt": "2026-12-02T09:30:00Z" }
]
```

`PUT /v1/admin/members/{principal}` takes the person's `id` from that list and a body of `{ "role": "viewer" }`, `triager`, `admin`, or `none`, which takes the person's role away. It answers the person as the list shows them. Like every request that changes something, it needs the platform's own page: the `X-Quorum-Platform: 1` header, and a same-origin fetch.

A role takes effect at the person's next request, and a role taken away ends their access at the next one, not at the end of their session: the role is read at each request, and a session keeps none. Giving a person the role they hold changes nothing and is not an error.

A person the organization does not know is answered 404 `member.not-found`, with the title `No such member.`

## The first admin

The first admin is named by the deployment, in `QUORUM_PLATFORM_BOOTSTRAP_ADMIN`, as a subject at the configured issuer. At that person's sign-in, while the organization has no admin of that issuer, the platform gives them the `admin` role, whatever they held, and logs one line, which names no person, since the variable already holds the subject:

```text
the first admin was made from QUORUM_PLATFORM_BOOTSTRAP_ADMIN
```

**It happens once, and for that person only.** Once an admin of that issuer exists, the variable does nothing: leaving it set does not bring an admin back after they were lowered, and another person who has the same subject at another issuer is not the one named. A person who signs in under any other subject is untouched. A deployment that names no one has no admin, and then nobody can give a role: name the subject, and sign in as them.

In the local mode there is no issuer and no one to name: the local admin, who signs in with the console's code, is given the `admin` role at every sign-in, whatever admins the organization has, and the last admin stays like any other. `QUORUM_PLATFORM_BOOTSTRAP_ADMIN` does nothing there. [The one-machine sign-in](../30-security/30-sign-in.md#the-one-machine-sign-in) says who they are.

Two other ways to the first admin were turned down. The first person to sign in is whoever is quickest to the platform's address, and a code written in the log is a secret in a log, which the platform never writes.

The setting is in [the configuration](./40-configuration.md#every-setting).

## The last admin

**The organization keeps at least one admin.** Lowering or removing the last admin, even by themselves, is answered 409 `member.last-admin`, with the title `The organization keeps at least one admin.`, and nothing changes. An admin steps down once another holds the role.

The check holds when two admins lower each other at once. The platform decides the two requests one after the other, so the second finds the first's change and is refused: the organization is never left with none.

## A database that changes mode

**An admin counts when someone can sign in as them.** In the OIDC mode that is an admin of the configured issuer, and in the local mode the local admin: an admin of any other issuer is a person the platform keeps on the list and no one can be. So a database that was used in one mode and is pointed at the other does not lock anyone out:

- **From the local mode to an issuer,** the local admin is still an admin row, and no one can sign in as them. It does not stop `QUORUM_PLATFORM_BOOTSTRAP_ADMIN` from naming the first admin of the issuer, and it does not stand in for the last one: the issuer's one admin cannot be lowered because the local admin exists. An admin of the issuer may take the local admin's role away.
- **From an issuer to the local mode,** the issuer's admins are on the list and no one can sign in as them, and the local admin is given the `admin` role at every sign-in all the same. The local admin is then the one admin the organization keeps: they cannot be lowered while they are the only admin who can sign in, and an issuer's admin can be.

## What this version does not hold

This release holds roles at the organization's level alone: no team, no membership of a project beside the organization's role, and no step-up for the admin, a fresh sign-in asked before an admin's change. The function that decides already takes the project a request names, and answers the same for every project of the organization.

Four permissions are named and granted to no role yet, so that no route can name one before its version needs it: `findings.export`, `proofs.view`, `keys.manage` and `audit.read`.

## Next

[Configuration](./40-configuration.md)
