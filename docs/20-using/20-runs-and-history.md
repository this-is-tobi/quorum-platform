# Runs and history

A result is read once, when it is uploaded, and what it says of each finding is kept beside what earlier results said. This page is how a verdict becomes a finding of the project, what makes two verdicts one finding, what a finding's history says of each run, and why one run that does not see a finding never resolves it.

## A verdict becomes an occurrence

Every verdict of a run, whichever of the three lists it sits in, kept, discarded or unreviewed, is an **occurrence** of the finding of the project that has its fingerprint. When the project has no finding of that fingerprint yet, the verdict makes one, numbered by the project's next number: `#1`, `#2`, and so on, in the order the project meets them. A finding keeps:

- **Its number**, which a person reads it by and which never changes.
- **Its first run and its last run**, the least and the greatest number of the runs that found it, and **how many runs found it**.
- **Its profile, its file and its category**, as the verdict that made it wrote them, and its **function**, the latest one a verdict named: a later verdict that names none leaves the known function, and a run read after a later one never replaces what that later run knew.

Each occurrence keeps its verdict exactly as the result wrote it: the list and the position in it, the verdict's `id`, its `line` and the `citedLine` it moved from, its category and rule, its summary, its evidence and the row of it that counts, whether the quote matched, who found it, its test coverage, its votes kept and total, its confidence, its related code and its function. Its votes are kept in the order the result lists the lenses, each with whether it kept, the reasoning of a full result, and the error or the failure of a vote that gave no answer. A public view holds no reasoning, so none is kept. A number past what a column holds, a line of more than 2,147,483,647, is kept as that largest number: the run's exact bytes keep the number as it was written.

**Run numbers are the order the project received its results**, not the order they were read. A result of a quorum release the platform does not read yet is stored unread and read once the platform is updated, possibly after a later run was read. The finding's first and last run are kept with the least and the greatest, so reading it late never moves them wrongly. A finding is numbered when its first verdict is read.

## The key

**A finding is its fingerprint, within a project.** quorum writes a fingerprint, `<16 hexadecimal characters>:<rank>`, that already holds the profile, the file, the folded category, the code of the row the verdict cites and the rank. The platform adds nothing to it and takes nothing from it: not the line, not the branch, not the commit.

