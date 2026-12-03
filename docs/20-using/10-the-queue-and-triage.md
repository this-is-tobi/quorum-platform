# The queue and triage

A project's findings are a queue a person works through, and every decision a person makes of one is kept as a record that is added and never changed. This page is how the queue is read and filtered, what a finding's page holds, the two axes a decision is on and what each code means, when a judgement expires, what happens when two people decide at once, and what a decision keeps: the occurrence of the run its person names, the one they were shown, or the finding's last occurrence when they name none. The queue and the page are answered by the API, which this page names; the views that draw them arrive with the web app's pages.

## The queue

`GET /v1/projects/{project}/findings` answers the project's findings, one row each, as the finding's **last occurrence** says: the verdict of the latest run that found it. A row holds:

- **Its number**, its profile, its file and line, its rule when one, and its summary, as the last run wrote them.
- **Its level**: the confidence of a kept finding, `high`, `medium` or `low`. An unreviewed or a discarded finding has none.
- **Its list**: `kept`, `unreviewed` or `discarded`.
- **Its votes**: how many kept it and how many were cast, then, for a kept finding, the lenses that rejected it, then the votes that gave no answer, each with the lens and quorum's word for why, `timeout` or `http`, with the status the provider answered when there was one. The lenses are the finding's own profile's: a security finding's votes are `reachability`, `impact` and `defenses`, a code review's are `real`, `introduced` and `consequential`.
- **Its judgement and its lifecycle**, which people decided, below, each with the id of the decision that holds it, `judgementDecision` and `lifecycleDecision`, absent while an axis has none.
- **Its run**, `run`: the number of the run whose occurrence the row shows, the last run that found the finding.

