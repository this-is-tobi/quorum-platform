# The audit trail

The audit trail is the organization's record of who did what. An entry is written in the same transaction as the act it is about, so that neither is there without the other, and each entry holds the hash of its content and of the entry before it, so that a change of one shows in every one after it. This page says what an entry holds and never holds, where an admin reads it, how its hash is made, how the platform checks the chain each day and how to check it with a tool of your own, and what the chain does not bound.

## An entry

There is one chain an organization, in the table `audit_entries`:

| Column | Holds |
| --- | --- |
| `seq` | The entry's number, from 1 with no gap |
| `at` | When it was recorded, by the platform's clock, to the microsecond |
| `actor_type`, `actor_id` | Who acted: `person` or `ci`, with the id of the person or of the trust binding, and `rule` or `platform`, which have none |
| `action` | What was done, such as `member.role-changed` |
| `object_type`, `object_id` | What it was done to |
| `project_id` | The project it was done on, none for an act of the organization |
| `detail` | The keys of that action, and no other: codes, slugs, ids, whole numbers and hashes |
| `prev_hash`, `hash` | The chain: the hash of the entry before, 32 zero bytes for the first, and the entry's own |

**An entry never holds what a person or a model wrote at length:** no note, no claim, no code, no prompt, no token and no file. Each action has [its list of keys](#what-is-recorded), each key holds a text of at most 512 characters, a whole number or a yes or no, and an entry with anything else is refused, and its act with it. The one text that comes from outside is what an identity provider says of a sign-in, `acr` and `amr`, which is cut at that length.

**An entry names a person by the platform's id alone,** and refers to no other table: a name that changes leaves the chain whole, and what an entry names can go without the entry changing.

**The platform only adds.** The role it connects as may read an entry and insert one, and may neither update nor delete one. Two acts at once take their numbers one after the other, whichever replica they reach, and wait for each other for the time of one commit.

## What is recorded

Each act below leaves one entry, whose `detail` holds the keys listed and no other. An act that changes nothing, such as a role a person holds already or a file that is a run already, leaves none.

| Action | When | Keys of `detail` |
| --- | --- | --- |
| `session.began` | A person signed in. `stepUp` is `true` when it was to [confirm it is them](./30-sign-in.md#confirming-it-is-you), which ends the session it was asked from with no entry of its own | `mode`, `acr`, `amr`, `stepUp` |
| `session.ended` | A person signed out | |
| `member.role-changed` | A person was given a role in the organization, or lost it | `from`, `to`, `bootstrap` |
| `team.created` | A team was made | `team` |
| `team.renamed` | A team's name changed | `team` |
| `team.deleted` | A team was deleted, with every role it gave | `team`, `people`, `projects` |
| `team.member-added` | A person was put in a team | `team`, `person` |
| `team.member-removed` | A person was taken out of a team | `team`, `person` |
| `project.member-role-changed` | A person was given a role of their own on a project, or lost it | `from`, `to` |
| `project.team-role-changed` | A team was given a role on a project, or lost it | `team`, `from`, `to` |
| `project.created` | A project was added | `slug` |
| `project.changed` | A project's name, repository or default branch changed | `slug`, `fields` |
| `project.archived` | A project was archived | `slug` |
| `project.restored` | A project was restored | `slug` |
| `trust-binding.saved` | A trust binding was added or replaced | `binding`, `repositoryId` |
| `trust-binding.removed` | A trust binding was taken away | `binding`, `repositoryId` |
| `rules.changed` | A project's rule was set, changed or turned off | `resolveAfterRunsFrom`, `resolveAfterRunsTo` |
| `triage-settings.changed` | The days a decision holds changed | `notExploitableDaysFrom`, `notExploitableDaysTo`, `suppressionDaysFrom`, `suppressionDaysTo` |
| `run.received` | A result was uploaded or submitted | `run`, `sha256`, `provenance`, `status`, `view`, `binding` |
| `rules.applied` | Rules decided findings after a run was read | `run`, `resolved`, `reopened`, `unsuppressed` |
| `decision.recorded` | A person decided a finding, alone or in a batch | `finding`, `axis`, `from`, `to`, `reason`, `expires`, `batch` |
| `match.confirmed` | A person said that a finding is an older one | `finding`, `other` |
| `match.split` | A person said that a finding is not an older one | `finding`, `other` |
| `label.answered` | A person [labelled a finding blind](../20-using/34-blind-labels-and-exports.md), or changed their mind after | `finding`, `stage` |
| `export.made` | A person took [a project's findings](../20-using/34-blind-labels-and-exports.md#exporting-the-findings-of-a-project), or [its labels](../20-using/34-blind-labels-and-exports.md#exporting-the-labels-for-quorum-bench), out of the platform as a file. `format` is `sarif` or `bench-cases`. `suppressed` says of the first whether the findings people set aside are in it, `split` says of the second which of its two files it is, and `sha256` is the file's | `format`, `suppressed`, `split`, `results`, `leftOut`, `sha256` |
| `device-sign-in.allowed` | A person allowed the sign-in of a terminal | |
| `device-sign-in.denied` | A person denied the sign-in of a terminal | |

- **A key is left out when it has nothing to say:** `acr` and `amr` when the provider gives neither, `expires` for a decision that holds until another, `bootstrap` for a role that a person gave.
- **`from` and `to`** are a role, or `none`, and for a decision what the finding's axis said and says now.
- **The object is named by its id,** and a run and a finding by their number in the entry's project.
- **A label's entry does not say what was answered:** nobody is shown another person's label, an admin included.
- **A list is one text,** its items joined by a space: `fields` is `name repository`.
- **The platform acts by itself** when it makes the first admin that the deployment names, and when it gives the local admin their role.
- **What rules decide is counted in one entry a run,** and each decision is on its finding's page.

**What it leaves to the log, on purpose:** what people read on the pages and through the API, but for a file they export; a sign-in or a request that was refused, which has no act to be written with and which anyone could send to fill the trail; a session that ended by itself; a stored result that was refused when it was read; and the exchange of a CI job's token, since the run it was for names its binding.

## The Audit log page

An admin of the organization reads the trail on `Audit log`, at `/settings/audit`, in the bar outside a project; any other role that opens the address is told which role can. The page holds, from the top:

- **What the last check found:** `The chain holds`, with how many entries it read and when and, of two entries or more, `Each one seals the entry before it.`, or `The chain is broken at entry 812`, with why, or `Not checked yet`. It is the platform's own check, and the entries are listed whatever it found.
- **Two filters,** read as one sentence, `Show everything on every project`: by what was done (`roles and teams`, `projects and settings`, `decisions`, `labels`, `runs`, `exports` or `sign-ins`) and by project. Both are in the address, `/settings/audit?what=roles&project=example`, so a filtered log is a link to send.
- **The entries,** newest first, 50 at a time, by day in the reader's own time zone, `Today`, `Yesterday` and then the date, on a line that joins them. Each says its number, who and what they did in one sentence, the project or the organization it was done on, and when: how long ago for an entry of today, else the hour, with the whole time in the element's title. A run and a finding lead to their pages. Where a filter leaves entries out, the line between two rings is dashed.
- **The entry where the chain breaks,** when it is listed, has a filled ring in the colour of danger, the line stopped short of it on both sides, and the words `the chain breaks here`. Its own time may be what was altered, so it moves no day: it stands under the day the list had reached, or, when it is the newest listed, under its own day or the next entry's, whichever is later. No entry stands under a day past today. Its row still says its time.
- **Entries that are missing** have no row to mark. With no filter on, the line is broken where they were, in the colour of danger, and stops short of the rings: between the two entries around them, over the newest one when the newest were cut off, or under the oldest one, once every entry is read, when the oldest were. The page then does not say that the trail starts there. The sentence above says at which number.

A name is the one the person, the team or the project has today, since an entry holds an id alone; a team that was deleted is said by the slug it had.

## The hash

An entry's hash is the SHA-256 of its canonical JSON, written as [RFC 8785](https://www.rfc-editor.org/rfc/rfc8785) says: no space, the keys in order, and one way to write each string. It has exactly nine members: `v`, which is 1, `seq`, `at` in UTC with six decimals, `actor`, `action`, `object`, `project`, `detail` and `prev`, the hash of the entry before in lower-case hexadecimal digits. An id that is none is `null`.

This is a first entry, by a person who made another an admin:

```text
{"action":"member.role-changed","actor":{"id":"0b8f6a52-7f0e-4c1a-9a55-3f6d2b1c4e70","type":"person"},"at":"2026-01-02T03:04:05.000006Z","detail":{"from":"viewer","to":"admin"},"object":{"id":"7c1d2e3f-4a5b-4c6d-8e7f-901a2b3c4d5e","type":"person"},"prev":"0000000000000000000000000000000000000000000000000000000000000000","project":null,"seq":1,"v":1}
```

It hashes to `420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d`, which the second entry holds as its `prev`:

```text
{"action":"rules.applied","actor":{"id":null,"type":"rule"},"at":"2026-01-02T03:05:00.000000Z","detail":{"reopened":0,"resolved":3,"run":12,"unsuppressed":0},"object":{"id":"12","type":"run"},"prev":"420fcb17d34cbac35be9976da3bb61548755e19dc64ec974847c449cd76bb64d","project":"5f0c9d1e-2b3a-4d5c-8f6e-7a8b9c0d1e2f","seq":2,"v":1}
```

The second hashes to `478f48e107674d1a6b3dff5bec0e6149addc02edcb5b181d05e6aadd8dc2ddfc`. A line's end is no part of what is hashed.

## The daily check

The platform reads the chain from its first entry and computes every hash again when it starts, and then once a day: a check is due when the last one is 24 hours old, which each server looks at every ten minutes, and one server makes it, whatever their number. No act waits for a check. It reads 100,000 entries in under a second.

What it finds is kept in the table `audit_checks`, and is said in five places:

- **[The Audit log page](#the-audit-log-page),** above the entries.
- **The platform page and the start log,** in [their line `audit`](./10-the-boundary.md#runner-key-custody-and-audit).
- **The log,** as an error, `the audit trail's chain is broken`, with the `entry` and `why`, once for each check that finds it so.
- **The metrics,** on every server: `quorum_platform_audit_chain_broken`, 1 when the last check found the chain broken, and `quorum_platform_audit_checked_timestamp_seconds`, when that was, 0 before the first. An alert on the second catches a check that no longer runs.
- **The API:** `GET /v1/audit` answers it as `check`, beside [the entries](../95-reference/10-api.md#the-routes-so-far).

A check compares the chain with where the last check that found it whole ended, too. That is how it sees that the last entries are gone, or that one was changed and every hash after it computed again: each of the two leaves a chain that holds by itself.

## When the chain is broken

A check stops at the first entry that does not hold, and says its number and one word:

| Word | What is there |
| --- | --- |
| `changed` | The entry is not what was recorded: its hash is not its content's, or an earlier check read another hash at that number |
| `unlinked` | The entry does not follow the one before it, which was changed with its own hash computed again |
| `missing` | There is no entry of that number: it was deleted, or the chain now ends before an entry that an earlier check read |

**Nothing stops.** The platform goes on, and the trail takes the acts that follow: refusing them would let whoever broke the chain stop the platform.

**What broke it had the database's own access,** since the role the platform connects as can neither change nor delete an entry. Find who held the owner's credentials, and compare the table `audit_entries` with a backup from before the last check that held, whose date is in `audit_checks`.

**Each check says it again until the rows are what they were.** Putting them back from the backup is what makes the chain hold: a check that found it broken changes nothing of what the next compares. When the last entries were taken away, the acts recorded since took their numbers, and the two cannot both be in the chain: keep a copy of the table before you put the rows back.

## Check it with a tool of your own

Nothing in the chain is secret, so a check needs the entries and a SHA-256. Read the entries with `psql`, as a role that may read the table, with the organization bound as [every read is](../95-reference/20-data-model.md#tenancy):

```bash
psql -qAt "$DATABASE_URL" > trail.jsonl <<'SQL'
do $$ begin perform set_config('app.org', (select org_id::text from deployment), false); end $$;
select json_build_object(
  'entry', json_build_object(
    'v', 1,
    'seq', seq,
    'at', to_char(at at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
    'actor', json_build_object('type', actor_type, 'id', actor_id),
    'action', action,
    'object', json_build_object('type', object_type, 'id', object_id),
    'project', project_id,
    'detail', detail,
    'prev', encode(prev_hash, 'hex')),
  'hash', encode(hash, 'hex'))
from audit_entries order by seq;
SQL
```

Then compute each hash again. Every key is ASCII and every number whole, so Python's own `json` writes the canonical form:

```python
import hashlib
import json

before, number = "0" * 64, 0
for line in open("trail.jsonl", encoding="utf-8"):
    row = json.loads(line)
    entry, number = row["entry"], number + 1
    written = json.dumps(entry, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    if entry["seq"] != number:
        raise SystemExit(f"entry {number} is missing")
    if hashlib.sha256(written.encode()).hexdigest() != row["hash"]:
        raise SystemExit(f"entry {number} is not what was recorded")
    if entry["prev"] != before:
        raise SystemExit(f"entry {number} does not follow the one before it")
    before = row["hash"]
print(f"{number} entries, the chain holds, and its last hash is {before}")
```

Keep the last number and the last hash it prints somewhere the database's owner cannot write. A later chain that holds the same hash at that number holds everything before it unchanged, which is more than the chain can say of itself.

## What it does not bound

**The chain has no key.** Whoever owns the database can rewrite an entry, every hash after it and the checks kept, and the chain then holds. It bounds the application, whose role can only add, and a hand edit that did not compute the rest again.

**What was recorded since the last check can go unseen.** The entries that are left are numbered from 1 and follow one another, so when the last ones are taken away before a check read them, no check says so: a last hash that you kept yourself does. Nor does a check say that the whole database was put back to an earlier day, since the checks kept went back with it.

**It says what was done through the platform,** and nothing of what was done to the database or to the cluster beside it.

## Next

[The ASVS checklist](./50-asvs-checklist.md)