| What changed between two runs | What the platform makes of it |
| --- | --- |
| The finding moved: a push added lines above it, and it is the same code at line 50 instead of 42 | The same fingerprint, so the same finding, with its number and its history. Each occurrence keeps the line its run wrote. |
| The row the finding cites was edited | Another code, so another fingerprint, so a new finding, which the platform [may propose as the older one](./10-the-queue-and-triage.md#a-proposal). The old one stays, and its history goes on: later runs that review the file whole do not see it, and say so. |
| The file was renamed | The file is in the fingerprint, so every finding of it is a new one. |
| Two findings of one hash in one file swapped their ranks | Each takes the other's fingerprint. This version accepts it. |
| Another project holds the same fingerprint | Another finding: a project's findings are its own. |

**A fingerprint a run holds twice is one occurrence of its run,** the first verdict's in the order kept, discarded, unreviewed. quorum does not write two, and a result that holds two is read all the same, never refused for it.

## What the upload says

An upload that reads the result answers, for each profile, what it holds, and of the kept findings how many are new and how many were seen before:

```json
{"profile":"code-review","kept":3,"new":1,"seen":2,"unreviewed":0,"discarded":1}
```

is drawn as a line for the profile: its name, `code-review`, a seat for each of the three findings it kept (a bar for each line once a profile kept more than 14), and `3 kept, 1 new · 2 seen before · 0 unreviewed · 1 discarded`. A kept finding is **new** when this run made its finding, and **seen before** when the project held it already, which another run found, whatever list that run found it in. A result stored unread has no counts until it is read, and the same bytes sent again answer the counts the run was read as.

The list of the runs and the graphs count `new` by the run's number instead: a finding is new in the run whose number is the finding's first, so a run stored for a release the platform did not hold, and read after a later run that made the same finding, is the one that found it first, and the later run counts it as seen before. The upload's answer keeps the counts as the run was read.

The counts are of verdicts: a fingerprint a result holds twice, which quorum does not write, counts twice. A public view's discarded count is the number the view states, which includes the findings it withheld.

## The history line

A finding's history has one item for each run of the project that was read and ran the finding's profile, from the finding's first run on, in the order of the runs' numbers. A run of another profile is not in it, and neither is a run stored unread or refused, which has no coverage to say anything of the file.

An item is one of three:

- **Found.** The run holds a verdict of the finding, and the item says in which list: `#3 found`, `#4 found, discarded`, `#5 found, unreviewed`.
- **Not seen.** The run reviewed the finding's file whole, in the finding's profile, and holds no verdict of it: the file's coverage says `reviewed`, no range of it was left, and no gap of that profile names it; and nothing the run says of the profile makes its silence no evidence, as the first four rows below are. `#6 not seen (src/handler.ts reviewed whole)`.
- **No evidence.** The run holds no verdict of the finding and could not have seen it, or did not review the file whole, so its silence says nothing. The item says why, read in the order of this table, so that what the run says of the whole profile comes before what it says of the file:

| Why | When | The words |
| --- | --- | --- |
| `withheld` | The run is a public view whose profile withheld discarded findings, which the view does not list, so a finding it does not list may be among them | `#12 not seen, the public view withheld discarded findings, so no evidence` |
| `unasked` | The profile asked its finder nothing (`asksNothing`: it requires a rule and the review sent it none), so every file of it reads `reviewed` though no model read it | `#13 not seen, the profile asked its finder nothing, so no evidence` |
| `profile-gap` | A gap of the profile names no file and can drop a finding without placing it in a file, which then still reads `reviewed`: `findings-capped`, `finding-unreadable`, `research-unusable`, `research-failed`, `provider-down`, `request-too-large`, `token-cap`, `review-deadline`, `interrupted`, and any reason the platform does not know, which a release of quorum newer than the platform's may write. For a scanner's finding alone, a gap of a scanner report too: `report-unreadable`, `report-partial` and `issues-capped`, which say nothing of the finder's findings. `binary`, `submodule` and `secret` list their files in `meta.leftOut`, each unreviewed in the coverage with that reason, `too-large` and `reply-cut-off` list their ranges in the coverage, and `vote-failed` names its file, so for each the file's own coverage answers, below. The reason is the first such gap's | `#14 not seen, the run had a gap (<quorum's words for the reason>), so no evidence` |
| `no-report` | The finding is a scanner's, its occurrences citing a scanner's report, and the run read no report of that scanner for the profile, so nothing could give it again. The reason is the scanner's name | `#15 not seen, no <scanner> report was read, so no evidence` |
| `excluded` | The run left the file out of its review | `#7 not seen, src/handler.ts excluded, so no evidence` |
| `partial` | The run reviewed the file in part, or reviewed it and left a range of it | `#8 not seen, src/handler.ts reviewed in part, so no evidence` |
| `absent` | The file is not in the run's coverage of the profile | `#9 not seen, src/handler.ts not in this run, so no evidence` |
| `unreviewed` | The run left the file unreviewed, with quorum's reason for it | `#10 not seen, src/handler.ts left unreviewed (<quorum's words for the reason>), so no evidence` |
| `gap` | A gap of the profile names the file, with quorum's reason for it, the first such gap's | `#11 not seen, src/handler.ts had a gap (<quorum's words for the reason>), so no evidence` |

The reason of an unreviewed file or a gap is quorum's own code for it, `token-cap` or `vote-failed`, as the result writes it, and a person reads the words quorum's pages give it; the reason of `no-report` is the scanner's name, as its report gives it. What the run says of each profile is read once, when the run is read, and kept beside it, so a finding's history never reads a run's whole `meta` again. A whole line reads the items joined with ` · `:

```text
#1 found · #2 found · #3 not seen (src/handler.ts reviewed whole) · #4 not seen, src/handler.ts excluded, so no evidence · #5 not seen, the run had a gap (<quorum's words for findings-capped>), so no evidence
```

A public view that withheld nothing, whose profile states as many discarded findings as the view lists, is read as a full result is: its silence about a file reviewed whole is `not seen`.

## One run that does not see a finding resolves nothing

A review that does not report a finding has not shown the finding is gone. The panel may have missed it, the run may not have looked at the file, or the file may be one a public view says nothing of. So a run that does not see a finding changes nothing of it: its first and last run, its decisions and whether it is resolved stay as they were, and the history says what the run said, `not seen` when it reviewed the file whole and no evidence when it did not.