The two ids and the run are what a decision made from a row sends, as `follows` and `run`, so that a person who decides from the queue follows the decision they saw and is shown the occurrence they saw, [as a decision says](#a-decision).

The order is the order to read in: the high findings first, then the medium, then the low, then the unreviewed, then the discarded; and within each, the finding a run saw most recently first. A finding that two runs saw is placed by the later one.

### The filter

The filter is one line of words, sent as `q` exactly as the person typed it. The platform parses it, so that every client reads it the same way. A word is a filter, `status:open`, or free text.

| Word | Takes | When left out | Keeps |
| --- | --- | --- | --- |
| `status` | `open`, `resolved` or `all` | `open` | Findings whose lifecycle is that |
| `judgement` | `undecided`, `true`, `false`, `not-exploitable` or `all` | `undecided` | Findings whose judgement reads as that now: a not exploitable judgement that expired reads as undecided |
| `profile` | A profile's id, or `all` | `all` | Findings of that profile |
| `list` | `kept`, `discarded`, `unreviewed` or `all` | The kept and the unreviewed | Findings whose last occurrence is in that list |
| `file` | Part of a file's path | Every file | Findings whose file holds it, in any case |
| Free text | Any other word | None | Findings that each word is in the file, the category, the rule, the function or the summary of, in any case |

With no filter the queue is the open findings nobody judged, of every profile, kept or unreviewed: `status:open  judgement:undecided  profile:all`. A word that is neither of the five, `colour:red`, is answered 422 `filter.unknown`, `Unknown filter colour: use status, judgement, profile, list or file.`, and a value a word does not take, `status:closed`, is answered 422 `filter.invalid`, `Filter status takes open, resolved or all.` A filter said twice is the last one said. A line that holds the character U+0000 or bytes that are no text is answered 422 `filter.invalid`, `The filter line may not hold U+0000 or bytes that are no text.`, since each word is handed to the database as text. A word is a filter when it is a name made of letters, digits, underscores and hyphens, a colon and a value, so a word that has a path before its colon, `src/a.ts:12`, is free text, and a name the platform does not know before a colon is the unknown filter above.

### What it says under the table

The answer holds, besides the rows:

- **`shown`**, how many findings the filter keeps, over every page, and **`total`**, how many the project holds.
- **`discardedHidden`**, how many discarded findings the filter hides: those that the rest of the filter keeps and the `list` it asks for leaves out. Discarded findings are hidden unless asked for, and counted, so that a person who sees none knows that some are there; unreviewed findings are never hidden by default.
- **`lastRun`**, the latest run that was read, with its number, its `view` (`full` or `public`) and the commit its diff ended at, `head`, when the diff was a range of commits. It is absent until a run was read.

### Pages

A page holds at most `limit` rows, 50 by default and 200 at most. When another page follows, `next` is its cursor, which `cursor` sends back. A cursor is a place in the order, not a count of the rows before it, so a decision made between two pages never moves a row past the person: a finding resolved on the first page leaves the queue, and the second page begins at the row that followed it. A cursor that is none of the ones a page gave, which includes one that names a time the database cannot keep, is answered 422 `request.invalid`.

## The finding's page

`GET /v1/projects/{project}/findings/{finding}` answers one finding by its number:

- **What it is**: its number, profile, category, fingerprint and function, the first and last run that found it, and in how many runs.
- **Its last occurrence**, as it was stored: the verdict's line and the line it cited before it moved to its quote, its summary, its evidence and the row of it that counts, whether the quote matched, who found it, its test coverage, its votes with their reasoning, and its related code. With it, **its run's** number, view and `head`, `failOn`, the level at which the finding's profile fails a run, and the run's related-code summary.
- **Its judgement and its lifecycle** as they read now.
- **Its decisions**, the newest first, each with the one it follows and the one that follows it.
- **Its history**, what each run that ran its profile says of it, as [runs and history](./20-runs-and-history.md#the-history-line) describes.

## Two axes

A person decides a finding on two axes. Each is its own chain of decisions, and what holds an axis now is the last decision of its chain.

### The judgement

The judgement says whether the finding is a real problem. It is `undecided` until a person decides.

| Value | Reason | What it says |
| --- | --- | --- |
| `undecided` | None | The judgement was set back. It is also what a finding reads as before anyone decides |
| `true` | None | The finding is a real problem |
| `false` | `wrong-claim` | The code does not do what the finding says |
| `false` | `checked-elsewhere` | The voters were not shown code that refutes it. The decision names that code: 1 to 16 places, each `path:start-end`, the first line at least 1 and the last not before it |
| `not-exploitable` | `not-in-execute-path` | The code is never run |
| `not-exploitable` | `not-controllable` | No input that an attacker controls reaches it |
| `not-exploitable` | `mitigated` | Something else in the system stops it |

A decision that is none of these is answered 422 `decision.invalid`, whose title is `<field>: <rule>`: `reason: false needs wrong-claim or checked-elsewhere`, `locations: checked-elsewhere needs 1 to 16, each path:start-end`, `reason: not-exploitable needs not-in-execute-path, not-controllable or mitigated`. No other judgement takes a reason, and only `checked-elsewhere` takes places. A third axis, the suppression of a finding, is reserved and is not decided in this version.

### The lifecycle

The lifecycle is `open` until a person resolves the finding, `resolved`, and `open` again when a person reopens it. **A run that does not see a finding never resolves it**: no rule closes a finding after some runs of silence, and a person resolves it by a decision.

### A note

Any decision may carry a note, at most 2,000 characters, which is a person's text and is drawn as text. It may not hold the character U+0000.

## A decision

`POST /v1/projects/{project}/findings/{finding}/decisions` records one. It needs `decisions.write`, which a triager and an admin hold, and a viewer is answered 403 `authz.denied`.

```json
{
  "axis": "judgement",
  "value": "false",
  "reason": "checked-elsewhere",
  "locations": ["src/guard.ts:3-9"],
  "note": "The guard rejects it before the handler runs.",
  "follows": "0b5f6d1e-7c53-4f0e-9c3a-2f6b8d1f4a10",
  "run": 3,
  "elapsedMs": 4200
}
```

The answer is 201 with the decision: its `id`, the `axis`, `value`, `reason`, `locations` and `note`, who made it, `decider.name`, when, `createdAt`, when it expires, `expiresAt`, and the decision it follows, `supersedes`. A decision is made by the person who is signed in, and is dated by the platform. Nothing a decision names can change it afterwards: the platform's role can read a decision and add one, and can neither update nor delete one.

**`follows` is the decision of the axis the person was shown**, or none when they were shown none. A decision follows the one it replaces, so an axis is one chain, and a finding's page says for each decision which decision follows it: `supersededBy`. That is read from the decision that names this one, and nothing writes it.

**`run` is the run whose occurrence of the finding the person was shown**, which the finding's page and the queue's row name. The decision keeps that run's occurrence as its evidence, [below](#what-a-decision-keeps). A run that holds no occurrence of the finding, a number no run has included, is answered 422 `decision.invalid`, `run: the number of a run that holds an occurrence of this finding`. When `run` is left out, the decision keeps the finding's last occurrence at the time it is recorded, which is not what the person saw if a run was read since their page loaded.

**`elapsedMs` is how long the person took**, from the finding's page loading to the decision, measured by the app. It is kept from 0 to 86,400,000 milliseconds: a negative time is kept as 0, and a time over a day as a day.

## When a judgement expires

**A not exploitable judgement holds for 180 days.** The decision says when, `expiresAt`, 180 days after it was made. From then the judgement reads as `undecided`, with `expired: { on }`, and the queue's `judgement:undecided` keeps the finding again, so that a mitigation nobody checked since is looked at again. The expired decision is still the last of its chain, and the next decision follows it. No other judgement expires. The organization's own setting, and never, for an admin, arrive with a later version.

## Two people deciding at once

Two people who open the same finding both see the decision that holds its axis, and each sends a decision that follows it. **One wins.** The other is answered 409 `decision.conflict`, `Someone decided this finding since you opened it.`, and the answer carries `current`, the decision that won, so that the person sees what they lost to and decides again from it:

```json
{
  "type": "about:blank",
  "title": "Someone decided this finding since you opened it.",
  "status": 409,
  "code": "decision.conflict",
  "current": { "id": "...", "axis": "judgement", "value": "false", "reason": "wrong-claim", "decider": { "name": "Tia" } }
}
```

The same answer is for a person whose decision follows none when the axis has one, and for one that follows a decision that was replaced. Nothing is merged: the losing decision is not recorded. The two decisions race on two unique keys of the table, one for each decision that is followed and one for the first decision of an axis, so that the chain of a finding's axis is one line whichever order the requests come in.

## What a decision keeps

A decision keeps the occurrence of the finding it was made on, so that it is read as it was made even when later runs change the finding. That is the occurrence of the run the person named in `run`, which is what their page showed, and, when they named none, the finding's last occurrence at the time the decision was recorded:

- **The run**, its number and the SHA-256 of its result, which names the exact bytes.
- **The occurrence** of that run: its list, line and cited line, its summary, its evidence and the row of it that counts, whether the quote matched, its votes kept and total, its confidence and its function, and its votes, each as the lens, whether it kept, and why it gave no answer.
- **The proof**, `validation`, which is empty in this version: no validator runs on this platform yet.

Beside it, the decision keeps who decided it, a person, when, and how long they took, and, in the finding's page, which decision follows it.

## Next

[Runs and history](./20-runs-and-history.md)
