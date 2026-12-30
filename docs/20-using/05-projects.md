# Projects

A project is a repository the organization follows, and what results are uploaded to. The projects page lists them, an admin adds one, edits its details, archives it when it is retired and restores it, and whoever holds a role in the organization reads them all. A person who holds one on some projects alone, their own or [a team's](./32-teams-and-projects.md), reads those and is told of no other. The projects page is the first page of the app, at `/`: `Projects` in the bar at the top, outside a project, and the platform's name on every page lead there, and so does the switcher's `All projects` inside a project. `/projects` is sent on to it.

## The list

The page's title says how many findings wait for a person and in how many projects, `433 findings wait in 4 projects`, or why none does: `Nothing waits in your 4 projects`, or `Every project is archived`. Under it, sentences say [what the last 7 days brought](./15-dashboards-and-graphs.md#the-projects-page).

Each project is a row. Those with the most findings to judge come first, then by name, with the projects no result has reached last among equals; the archived ones come by name. A row holds:

| Part | It says |
| --- | --- |
| Half circle | The project's open findings that are not suppressed, one to a seat as on its dashboard; past 35 of them a seat stands for several, and the row says so, `one seat is 50`. An archived project and one no result has reached have none |
| Name | It opens the project's dashboard, and so does the rest of the row. Under it the slug, where it differs from the name, and the repository as a link: its host and its owner and name, such as `code.example.com/acme/payments`, which leads to `https://code.example.com/acme/payments` |
| What waits | `12 wait` over `of 31 open`, each a link to the queue that lists those findings; then, where there are some, `4 suppressed, 2 unreviewed`, each a link to those findings, the suppressed ones having no seat in the half circle and the unreviewed ones sitting by their judgement; then `the oldest 21 days`: how long ago the platform first saw the oldest one nobody has judged. A project no result has reached says `Nothing to judge` |
| Last run | `Run #12`, its time and, when it was not read whole, `2 gaps`, `stored, not read` or `refused when read`; a run read whole has its mark alone, which a screen reader is told as `read whole`. A project no result has reached says `No run yet` and `Upload a result, or send one from CI`; an archived one says when it was archived in place of the time |

The repository's link is built from the repository's parts that the platform validated when the project was added or changed, and never from anything a result held: a repository that is not `https` has no link, and is shown as the text it is.

Each row ends with a menu, `Actions for <project>`, with `Open`, which goes to the dashboard, and `Settings`, and, for an admin, `Archive…` on an active project and `Restore` on an archived one.

Once a project is archived, two tabs, `Active (<n>)` and `Archived (<n>)`, each with how many projects it holds, stand over the list. Past eight projects, a field, `Search projects`, finds one by its name, its slug or its repository as you type. The search is the browser's: a deployment's projects fit one page, and the platform is asked once, for every project, archived ones included.

Under the list, across every active project, stand [What else needs a person and How the judging goes](./15-dashboards-and-graphs.md#the-projects-page).

The page says what it holds when it holds none of what you asked for:

- While the organization has no project, it is [the first run](../10-getting-started/30-your-first-upload.md#the-first-run) instead.
- `No active project.` on the `Active` tab while every project is archived, with `Add a project` for an admin.
- `No project matches “<what you typed>”.` when the search finds none, with `Clear the search`.

A list that did not load is said, with how to go on, and the page draws no action then: what an admin may do rests on a list that is there. The half circles and the week's figures are read apart from the list: when either does not load, the page says which, with `Reload`, and the rows stay. The first run and the two dialogs are loaded when they are first needed: a first run that did not load says so under the page's title, with `Reload`, and a dialog that did not says so in a message with `Reload`, while the button that asked for it asks again.

## Adding a project

`Add a project`, at the head of the page and in the project switcher's popup, after its list of projects, opens a dialog for an admin; the address `/#add-project` opens it too, so that a link can lead to it (`/projects#add-project` is sent on to it). Its fields:

| Field | What it takes |
| --- | --- |
| `Repository` | `https`, its host, owner and name; no credentials, port, query or fragment |
| `Name` | What people read, from 1 to 100 characters |
| `Slug` | Used in addresses and by CI. It cannot change later |
| `Default branch` | `main` unless you write another |

The name and the slug are filled from the repository as you type it, until you write your own in either: the name is the repository's `<name>` as it is written (`payments` for `https://code.example.com/acme/payments`), the slug `<owner>-<name>` in lower case (`acme-payments`). `Add the project` adds it, closes the dialog, says `Added <project>.` and leads to the project's dashboard, which holds the project already: the app reads the list again before it goes. A slug another project has is said under the `Slug` field, and a repository that does not read right under the `Repository` field, each in the platform's own words, and the dialog stays open with what you wrote. `Cancel` and Escape close it and keep nothing.

## A project's settings

`Settings`, in the bar of a project's pages and in a row's menu, leads to `/projects/<project>/settings`. Whoever may read the members has an index beside the page from 940 pixels, above it on a narrower screen: `Project`, this page, and `Members`, which says [who can do what on the project](./32-teams-and-projects.md#the-roles-on-a-project). The section `Details` starts with the slug, for every role: `The slug names the project in addresses and in CI's trust, and never changes: acme-payments.` A team that wants another slug adds a project. Under that line are `Name`, `Repository` and `Default branch`, which an admin edits. `Save changes` saves what changed and `Saved.` says it did; a field the platform refuses is said under it. Anyone else reads the same values, as text, and sees no field to change.

The section `Results from CI`, next, holds the project's trust bindings and the job a CI runs to submit a result, which an admin adds, edits, removes and copies, and which anyone else is told is an admin's: [Results from CI](./25-results-from-ci.md#setting-it-in-the-app) says each field. The slug is in the job's last line, which is one more reason it never changes. The dashboard of an active project no result has reached links an admin to it, `Add one step to its CI`, and `#results-from-ci` in the address puts the focus on its heading.

The section `Rules`, before `Archive`, holds the project's rule that resolves a finding, written as one sentence: the box `Resolve a finding after`, a number from 2 to 20 and `complete runs on <branch> that do not see it`. Under it, a picture of the sentence draws a ring `not seen` for each of those runs, then a mark `resolved`: six rings at most, then how many more, such as `and 4 more` for ten runs, and none while the box is cleared or the number is out of bounds. `Save` says `Saved.` when it did. A box that is cleared and saved takes the rule away. A number outside the bounds is said under its field, which takes the focus back, `A rule resolves after 2 to 20 complete runs.`, and a project with no default branch says to set it first, since the rule counts the runs of that branch. [A rule that resolves](./10-the-queue-and-triage.md#a-rule-that-resolves) says which runs count and what the rule logs, and [results from CI](./25-results-from-ci.md#a-rule-needs-a-review-of-the-default-branch) what the project's CI must run for it to have any. A triager or a viewer reads what the rule is, `Findings resolve after 3 complete runs on main that do not see them.` or `No rule: findings resolve when a person resolves them.`, and is told it is an admin's to set. An archived project's section says what its rule was, and has no field.

The section `Archive`, for an admin, says what archiving does and holds a button that names the project, `Archive <project>`.

## Archiving and restoring

`Archive…` in a row's menu, and `Archive <project>` on the settings page, ask first, in a dialog that names the project, `Archive <project>?`:

```text
Its findings, runs and decisions stay readable. Uploads, CI's submissions and runs are refused until an admin restores it.
                                                        [Cancel] [Archive]
```

`Cancel` takes the focus first and archives nothing; Escape is a `Cancel`. `Archive` archives the project, closes the dialog and says `Archived <project>.` in a toast whose `Undo` restores it at once. If the platform refuses, the dialog stays open and says why.

An archived project reads as it was: its dashboard, findings, runs, decisions and graphs stay, and every page of the project but its upload page says so in a banner, `This project is archived: it reads as it was and takes no new result.`, which holds `Restore` for an admin. The upload page says it itself, in place of the drop zone, with the same `Restore`. What it takes away:

- **Results.** An upload is refused with 409 `project.archived`, `<project> is archived: it takes no new result.`, before the result is read, whether the upload page, the API or a script sends it. The upload page offers the projects that take results, and says the platform's words if it is opened at an archived project's address.
- **Decisions.** A decision on one of its findings is refused the same way.
- **Edits.** Its details are read-only until it is restored.
- **Totals.** The projects page's title and sentences, the parts under its list and the organization's figures leave the project out, its row moves to the `Archived` tab, and the project switcher lists it under `Archived`.

`Restore` acts at once, from the banner or a row's menu on the `Archived` tab: `Restored <project>.` With the last archived project restored, the tabs go. Archiving and restoring are each idempotent, and a result stored unread before the archive is still read once the platform gains its release, since that is no new result. [What an archive refuses](../30-security/10-the-boundary.md#an-archived-project) says how the platform holds the refusal.

## Who may do what

| Action | `viewer` | `triager` | `admin` |
| --- | --- | --- | --- |
| Read the projects, the settings page, dashboards, findings, runs and graphs | yes | yes | yes |
| Upload a result | | yes | yes |
| Decide a finding | | yes | yes |
| Edit a project, and set what its CI may submit | | | yes |
| Add a project, archive it and restore it | | | the organization's |
| Set the rule that resolves a finding | | | yes |
| The members and what the platform chose | | | yes |

The role is the one held on the project, except in the row that says otherwise: an admin of one project alone does not add, archive or restore one. The permissions behind each row are in [roles and members](./30-roles-and-members.md#the-permissions). The page draws no control that a role cannot use: the platform checks every request again, and refuses one a role does not hold with 403 `authz.denied`.

From a terminal, the same operations are `POST /v1/projects`, `PATCH /v1/projects/{project}`, `POST /v1/projects/{project}/archive` and `POST /v1/projects/{project}/restore`, CI's trust with `/v1/projects/{project}/trust-bindings`, and the rule with `/v1/projects/{project}/rules`, which [the API page](../95-reference/10-api.md) lists with their permissions.

## Next

[The queue and triage](./10-the-queue-and-triage.md)