A finding is resolved by a person's decision, which a person makes from the history, or by the project's rule, when an admin set one: the rule resolves a finding that a number of complete runs on the default branch did not see, one after the other, each of them `not seen` and no other kind of silence. [A rule that resolves](./10-the-queue-and-triage.md#a-rule-that-resolves) says which runs count and what the rule keeps of each.

## The run view

A run's page, `/projects/<project>/runs/<number>`, says what the result says of itself, in the result's own numbers and in words that never change, so that two runs read side by side. A line above its title leads back to `Runs`. Its title says what the run kept, `Run #3 kept 4 findings` (`1 finding`, `no finding`), and the line under it what the run took and left:

```text
It took 7m42s, the panel cast 19 votes, and 2 files were not reviewed whole.
```

Each part is said only when the result says it: a public view holds no votes, and no file is said when none was left. The files counted are those reviewed in part, left unreviewed or named by a gap; one the operator left out of the review is their choice and not among them, and is told under `Left out` and in what the run covered. `Findings of this run` opens the queue at the findings of this run, whatever their status or judgement, and `Download` saves the exact bytes it was uploaded as.

Under them are three boxes, in the order a result travels, across the page from 940 px and one under another before that:

| Box | What it says |
| --- | --- |
| Who sent it | `Uploaded by Ada` for an upload, a claim of the person who made it and not a proof of the code (the run keeps its provenance, `upload`, and the uploader). `Run by a runner`. Or `Sent by CI`, with what the job claimed |
| `Stored` | When the platform received it, the release of quorum that wrote it, whether it is a full result or a public view, and where its diff came from |
| What became of it | `Read whole`, or `Read, with 3 gaps`, a gap being work the review could not finish, with how long the platform took to read it |

A result a CI job submitted with a submit token is a claim of that job as much, and its first box says so in three lines, with a note under the boxes:

```text
acme/payments, review.yml
pull request 42, commit 3333333
run 1234 attempt 1 on github.com
What CI says it ran: the platform checked which job submitted, not what it ran.
```

The run keeps its provenance, `ci`, and the claims the forge's token made of the job, which [the API](../95-reference/10-api.md) shows, and no uploader, since no person of the platform sent it. [Results from CI](./25-results-from-ci.md#what-a-run-from-ci-shows) says what each part of the lines is and where their links go.

**What each profile found** is a table, a row for each profile:

| Column | What it says |
| --- | --- |
| `Profile` | The profile's name |
| `Research` | `<n> parts · <m> listed`: how many parts the research split the review into, and how many findings they listed. A public view has no research to say, and says `withheld` |
| `Panel` | `<v> votes`: every vote the panel cast on the findings of the profile, those it discarded and those left unreviewed included, a vote that gave no answer too |
| `Kept` | The findings it kept, with a seat for each. Once a profile of the run kept more than 14, each profile that kept some has a bar instead, as long as its share of the most that one kept |
| `Discarded`, `Unreviewed` | The profile's other counts, a public view's discarded read from the number the view states |

Under a profile's row come its stages, `stages: research 1.2s · dedup 0.0s · panel 2.9s`, and, when a reply was cut off and quorum split the part, `recovered: 1 part split into 3 pieces, 2 hunks unread`. Under 940 px each row is a block that names each value.

**What it covered** counts the run's files, a file being one profile's coverage of a path:

```text
41 files: 38 reviewed whole · 2 in part · 1 left
```

`left` is the files the run excluded, left unreviewed or lost to a gap. Under the line is one bar of the three, which differ by their fill and pattern as well as their colour, then its key, then each file that was not reviewed whole with quorum's words for what became of it and why, `src/io/legacy.ts reviewed in part (the review's token cap stopped part of the profile's work) · security`. A file the review read whole that a gap of the profile names says `had a gap`, with the reason of the first such gap. A run that covered no file says `none`.

**What it met** and **What it took** are lists of what the review did, a line `none` when the result holds the field and it is empty, and left out when the result holds no such field:

| List | Line | What it says |
| --- | --- | --- |
| What it met | `Gaps` | What part of the review could not read, by profile and in quorum's words, with the file when there is one |
| What it met | `Left out` | Each file the review left out, and why, with the rule that did |
| What it met | `Flags` | Each advisory flag, by profile, with the file and the line when it names them |
| What it met | `Related code` | `read at <commit>, <basis>: <g> of <f> findings given some` when the review read related code, or why it did not |
| What it took | `Time` | `started <time> on <date> · took <duration>`, the time in the browser's own time zone |
| What it took | `Tokens` | `<in> in · <out> out`, then ` · $<cost>` when the result states one |
| What it took | `Calls` | For each provider, `<n> calls, <f> failed, <r> retried`, over its research and its votes |
| What it took | `Lanes` | How many calls ran at once, for each provider: `<provider>: from <start>, between <lowest> and <highest>, <n> cuts` |
| What it took | `Adapted` | Each setting quorum moved by itself, `<provider>: <setting> from <from> to <to> (<why>)`, in the words of quorum's JSON result page |

A public view says `withheld from a public view` for `Tokens` and `Calls`.

A run **stored and not read** is titled `Run #2 is stored, not read`, and the line under its title says why, `quorum 9.0.0 is newer than this platform, which reads 0.18.0–0.22.x. It is read once the platform is updated.`, or `is a release this platform does not hold` for a version between two held, and its third box says `Not read yet`. A pre-release or a build is no release, and no update of the platform reads it: its line says `quorum 9.0.0-rc.1 is not a release, and this platform reads releases only. The result is kept as it is: review again with a release to see its findings.`, and its third box says `Not read`. The platform decides which of these a run is and the page only words it. Its second box says that every byte is kept, and it offers `Download`. A run **refused when it was read** is titled `Run #5 was refused when read`, says `Its findings are in no list and no count.`, and its third box says `Refused when read` with the title of the problem the read met; it offers no download. Neither has anything under its boxes but the note of a CI run, which keeps its claims and shows them in either state. A number the project does not hold says `No such run.`, with `Back to the runs`.

## The runs list

`/projects/<project>/runs` is the project's runs. The line under its title says how many runs the project holds, and, when there are any, how many were stored and not read and how many were refused when read: `16 runs · 1 stored, not read`. Those counts are of every page.

The runs are a table, the newest first, a row each: `Run` (a link to the run), `What it read` (where its diff came from, and under it who sent it: `uploaded by Ada`, `CI · push to main` for a result a CI job submitted, or `run by a runner`), `quorum`, `When`, `Took`, `Tokens` (`412k in · 61k out`, `withheld` for a public view), `Kept`, `New` and `State`, which a mark and words say: `read whole`, `3 gaps`, `stored, not read` or `refused when read`. A run that was stored and not read, or refused when it was read, shows a dash in the cells it has nothing to say in. Under 940 px each row is a block that names each value. The platform answers 50 runs at a time and the page's `Show more runs` reads the next page with the cursor it was given, so a project with a thousand runs reads the same few at once. A project with no run yet says `No run yet.`, and offers `Upload a result` to whoever may upload.

Under the table, **What they covered and cost** is two graphs, **Time and tokens per run** and **Coverage of each run**, each of the last 20 runs that were read, oldest first, a column for each that opens its run.

- **Time and tokens per run** is two charts on one row of runs: how long each run took, then the tokens each used, in and out together, and under them the runs' numbers. A public view withholds its tokens, which its column says as `withheld`. The table adds the tokens in and out, and a `Cost` column when some run's result states one. Tokens are as quorum counted them.
- **Coverage of each run** stacks each run's files in the marks a run's own page draws them in: those reviewed whole at the base, solid, then those in part, hatched, then those not reviewed, in outline. A piece of a file or two among many is drawn no thinner than can be seen, so its column stands a little taller than its count: the column's tip and the table hold the numbers. A run whose result lists a gap has an alert icon under its column. The table counts each way a file is left: `Excluded`, `Left unreviewed` and `Had a gap`. A file not reviewed whole gives no evidence that a finding left it.

## The dashboard

`/projects/<project>` is a project's dashboard (0.1.0's `/projects/<project>/summary` goes there, with its query): what waits for a person, what else needs one, where the findings are, what each run kept, the profiles, the last run, how the judging goes and how far the labels are. [Dashboards and graphs](./15-dashboards-and-graphs.md) says what each counts. The platform answers each read from one snapshot of its database, so that within an answer the open findings are the sum of their profiles and the triage counts add up to them, whatever is uploaded or decided while it counts. The parts of the page are separate reads, so two of them may be of moments a little apart.

## How long it takes

Reading a result is one transaction, and the run says how long it took: `ingestMs`, in milliseconds, the time from the start of the upload to the end of its reading. A result of the size of the third run of quorum's real-bug suite, 133 verdicts of 3 votes each, reads in well under two seconds, and a test holds the 95th percentile of twenty such uploads under two seconds. It is run by `make test-perf`, without the race detector that would slow it, and by a job of CI's own.

## Next

[Results from CI](./25-results-from-ci.md)
