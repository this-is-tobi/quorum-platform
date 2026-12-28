# Projects

A project is a repository the organization follows, and what results are uploaded to. The projects page lists them, an admin adds one, edits its details, archives it when it is retired and restores it, and whoever holds a role in the organization reads them all. A person who holds one on some projects alone, their own or [a team's](./32-teams-and-projects.md), reads those and is told of no other. The page is `Projects` in the bar at the top, outside a project, at `/projects`; inside one, the switcher's `All projects` leads there.

## The list

The page reads `Projects`, with two tabs, `Active (<n>)` and `Archived (<n>)`, each with how many projects it holds, and a field, `Search projects`, that finds a project by its name, its slug or its repository as you type. The search is the browser's: a deployment's projects fit one page, and the platform is asked once, for every project, archived ones included.

| Column | It says |
| --- | --- |
| `Project` | The name, which opens the project's dashboard, with the slug under it. On the `Archived` tab, `archived` after the name |
| `Repository` | The repository as a link: its host and its owner and name, such as `code.example.com/acme/payments`, which leads to `https://code.example.com/acme/payments` |
| `Last run` | The time of the last run the project received, or `Awaiting first run` |
| `Open` | The open findings, which lead to the queue that lists them |
| `Undecided` | The open findings that wait for a judgement, which lead to the queue that lists them |

The link is built from the repository's parts that the platform validated when the project was added or changed, and never from anything a result held: a repository that is not `https` has no link, and is shown as the text it is.

Each row ends with a menu, `Actions for <project>`, with `Open`, which goes to the dashboard, and `Settings`, and, for an admin, `Archive…` on an active project and `Restore` on an archived one.

The page says what it holds when it holds none of what you asked for:

- `No project yet.` while the organization has none, with `Add a project` for an admin and `An admin adds the first repository.` for anyone else.
- `No active project.` on the `Active` tab while every project is archived, with `Add a project` for an admin.
- `No archived project.` on an `Archived` tab that is empty.
- `No project matches “<what you typed>”.` when the search finds none, with `Clear the search`.

A list that did not load is said, with how to go on, and the page draws no action then: what an admin may do rests on a list that is there.

## Adding a project

`Add a project`, at the head of the page and in the project switcher's popup, after its list of projects, opens a dialog for an admin; the address `/projects#add-project` opens it too, so that a link can lead to it. Its fields:

| Field | What it takes |
| --- | --- |
| `Repository` | `https`, its host, owner and name; no credentials, port, query or fragment |
| `Name` | What people read, from 1 to 100 characters |
| `Slug` | Used in addresses and by CI. It cannot change later |
| `Default branch` | `main` unless you write another |

The name and the slug are filled from the repository as you type it, until you write your own in either: the name is the repository's `<name>` as it is written (`payments` for `https://code.example.com/acme/payments`), the slug `<owner>-<name>` in lower case (`acme-payments`). `Add the project` adds it, closes the dialog, says `Added <project>.` and leads to the project's dashboard, which holds the project already: the app reads the list again before it goes. A slug another project has is said under the `Slug` field, and a repository that does not read right under the `Repository` field, each in the platform's own words, and the dialog stays open with what you wrote. `Cancel` and Escape close it and keep nothing.

## A project's settings

`Settings`, in the bar of a project's pages and in a row's menu, leads to `/projects/<project>/settings`. An admin has two links under the heading, `Details`, this page, and `Members`, which says [who can do what on the project](./32-teams-and-projects.md#the-roles-on-a-project). The card `Details` holds `Name`, `Repository` and `Default branch`, which an admin edits, and `Slug`, which is read-only: it names the project in every address and in printed links, and a team that wants another slug adds a project. `Save changes` saves what changed and `Saved.` says it did; a field the platform refuses is said under it. Anyone else reads the same values, as text, and sees no field to change.

The card `Results from CI`, between the two, holds the project's trust bindings and the job a CI runs to submit a result, which an admin adds, edits, removes and copies, and which anyone else is told is an admin's: [Results from CI](./25-results-from-ci.md#setting-it-in-the-app) says each field. The slug is in the job's last line, which is one more reason it never changes. The dashboard of an active project no result has reached links an admin to the card, `Add one step to its CI`, and `#results-from-ci` in the address puts the focus on its heading.

The card `Rules`, before `Archive`, holds the project's rule that resolves a finding: the box `Resolve a finding after`, a number from 2 to 20 and `complete runs on <branch> that do not see it`, and `Save`, which says `Saved.` when it did. A box that is cleared and saved takes the rule away. A number outside the bounds is said under its field, which takes the focus back, `A rule resolves after 2 to 20 complete runs.`, and a project with no default branch says to set it first, since the rule counts the runs of that branch. [A rule that resolves](./10-the-queue-and-triage.md#a-rule-that-resolves) says which runs count and what the rule logs, and [results from CI](./25-results-from-ci.md#a-rule-needs-a-review-of-the-default-branch) what the project's CI must run for it to have any. A triager or a viewer reads what the rule is, `Findings resolve after 3 complete runs on main that do not see them.` or `No rule: findings resolve when a person resolves them.`, and is told it is an admin's to set. An archived project's card says what its rule was, and has no field.

The card `Archive`, for an admin, says what archiving does and holds `Archive this project…`.

## Archiving and restoring

`Archive…` in a row's menu, and `Archive this project…` on the settings page, ask first, in a dialog that names the project, `Archive <project>?`:

```text
Its findings, runs and decisions stay readable. Uploads, CI's submissions and runs are refused until an admin restores it.
                                                        [Cancel] [Archive]
```

`Cancel` takes the focus first and archives nothing; Escape is a `Cancel`. `Archive` archives the project, closes the dialog and says `Archived <project>.` in a toast whose `Undo` restores it at once. If the platform refuses, the dialog stays open and says why.

An archived project reads as it was: its dashboard, findings, runs, decisions and graphs stay, and every page of the project but its upload page says so in a banner, `This project is archived: it reads as it was and takes no new result.`, which holds `Restore` for an admin. The upload page says it itself, in place of the drop zone, with the same `Restore`. What it takes away:

- **Results.** An upload is refused with 409 `project.archived`, `<project> is archived: it takes no new result.`, before the result is read, whether the upload page, the API or a script sends it. The upload page offers the projects that take results, and says the platform's words if it is opened at an archived project's address.
- **Decisions.** A decision on one of its findings is refused the same way.
- **Edits.** Its details are read-only until it is restored.
- **Totals.** The overview's counts, its projects card and the organization's figures leave the project out, and the project switcher lists it under `Archived`.

`Restore` acts at once, from the banner or a row's menu on the `Archived` tab: `Restored <project>.` Archiving and restoring are each idempotent, and a result stored unread before the archive is still read once the platform gains its release, since that is no new result. [What an archive refuses](../30-security/10-the-boundary.md#an-archived-project) says how the platform holds the refusal.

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
