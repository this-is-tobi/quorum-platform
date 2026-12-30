# Teams and projects

A role in the organization reaches every project. To hold a person to one project, or to give several people the same role at once, give the role on the project itself, to the person or to a team. The three roles, and what each lets a person do, are [the same everywhere](./30-roles-and-members.md#the-three-roles).

## Where a role comes from

A person's role on a project is the highest of three:

| Source | Who gives it | Example |
| --- | --- | --- |
| The organization | An admin of the organization | Ada is a `viewer` of the organization, and reads every project, those added later included |
| The project | An admin of the project | Bob is a `triager` on `payments` and nothing else, uploads and decides there, and is told of no other project |
| A team | An admin of the organization puts people in the team, and an admin of the project gives the team its role there | The team `Payments` is `admin` on `payments`: whoever is in it changes that project's rules and gives roles on it, until they leave the team |

**The highest counts, and a role on a project only adds.** Ada, a `viewer` of the organization in a team that is `triager` on `payments`, is a triager there and a viewer everywhere else. Giving Ada `viewer` on `payments` itself changes nothing: to lower what a person may do on a project, change the source that gives the higher role.

The role is read at each request. A role given or taken away, a person put in a team or taken out of it, and a team deleted take effect at the person's next request, with no new sign-in.

## A team

A team is a name, a slug and the people in it. It holds a role on each project it is given one on, and none in the organization. A person is in as many teams as an admin puts them in, and a team holds people who signed in at least once, never another team.

An admin of the organization makes teams, renames them, deletes them and says who is in them, on `Teams`, at `/settings/teams`, in the bar outside a project. The page lists each team by name, with its slug under it, how many people it has and on how many projects it gives them a role, and its line under the title starts with how many teams there are.

A team's own page has the people on one side and the projects on the other, under two headings that read as one sentence: `3 people`, `hold a role on 3 projects`, or `Nobody` and `no project yet`. From 940 pixels the two stand side by side, and wires lead from the people to the projects, while there are at most 14 of each; under it one is below the other.

1. **`New team`**, on the teams page, asks for a `Name` and a `Slug`, which is filled from the name until you write your own and never changes. `Create the team` opens the team's page.
2. **`Choose a person`**, at the foot of the people, lists who signed in and is not in the team, each with their identity, since two people may have one name. `Add` puts the one you choose in it, and `Remove` on a row takes that person out.
3. **`Choose a project`**, at the foot of the projects, lists the active projects the team holds no role on. Choose one and a role, then `Give`. The select on a project's row changes the role, and `no role` takes it away. An archived project's role is a word: restore the project to change it.

A line above the team's name leads back to `Teams` and says the team's slug. `Rename` changes the name alone. `Delete the team` asks first, and says how many people lose the role it gives them, and on how many projects. A role that may read the teams and not change them sees each role as a word, with no button and no select.

The same through the API:

| Request | What it does |
| --- | --- |
| `GET /v1/teams` | Lists the teams by name, each with how many people are in it and on how many projects it holds a role |
| `POST /v1/teams` | Makes a team, `{ "slug": "payments", "name": "Payments" }`. The slug never changes |
| `GET /v1/teams/{team}` | Reads one: its people, and its projects with the role it holds on each |
| `PATCH /v1/teams/{team}` | Renames it, `{ "name": "Payments and refunds" }` |
| `DELETE /v1/teams/{team}` | Deletes it, with every role it gave |
| `PUT /v1/teams/{team}/members/{principal}` | Puts a person in it, by the `id` [the members' list](./30-roles-and-members.md#giving-a-role) gives |
| `DELETE /v1/teams/{team}/members/{principal}` | Takes a person out of it |

**Deleting a team ends what it gave.** Its people lose the roles they held through it at their next request, and keep those they hold otherwise. A team made later under the same slug is another team: it has nobody in it and no role.

## The roles on a project

An admin of a project, whether the organization, the project or a team makes them one, reads who holds what on it and gives roles there. In the app that is the project's `Settings`, then `Members`, at `/projects/<project>/settings/members`:

- **`People`** lists everyone who signed in, under `Who can do what on <project>. A person holds the highest of the roles they are given.` Each row holds the person's name, with their identity under it, which a click selects whole; `Role given here`, the select of the role of their own on this project: `viewer`, `triager`, `admin` or `no role here`; `Holds`, the role they hold, the highest of all they are given; and `From`, where that role comes from, then what else they are given, such as `this project, over viewer from the organization`, or `—` for a person with no role. So a person given `viewer` here who is `admin` from the organization reads `admin` under `Holds`, and a screen reader reads the last two with their select.
- **`Teams`** lists every team, under `A team's role goes to each of its people.`, with how many people it holds and its role here, as a select too.
- **`Search people`** filters the list by name and identity.

A role takes effect at once, and a toast says what the person holds now: `Bob is given viewer on payments, and stays triager.` A refusal is shown under its select, which goes back to the role the platform holds. An admin of the project alone has no select on their own row: `you: another admin changes it`. A person who is no admin of the project sees neither the link `Members` nor the list.

The same through the API:

| Request | What it does |
| --- | --- |
| `GET /v1/projects/{project}/members` | Lists everyone who signed in and every team, with the role each holds on this project |
| `PUT /v1/projects/{project}/members/{principal}` | Gives a person a role of their own on it, `{ "role": "triager" }`, changes it, or takes it away with `none` |
| `PUT /v1/projects/{project}/teams/{team}` | The same for a team |

Each person is listed with `role`, the highest they hold on the project, `own`, the one given to them there, and `sources`, every role that reaches them and where it comes from:

```json
{
  "id": "6f0c9a3e-2b4d-4f1a-9c1e-3d7a5b8e1f20", "name": "Ada", "issuerHost": "keycloak.example.com", "subject": "ada",
  "role": "triager", "own": "none",
  "sources": [
    { "from": "organization", "role": "viewer" },
    { "from": "team", "team": { "slug": "payments", "name": "Payments" }, "role": "triager" }
  ]
}
```

An archived project keeps its roles and takes no change to them: 409 `project.archived`.

### What an admin of a project may do

They do on their project what an admin of the organization does there: read and decide, upload, change its details, its rule and what it trusts of CI, and give roles on it. They do not add, archive or restore a project, read the platform's choices, set the organization's expiries, make a team or say who is in one: those are the organization's.

**They see everyone's name.** To give a role to a colleague they have to find them, so the list holds every person who signed in, with their name and identity, and every team with its name and how many people are in it. It says nothing of what a person holds elsewhere: not their roles on other projects, nor which teams they are in when the team holds no role on this project, nor when they were last seen.

### Nobody changes their own role

A person who is no admin of the organization cannot change their own role on a project, nor the role there of a team they are in: 409 `member.own-role`, `You cannot change your own role on this project: ask another admin.` Without this, a person who is admin through a team for a week could give themselves the role for good. An admin of the organization can, since they hold every project already.

## What a person with no role on a project is told

Nothing. Every route of the project answers 404 `project.not-found`, with the bytes a project that does not exist is answered with, and the project is in no list, no count, no graph and no search of theirs. Two people who hold different projects read different totals on the same page, and each total is of the projects its reader holds.

In the app, the projects page, the switcher and `Findings` hold their projects alone. Each page offers what their role on its project lets them do, so the same person decides on one project and only reads the next. The menu under their name says `a role on 2 projects` in place of a role.

A person who holds no role anywhere is signed in and [asked to wait for one](./30-roles-and-members.md#a-person-with-no-role).

## Confirming it is you

Making, renaming or deleting a team, saying who is in it and giving a role, to a person or to a team, each need a sign-in from the last 10 minutes. With an older one, the page asks before it changes anything:

```text
Confirm it is you
Changing who can do what needs a sign-in from the last 10 minutes. You come back to this page afterwards.
                                                                     [Cancel]  [Sign in again]
```

`Sign in again` goes to your identity provider, which asks you again and brings you back to the page you were on. **Nothing is done for you meanwhile:** the focus is on the control you had chosen, and you choose it again. The next changes go through for 10 minutes. On one machine the button is `Get a new code`: the platform prints a code on its console, and you type it on the next page.

When the sign-in is not taken, the page says why, with `Go back`. You are still signed in, and nothing was changed. [What counts as a recent sign-in](../30-security/30-sign-in.md#confirming-it-is-you) says the rest.

## After an upgrade from 0.4.0

Every role you gave stays, on every project. To hold a person to one project, give them the role there, then take their organization role away.

In that order they lose nothing on the project in between.

## Next

[Blind labels and exports](./34-blind-labels-and-exports.md)
