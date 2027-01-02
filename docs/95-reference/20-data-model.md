# The data model

The platform keeps everything in one PostgreSQL database, 16 or later, whose schema is built by twenty-two migrations embedded in the binary. This page is what those migrations make: the tables, the rule that holds every row of them to one organization, the two roles that connect, and what is kept for later releases.

**Every table forces row-level security, and the role the server connects as owns none of them.** A query that forgets to name its organization reads nothing and writes nothing, whatever the code around it does.

## The tables

Every table but `organizations` holds an `org_id`. Identifiers are `uuid`s from `gen_random_uuid()`, and times are `timestamptz`. A person reads runs and findings by number, so a project keeps the next number of each.

| Migration | Tables | What they hold |
| --- | --- | --- |
| `00001_tenancy` | `organizations`, `deployment`, `principals`, `memberships`, `projects` | The organization, the one row that names it for this deployment, the people who sign in, what each may do to the organization or a project, and the projects |
| `00002_runs_and_findings` | `runs`, `run_files`, `findings`, `occurrences`, `votes` | An uploaded result as its exact bytes beside what was read from them, what each run reviewed of each file, the findings a fingerprint names across runs, the verdicts of each run and the votes behind them |
| `00003_decisions` | `decisions` | Triage records on three axes, lifecycle, judgement and suppression, each following the one it replaces |
| `00004_validations` | `validations` | Empty and read by nothing: see [what is reserved](#what-is-reserved) |
| `00005_sessions` | `sessions`, `logins`, `local_codes` | A sign-in while it lasts: the session, the login that was begun and not finished, and the one-time codes of the single-machine mode, each keyed by the hash of a secret the browser holds |
| `00006_digest_keys` | `run_files` | Keys a file's coverage by the SHA-256 of its profile and of its path, through `text_sha256`, the digest of a text's UTF-8 bytes: a key of the database holds 2704 bytes, and git allows a path of 4 KiB. SHA-256 and not MD5, which a PostgreSQL whose OpenSSL runs in FIPS mode refuses. A read of a file's coverage compares the profile and the path themselves too, so two of one digest read as a file the run did not cover, never as each other |
| `00007_profile_facts` | `runs`, `run_files` | What a run says of each of its profiles that makes its silence about a finding no evidence, and the reason of the gap that names a file, both read once when the run is read, so that a finding's history reads no run's `meta`: [runs and history](../20-using/20-runs-and-history.md#the-history-line) |
| `00008_finding_state` | The view `finding_state`, `effective_judgement`, `age_days`, `run_gaps` | What a finding is now, defined once for the queue and the dashboards' counts, and two indexes the dashboards' queries were measured to need: [what a finding is now](#what-a-finding-is-now) |
| `00009_project_archive` | `projects` | When a project was archived and by whom, two columns that are both set or both null, kept by a check: an archived project takes no new result, and the organization's totals leave it out. No table and no grant: the app's role already updates the row, and [the boundary](../30-security/10-the-boundary.md) says what is refused |
| `00010_decision_batch` | `decisions` | `batch`, the id of the batch a decision was recorded in with others by one request, and none for a decision made on its own: a batch's size is the count of the rows that hold its id, read with each decision, and the dashboards' median time to decide reads the decisions of no batch, since nobody was shown a batch's decisions one at a time. A partial index serves the count. The table keeps its grants, `select` and `insert`, and its forced row-level security |
| `00011_ci_trust` | `trust_bindings`, `submit_tokens`, `runs` | What a project trusts of a CI system, and the tokens that trust is traded for. A trust binding names one workflow of one repository and the events it may run on, one to four of `push`, `pull_request`, `workflow_dispatch` and `schedule`: `pull_request_target`, which runs with the base repository's secrets on a pull request from a fork, is refused by a check. The repository is held by its numeric ids as well as its name, since a name can be taken by someone else. A submit token is kept as its SHA-256, names a binding or a person and never both, and ends at `expires_at`; the subject id of an issuer's token is unique per issuer, so a token exchanged once cannot be exchanged again, and a binding's token must carry both its issuer and its subject id, since a null would sit outside that key. An issuer is at most 512 bytes and a subject id 256, so that no value overflows an entry of the key. A token names its binding by the binding's id and its own project together, so a token of one project cannot name the binding of another, and a binding that still has tokens is not deleted until they are: nothing cascades. `runs.claims` keeps what the issuer's token said of the job that submitted a run, and is null for any other run. Both tables force row-level security, with the `tenant` policy |
| `00012_device_sign_ins` | `device_logins` | A sign-in that a terminal began and a person has yet to allow, as RFC 8628 writes it. The device code and the user code are kept as their SHA-256 and never as a code: the device hash is unique, and the user hash is unique among a project's sign-ins that wait, so that two terminals at one project are never told apart by one code, and a code is free again once its sign-in is decided. The state, `pending`, `allowed`, `denied` or `used`, moves one way, and a check says that a sign-in waits with no person and no decision time, and is decided with both, the person who allowed it. A sign-in ends at `expires_at`, 10 minutes after it began; `interval_s`, 5 seconds and longer for a terminal that polled too soon, and `last_poll_at` keep the terminal to its interval. A sign-in that ended is kept for an hour and deleted. The table forces row-level security, with the `tenant` policy |
| `00013_match_proposals` | `match_proposals`, `findings` | A question the platform asks when a run's read makes a finding that may be one an edit moved. `finding_id` is the new finding, `candidate_id` the older finding it may be, and `run_id` the run whose read made it; a finding has one proposal, a pair of findings has one, and a check keeps a finding from being proposed as itself. The state, `pending`, `confirmed`, `split` or `superseded`, says whether a person answered, and `decided_by`, `decided_at` and `decision_ms` say who, when and how long they took. A proposal copies nothing: the new finding is undecided and unsuppressed whatever the older one is. `findings` gains `merged_into` and `merged_at`, the finding a confirm merged this one into and when, and a check keeps a finding from being merged into itself. A finding that is merged is an alias, and it is merged into a finding that is merged into none: a confirm moves the aliases of the finding it merges to the one it merges into. An index of `candidate_id`, `match_proposals_by_candidate`, finds the proposals that name a finding as the one it may be. The app's role already updates the table, so the columns have no grant of their own. The view `finding_state` is made again, with `merged_into` and the same options: for a finding whose last run is one that an alias found, it reads the alias's occurrence of that run, since no occurrence moves, and looks for the alias in the finding's last run alone. The new table forces row-level security, with the `tenant` policy |
| `00014_findings_coarse_index` | `findings` | Two indexes of the findings. The first is of a project's findings by their coarse key, their profile, file, category and function, each by its SHA-256 as `00006_digest_keys` keys a file's coverage: a key of the database holds 2704 bytes, and a path of 4 KiB is past it. Findings with no function are left out, since profile, file and category alone match any two findings of a file. The second, `findings_by_merged_into`, is a partial index of the findings that are merged, which finds a finding's aliases. Both are built concurrently, so that no upload waits for the build, which is why this migration runs in no transaction; a build that failed leaves an index of the name that no query reads, and the migration drops it before it builds again. `00022_finding_state_by_key` drops the first again |
| `00015_triage_rules` | `org_settings`, `lifecycle_rules`, `finding_state`, `effective_suppression` | The organization's expiries and the rule that resolves a finding. `org_settings` is one row for the organization, `not_exploitable_days` and `suppression_days`, each 1 to 3,650 and 180 by default, with who saved them and when: an organization that never saved them has no row and the defaults, which [the platform page](../20-using/40-configuration.md#where-each-setting-is-shown) sets. A decision keeps the time it expires at, taken from the days when it was recorded, so a change reaches no decision made before it. `lifecycle_rules` is a project's rule to resolve a finding that complete runs on the default branch no longer see, `resolve_after_runs`, 2 to 20 of them, one for each project, with who set it and when. A decision the rule makes has `decider_type` `rule` and the rule's id as its `decider_id`, and keeps what it relied on as its evidence: `{ "after", "branch", "absences": [{ "run", "file" }] }` for a resolving, and `{ "foundIn" }` for the reopening that follows a finding found again ([a rule that resolves](../20-using/10-the-queue-and-triage.md#a-rule-that-resolves)). Both force row-level security with the `tenant` policy; the app's role selects, inserts and updates the first, and also deletes the second. The view `finding_state` is made again with the four columns of a finding's suppression after the lifecycle's: `suppression_id`, `suppression_value` (`none` for a finding no one suppressed), `suppression_expires_at` and `suppression_trigger`, read from the suppression decision no other follows as the judgement and the lifecycle are, and with the rest of the view as `00013_match_proposals` left it. `effective_suppression(value, expires_at, at)` reads a suppression whose time has come as `none` at the time the caller names, as `effective_judgement` does for a judgement |
| `00016_device_start` | `device_logins` | A sign-in begun for a project that does not exist, or that is archived, is kept with no project, since the start answers every caller alike: `project_id` holds null for it, and a check, `device_logins_decided_at_a_project`, says that such a sign-in is never decided. It waits, ends and is deleted as any other. The rollback deletes the sign-ins of no project |
| `00017_teams` | `teams`, `team_projects`, `memberships` | Roles on one project. A team has a slug, unique in the organization, and a name, and `team_projects` is the role it gives its people on a project, one for each team and project, which goes with the team. A person is in a team by a row of `memberships` whose object is the `team` and whose relation is `member`, and a check holds the two together: no one is a `member` of anything else, and no one holds a role on a team. A person's own role on a project is a row whose object is the `project`. Both new tables force row-level security with the `tenant` policy. The rollback deletes the members of the teams with the teams |
| `00018_audit_trail` | `audit_entries`, `audit_checks` | The organization's audit trail, one chain: each entry has a number, `seq`, from 1 with no gap, who acted, what was done to what, a `detail` of codes, ids and numbers, the hash of the entry before it and its own ([the audit trail](../30-security/40-the-audit-trail.md) says how a hash is made and checked). An entry refers to no person, binding or project by a foreign key, so that the trail outlives what it names, and a check holds that a person and a CI job have an id and that a rule and the platform have none. `audit_checks` holds what [each check of the chain](../30-security/40-the-audit-trail.md#the-daily-check) found: the number and the hash of the last entry that held, and the first that did not with why, `changed`, `unlinked` or `missing`, both set or both null. Both force row-level security with the `tenant` policy. The rollback deletes the trail |
| `00019_step_up` | `sessions`, `logins` | How recent a sign-in is. `sessions` gains `auth_at`, when the person signed in, by the provider's word or as the code of one machine was typed: a session begun before it, or whose provider does not say, holds none, and its person signs in again before they [change who can do what](../30-security/30-sign-in.md#confirming-it-is-you). `logins` gains `step_up_person` and `step_up_session`, whom a sign-in begun to confirm a person must be of and the hash of the session it ends, both set or both null. The rollback drops the three columns |
| `00020_label_answers` | `label_answers` | What a person said of a finding's claim [before the platform showed them the verdict](../20-using/34-blind-labels-and-exports.md), `blind`, and what they said once after, `revised`: `true`, `false`, `not-exploitable` or `unsure`, with how long they took. A row names the finding and the occurrence whose claim the person read, one for each finding, person and stage, and is never changed. It forces row-level security with the `tenant` policy. The rollback deletes the labels |
| `00021_folder_of` | `folder_of` | The folder a file sits in: what a path holds before its last slash, `.` for a file at the repository's root and `/` for one whose only slash begins its path, so it is never empty. The open findings of a project are counted by it, and the queue's [`folder` word](../20-using/10-the-queue-and-triage.md#the-queue) compares a finding with it, so that a count and its list cannot disagree. It reads no table, is `immutable` and `parallel safe`, and has no grant of its own, as the functions of `00008_finding_state` have none |
| `00022_finding_state_by_key` | `finding_state`, `findings` | The view `finding_state` is replaced, with the columns, the rows, the options and the grant it had, so that the three decisions of a finding are each looked up by their keys whatever the statistics say: [what a finding is now](#what-a-finding-is-now). `findings_by_coarse_key` is dropped: under row-level security a condition on a digest is never an index condition, so it served no search, and each finding written paid for it. Like `00014_findings_coarse_index`, it runs in no transaction: the index is dropped concurrently and the view replaced after it, so that nothing holds off the findings while the view is asked for. Uploads and pages go on beside it, but for the reads of the view, which wait while its replacement waits for those in hand. The rollback builds the index again, concurrently, and makes the view of `00015_triage_rules` again. One that is stopped half way is run again by hand, with the same `migrate down-to 21`: the version is still 22 until it ends, so a plain `migrate` sees nothing to mend |

Each migration has its `-- +goose Down`, which drops what it made. A down migration is run by hand and never by the platform.

## What a finding is now

`finding_state` is a view, one row for each finding: the finding, its last occurrence (the one of the run numbered `last_run`), the judgement, the lifecycle and the suppression that no later decision follows, with the ids of those decisions, `lifecycle` read as `open` and `suppression_value` as `none` where none was made. The queue, the summary of a project and every count of the dashboards read it and nothing else for what a finding is, so that a count and the list that shows it agree by construction. A finding that a confirm merged into another, an alias, is a row of the view with `merged_into` set, which every list and every count leaves out by asking for `merged_into is null`, and which its own page reads by its number. Four small functions go with it: `effective_judgement(value, expires_at, at)`, which reads a not exploitable judgement whose time has come as `undecided` at the time the caller names, `effective_suppression(value, expires_at, at)`, which reads a suppression whose time has come as `none` the same way, `age_days(first_seen, at)`, whole days and never below none, and `run_gaps(meta)`, how many gaps a run's result lists.

**Each finding's decisions are looked up by their keys.** On each axis the view reads the finding's decisions by the index of a finding's decisions, and asks of each, by the key of the decision that follows another, whether one follows it. Each of the two is a subquery the planner cannot fold into a join of its choosing (`offset 0`): left to choose, it reads every decision once for each finding when it believes the decisions are few, as it may just after a batch or a rule wrote thousands, before they are analyzed, and a read of the view then takes the square of what it reads. Tests read the plan, on rows never analyzed and on statistics that say the decisions are few.

**The view is `security_invoker`.** A view runs with the rights of its owner unless told otherwise, and the owner is no tenant: with the option the view reads each table with the caller's rights, so the tables' forced row-level security applies to every row it returns. A view cannot enable row-level security itself, and this option is its hold. A test reads the catalog, fails on a view that lacks the option or an `org_id`, and queries every view as the tenancy suite queries every table: with no organization bound it reads zero rows, and another organization's rows are invisible.

## Tenancy

A transaction names the organization it works for before it reads or writes anything:

```sql
select set_config('app.org', '<the organization's id>', true)
```

The third argument makes the setting last for that transaction alone, so the next transaction on the same connection starts with none. `app_org()` reads the setting, and is null when there is none.

| Table | Policy | Reads and writes |
| --- | --- | --- |
| Every table with an `org_id` | `tenant`, for all commands | Rows where `org_id = app_org()` |
| `organizations` | `tenant`, for all commands | The row where `id = app_org()` |
| `deployment` | `deployment_read`, for select | Its one row, to anyone: it names the organization and holds no tenant data |
| `deployment` | `deployment_insert`, for insert | A row whose `org_id = app_org()`, which only the migrator may write |

A comparison with null is never true, so a transaction that bound nothing finds no row and may write none: the policies fail closed. `FORCE ROW LEVEL SECURITY` is on for every table, which is what makes the policies bind the role that owns the tables too, as the migrator is bound when it writes the organization.

A test reads the database's own catalog and fails when a table has no policy of this shape, so a table added later cannot be forgotten. Goose's version table, `goose_db_version`, is the one table without a policy: it holds no tenant data.

## The two roles

| Role | Owns | Used by | Attributes |
| --- | --- | --- | --- |
| `quorum_platform` | The schema and every table | `quorum-platform migrate`, and nothing else | No superuser, no `BYPASSRLS`, may create databases, as the owner a CloudNativePG cluster makes |
| `quorum_platform_app` | Nothing | `quorum-platform serve` | No superuser, no `BYPASSRLS` |

The app's role is the only one the server holds a password for. The migrator's credentials are given to the migration alone, on a cluster to the init container of each pod.

What the app's role may do is what each table's migration grants it, and no more:

| Grant | Tables |
| --- | --- |
| select, insert, update | `principals`, `projects`, `runs`, `findings`, `match_proposals` |
| select, insert, update, delete | `memberships`, `teams`, `team_projects`, `sessions`, `local_codes`, `trust_bindings`, `device_logins` |
| select, insert, delete | `logins`, `submit_tokens` |
| select, insert | `run_files`, `occurrences`, `votes`, `decisions`, `audit_entries`, `audit_checks`, `label_answers` |
| select | `organizations`, `deployment`, `validations`, and goose's version table |

One grant is by column: the app's role may also update `submit_tokens.expires_at`, and no other column of a token. It is how a trust binding that is changed ends its tokens and keeps what each recorded, so that the issuer's token a submit token was exchanged for cannot be exchanged again.

**Decisions are append-only by grant.** The app's role can insert and read a decision and can neither update nor delete one, and a decision that changes is a new row that names the one it replaces. A decision is replaced by one decision at most, and an axis of a finding has one first decision, so two people who decide the same finding at once cannot both follow the same one: the second insert writes nothing, and the API answers it with the decision that won. What replaces a decision is read from the decision that names it, and no column holds it. [The queue and triage](../20-using/10-the-queue-and-triage.md#two-people-deciding-at-once) says what the person sees.

**The audit trail is append-only by grant too.** The app's role can read an entry and insert one, and can neither update, delete nor truncate. Whoever inserts one holds a lock of the organization's from there to the end of the transaction, `pg_advisory_xact_lock`, so that two acts at once, on one replica or two, take two numbers one after the other.

Goose's version table is readable so that `/readyz` can tell which schema it serves, and is not writable: the app cannot move the version it reads.

**The server refuses a connection that owns a table, that has `BYPASSRLS` or that is a superuser, or that can become one,** since the policies would stand and none of them would apply. A role that is a member of such a role can become it with `SET ROLE`, whether it inherits that role's rights (`NOINHERIT`, or a membership granted `WITH INHERIT FALSE`) or not, so a membership is refused too. The server says so before it binds a port, and exits with code 2:

```text
QUORUM_PLATFORM_DATABASE_URL: the platform connects as quorum_platform, which owns its tables, so row-level security does not bind it: serve with a role that owns none (the chart's database.app)
```

A role that is only a member says what it can become, `which can become a role that owns its tables`, or `which can become a superuser or a role with BYPASSRLS`.

## The one door

`internal/store` is the only package that opens a transaction. `WithOrg` runs a function in a transaction bound to the deployment's organization, commits it when the function returns no error and rolls it back otherwise; `WithOrgRead` does the same in a read-only transaction. The pool of connections is not exported, so no tenant query runs outside the two. The organization is read from the `deployment` row when the server starts, and the server refuses a database that holds none: `the database names no organization yet: run quorum-platform migrate as the database's owner, then serve`.

**A server holds at most 16 connections**, whatever the machine's processors, so that two servers and the migrator fit in a database's connections, and a burst of slow requests waits for a connection rather than taking more. An operator who knows better names `pool_max_conns` in `QUORUM_PLATFORM_DATABASE_URL`, as pgx reads it, and that number holds instead.

## Migrations

```bash
quorum-platform migrate                    # the schema to this build's, and the organization
quorum-platform migrate down-to <version>  # by hand: back to a version, 0 for none
```

```text
migrated the database from 0 to 22; organization default
```

`migrate` is run with the owner's credentials, once, before the server: on a cluster in an init container of each pod, under Compose in a one-shot service. It takes a lock the database holds for as long as it runs, so two pods that start together migrate once, and the second finds nothing left to do and says `the database is already at 22; organization default`. It writes the organization, named by `QUORUM_PLATFORM_ORGANIZATION`, and the `deployment` row when there are none, with the organization bound in the same transaction, and renames the organization when the setting changed.

A database that does not answer is waited for, every second, for five minutes. After that `migrate` exits with code 1:

```text
the database at db.example.com:5432 did not answer for 5m: check database.* in the chart's values
```

It refuses what a migration cannot do, naming the fix:

| Refusal | Because |
| --- | --- |
| `the role quorum_platform_app does not exist yet: create it (the chart's CloudNativePG values do), then the migration runs again` | The grants name a role that must exist first |
| `the role quorum_platform_app cannot create in the schema public: run migrate as the database's owner (the chart's database.owner)` | It was given the app's credentials |

### What `/readyz` says of the database

The server looks at the database every five seconds, and `/readyz` answers 503 with the reason after `not ready: `:

| Reason | When |
| --- | --- |
| `the database did not answer` | The database cannot be reached, or does not answer within three seconds. It is ready again as soon as it answers |
| `the database's schema 0021 is older than this binary's 0022: run quorum-platform migrate` | The migration was not run |
| `the database's schema 0023 is newer than this binary's 0022: roll the platform forward` | The platform was rolled back and the schema was not: a rollback never serves a schema it does not know |

The words keep to the kind of failure. What the database said, a timeout, a refused connection or a grant that was taken away, is in the log, on the record that says the database is not ready, under `cause`.

The database's reason is one of several: in the OIDC mode the identity provider has its own, `the OIDC issuer did not answer`, and one coming back never clears the other's. While both hold, `/readyz` names each, the database's first, joined by `; `:

```text
not ready: the database did not answer; the OIDC issuer did not answer
```

At its start the platform waits for a database that does not answer, a minute unless `QUORUM_PLATFORM_DATABASE_WAIT` says otherwise. `/livez` answers `ok` meanwhile, and `/readyz` says `not ready: the database did not answer; the platform is starting`. When the wait is over, `serve` ends with an error that says how long it waited and what it was told.

## What the start log says

One line, in the order of the other choices, says how the platform is connected, after `database: `, as the platform page draws it ([the boundary](../30-security/10-the-boundary.md#database)):

```text
PostgreSQL 18.7, row-level security forced on 26 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS verified
```

The last word is `verified` when the connection is encrypted and the server's certificate is checked (`sslmode=verify-full` or `verify-ca`), `used, not verified` when it is encrypted and not checked, and `not used` when it is neither. A record beside it names the organization the server serves.

## What is reserved

**`validations` is empty, and nothing reads it.** Nothing in this release runs a proof of a finding in a sandbox, so nothing writes a validation, and the finding page says "not validated". The table is keyed by the result's digest and the finding's fingerprint, so a validation would land without a migration of what people already use, and the app's role may only read the table.

This release has no table for run events or the keys of the runners, and nothing in it needs a column of theirs.
