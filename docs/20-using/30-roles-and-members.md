# Roles and members

Signing in says who a person is. What they may do is their role, which the organization gives them, and one function decides it for every request of the platform before the route's handler runs. A handler never decides access itself, and a route that names no permission is not served at all.

## The three roles

A person holds a role in the organization, which every project inherits, or on one project: their own there, or the one a team they are in holds there. On a project the highest of them counts, so a role on a project adds to what the organization gives and never takes from it: [Teams and projects](./32-teams-and-projects.md) says how one is given. Each role holds what the one before it does.

| Role | What it lets a person do |
| --- | --- |
| `viewer` | Read the projects, their runs and their findings |
| `triager` | A viewer's, and upload a result, decide a finding, and export a project's findings |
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
| `decisions.write` | Recording a decision on a finding, confirming or splitting a proposal, and [labelling a finding blind](./34-blind-labels-and-exports.md) | no | yes | yes |
| `findings.export` | [A project's findings as a file](./34-blind-labels-and-exports.md#exporting-the-findings-of-a-project) for another tool, and [its labels](./34-blind-labels-and-exports.md#exporting-the-labels-for-quorum-bench) as cases for `quorum bench` | no | yes | yes |
| `projects.write` | Changing a project, and reading and setting what its CI may submit | no | no | yes |
| `projects.manage` | Adding a project, archiving it and restoring it | no | no | yes |
| `settings.read` | What the platform chose, which [the platform page](./40-configuration.md#where-each-setting-is-shown), `/settings/platform`, shows | no | no | yes |
| `settings.write` | Setting the organization's expiries, the days a not exploitable judgement and a suppression hold, under [`How long a decision holds` on the platform page](./10-the-queue-and-triage.md#when-a-judgement-expires), deciding that a not exploitable judgement never expires, and setting a project's [rule that resolves](./10-the-queue-and-triage.md#a-rule-that-resolves) a finding | no | no | yes |
| `members.read` | The list of members and their roles, the teams, and who holds what on a project | no | no | yes |
| `members.write` | Giving a member a role, changing it or taking it away, making a team and saying who is in it, and giving a person or a team a role on a project | no | no | yes |
| `audit.read` | [The audit trail](../30-security/40-the-audit-trail.md): who did what | no | no | yes |

[The API](../95-reference/10-api.md#the-routes-so-far) names the permission of each route it holds, and the document's `x-permission` names it on each operation, with what it is asked of as its `x-permission-of`. The routes of the projects, the runs, the findings and the decisions are each under the permission above. The organization's expiries are read under `findings.read`, so that every role reads the days the dialogs that record a judgement say, and set under `settings.write`. A project's rule is read under `projects.read` and set under `settings.write`.

**A request is refused, never guessed.** A request with no session is answered 401 `auth.required`. A request whose person's role does not hold the permission is answered 403 `authz.denied`, with the title `Your role cannot do this.`. A person who holds no role on a project is answered 404 `project.not-found` on each of its routes, with the bytes a project that does not exist is answered with: they are not told it is there. Three permissions are the organization's alone, `projects.manage`, `settings.read` and `audit.read`: no role on a project holds them, an admin's included. A role that cannot be read, because the database did not answer, is a 500 and never a role.

## A person with no role

Anyone the identity provider lets in is written down at their first sign-in, and holds no role until an admin gives them one, in the organization or [on a project](./32-teams-and-projects.md). They are signed in: `GET /v1/me` answers who they are with an empty `role`, no permissions and 0 `projects`, and they can sign out. Every route that asks a role of the organization is answered 403 `authz.denied`, and every route of a project 404 `project.not-found`.

They need an admin to give them one, and the admin needs to know who they are: the page tells them their identity, `<issuer host> · <subject>`, drawn whole so that one click selects it, with a `Copy` button that puts it on the clipboard. Where the browser gives no clipboard, as on a page served over plain HTTP at a network address, which is no secure context, or where it refuses, the page says `Not copied: select the identity and copy it.` beside the button, and keeps saying it until the next press, and the selected identity is copied by hand. The admin finds the same identity on [the members page](#the-members-page).

## What each role does in the app

| Action | `viewer` | `triager` | `admin` | Permission |
| --- | --- | --- | --- | --- |
| Read projects, dashboards, findings, runs and graphs | yes | yes | yes | `projects.read`, `findings.read`, `runs.read` |
| Upload a result | | yes | yes | `runs.upload` |
| Triage a finding or a batch, confirm or split a proposal, label a finding blind | | yes | yes | `decisions.write` |
| Edit a project, and set what its CI may submit | | | yes | `projects.write` |
| Add a project, archive it and restore it | | | yes | `projects.manage` |
| Members, the platform's choices and the audit trail | | | yes | `members.read`, `members.write`, `settings.read`, `audit.read` |
| Set how long a not exploitable judgement and a suppression hold, decide that a not exploitable judgement never expires, and set a project's rule that resolves a finding | | | yes | `settings.write` |

The app does not keep this table. It reads each role and the permissions the platform holds for it from `GET /v1/config`, which answers `roles` as a list, the lowest role first, each `{ "name", "permissions" }`; a page that cannot do what a person's role cannot says which roles can, from that list: `Your role, viewer, cannot upload: a triager or an admin can.` A page of a project asks it of the role held on that project, which `GET /v1/projects` answers as each project's `role` and `permissions`. Outside a project, the bar at the top also holds `Members`, `Teams`, `Platform` and [`Audit log`](../30-security/40-the-audit-trail.md#the-audit-log-page) for the organization's admin: an admin of a project alone does not see them.

## The members page

An admin opens `Members` at `/settings/members`, in the bar outside a project (`/admin`, which 0.1.0 opened, leads there). A role given here holds on every project; one project's is given [in its settings](./32-teams-and-projects.md#the-roles-on-a-project). Beside the title, `Teams` leads to [the teams](./32-teams-and-projects.md#a-team), for a role that may open them. The page reads `GET /v1/admin/members` and that call alone, so it loads and fails on its own: a list that did not load says so, with a `Reload`, and never draws a table it could not read.

- **The table** has a row for each person: their `Name`, their `Identity`, `<issuer host> · <subject>` in monospace, whole in the page and selectable with one click, with a `Copy` button named for the person (`Copy Ada's identity`) that copies it whole, their `Role` and when they were `Last seen`. A person who signed in with the local mode's code has `this machine` for a host.
- **The line under the title** starts with the count, `<n> people, <a> admin(s).`, and `1 person` in the singular, of everyone listed, whatever the search shows, then says how people come to be listed and that a role given here holds on every project. With one person the table is followed by `Invite colleagues: they appear here after their first sign-in.`
- **The search**, `Search people`, filters the loaded list by name and identity in the browser. A search that matches nobody says `No person matches this search.` with `Clear the search`.
- **The role** is a select of `viewer`, `triager`, `admin` and `no role`, named for the person and their role (`Role of Ada: admin`). A change that succeeds says `<name> is now <role>.` in a toast, and `<name> has no role now.` when the role is taken away. An admin who changes their own role is asked who they are again at once, so that the selects and the bar follow the role they hold now. The organization keeps at least one admin: the platform's refusal, `The organization keeps at least one admin.`, is shown under that person's select, tied to it, and the select shows the role the platform holds. A role that holds only `members.read` sees each role as words, with no select.
- **Under 640 pixels** each person is a block: the name heads it and each other value is a line with its label at the left.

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

An admin who signed in more than 10 minutes ago is asked to [confirm it is them](./32-teams-and-projects.md#confirming-it-is-you) first, on the page as through the API.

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

Two permissions are named and granted to no role, and no route names one: `proofs.view` and `keys.manage`.

## Next

[Teams and projects](./32-teams-and-projects.md)
