# Runs and history

A result is read once, when it is uploaded, and what it says of each finding is kept beside what earlier results said. This page is how a verdict becomes a finding of the project, what makes two verdicts one finding, what a finding's history says of each run, and why a run that does not see a finding never resolves it.

## A verdict becomes an occurrence

Every verdict of a run, whichever of the three lists it sits in, kept, discarded or unreviewed, is an **occurrence** of the finding of the project that has its fingerprint. When the project has no finding of that fingerprint yet, the verdict makes one, numbered by the project's next number: `#1`, `#2`, and so on, in the order the project meets them. A finding keeps:

- **Its number**, which a person reads it by and which never changes.
- **Its first run and its last run**, the least and the greatest number of the runs that found it, and **how many runs found it**.
- **Its profile, its file and its category**, as the verdict that made it wrote them, and its **function**, the latest one a verdict named: a later verdict that names none leaves the known function, and a run read after a later one never replaces what that later run knew.

Each occurrence keeps its verdict exactly as the result wrote it: the list and the position in it, the verdict's `id`, its `line` and the `citedLine` it moved from, its category and rule, its summary, its evidence and the row of it that counts, whether the quote matched, who found it, its test coverage, its votes kept and total, its confidence, its related code and its function. Its votes are kept in the order the result lists the lenses, each with whether it kept, the reasoning of a full result, and the error or the failure of a vote that gave no answer. A public view holds no reasoning, so none is kept. A number past what a column holds, a line of more than 2,147,483,647, is kept as that largest number: the run's exact bytes keep the number as it was written.

**Run numbers are the order the project received its results**, not the order they were read. A result of a quorum release the platform does not hold yet is stored unread and read once the platform is updated, possibly after a later run was read. The finding's first and last run are kept with the least and the greatest, so reading it late never moves them wrongly. A finding is numbered when its first verdict is read.

## The key

**A finding is its fingerprint, within a project.** quorum writes a fingerprint, `<16 hexadecimal characters>:<rank>`, that already holds the profile, the file, the folded category, the code of the row the verdict cites and the rank. The platform adds nothing to it and takes nothing from it: not the line, not the branch, not the commit.

| What changed between two runs | What the platform makes of it |
| --- | --- |
| The finding moved: a push added lines above it, and it is the same code at line 50 instead of 42 | The same fingerprint, so the same finding, with its number and its history. Each occurrence keeps the line its run wrote. |
| The row the finding cites was edited | Another code, so another fingerprint, so a new finding. The old one stays, and its history goes on: later runs that review the file whole do not see it, and say so. |
| The file was renamed | The file is in the fingerprint, so every finding of it is a new one. |
| Two findings of one hash in one file swapped their ranks | Each takes the other's fingerprint. This version accepts it. |
| Another project holds the same fingerprint | Another finding: a project's findings are its own. |

**A fingerprint a run holds twice is one occurrence of its run,** the first verdict's in the order kept, discarded, unreviewed. quorum does not write two, and a result that holds two is read all the same, never refused for it.

## What the upload says

An upload that reads the result answers, for each profile, what it holds, and of the kept findings how many are new and how many were seen before:

```json
{"profile":"code-review","kept":3,"new":1,"seen":2,"unreviewed":0,"discarded":1}
```

reads `code-review: 3 kept (1 new, 2 seen before) · 0 unreviewed · 1 discarded`. A kept finding is **new** when this run made its finding, and **seen before** when the project held it already, which another run found, whatever list that run found it in. A result stored unread has no counts until it is read, and the same bytes sent again answer the counts the run was read as.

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
| `profile-gap` | A gap of the profile names no file and can drop a finding without placing it in a file, which then still reads `reviewed`: `findings-capped`, `finding-unreadable`, `research-unusable`, `research-failed`, `provider-down`, `request-too-large`, `token-cap`, `review-deadline`, `interrupted`, and any reason the platform does not know, which a later release of quorum may write. For a scanner's finding alone, a gap of a scanner report too: `report-unreadable`, `report-partial` and `issues-capped`, which say nothing of the finder's findings. `binary`, `submodule` and `secret` list their files in `meta.leftOut`, each unreviewed in the coverage with that reason, `too-large` and `reply-cut-off` list their ranges in the coverage, and `vote-failed` names its file, so for each the file's own coverage answers, below. The reason is the first such gap's | `#14 not seen, the run had a gap (<quorum's words for the reason>), so no evidence` |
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

## A run that does not see a finding resolves nothing

A review that does not report a finding has not shown the finding is gone. The panel may have missed it, the run may not have looked at the file, or the file may be one a public view says nothing of. So a run that does not see a finding changes nothing of it: its first and last run, its decisions and whether it is resolved stay as they were, and the history says what the run said, `not seen` when it reviewed the file whole and no evidence when it did not.

This version has no rule that closes a finding after some runs of silence. A finding is resolved by a person's decision and by nothing else, and a person reads the history to make it.

## The run view

A run's page, `/projects/<project>/runs/<number>`, says what the result says of itself, in the result's own numbers and in words that never change, so that two runs read side by side:

```text
Run #3 · example-project · range 1111111...3333333 · quorum 0.18.0 · a full result · uploaded by Ada
code-review, security · started 10:04:05 UTC on 2026-11-30 · took 7m42s · read in 1.5s
```

The first line is the run's number, its project, where its diff came from, the release of quorum that wrote it, whether it is a full result or a public view, and how it reached the platform: `uploaded by <name>` for an upload, which is a claim of the person who made it and not a proof of the code (the run keeps its provenance, `upload`, and the uploader on every run), `sent by CI` or `run by a runner` for the ones that arrive in later versions. The second is the profiles in the order the result lists them, when the review started, in UTC as the result gives it and as the line says (`UTC` follows the time of day), how long it took and how long the platform took to read it. Each profile then reads one line, and its stages under it:

```text
security  research 2 parts · 7 findings listed · panel 18 votes · 2 kept, 4 discarded, 1 unreviewed
    stages: research 1.2s · dedup 0.0s · panel 2.9s
    recovered: 1 part split into 3 pieces, 2 hunks unread
```

`panel <v> votes` is every vote the panel cast on the findings of the profile, those it discarded and those left unreviewed included, a vote that gave no answer too. The `recovered` line is there when a reply was cut off and quorum split the part. A public view has no research to say, and says so: `research withheld from a public view`, with its discarded count read from the number the view states.

Below the profiles come the lines of what the review did, each one `none` when the result holds the field and it is empty, and left out when the result holds no such field:

| Line | What it says |
| --- | --- |
| `adapted` | Each setting quorum moved by itself, `<provider>: <setting> from <from> to <to> (<why>)`, in the words of quorum's JSON result page |
| `lanes` | How many calls ran at once, for each provider: `<provider>: from <start>, between <lowest> and <highest>, <n> cuts` |
| `tokens` | `<in> in · <out> out`, then ` · $<cost>` when the result states one. A public view says `withheld from a public view` |
| `calls` | For each provider, `<n> calls, <f> failed, <r> retried`, over its research and its votes. A public view says `withheld from a public view` |
| `gaps` | What part of the review could not read, by profile and in quorum's words, with the file when there is one |
| `left out` | Each file the review left out, and why, with the rule that did |
| `flags` | Each advisory flag, by profile, with the file and the line when it names them |
| `related` | `read at <commit>, <basis>: <g> of <f> findings given some` when the review read related code, or why it did not |

A run **stored and not read** says `Run #2 · stored, not read: quorum 9.0.0 is newer than this platform, which reads 0.18.0 to 0.18.0. It is read once the platform is updated.`, or `is a release this platform does not hold` for a pre-release, a build and a version between two held, and offers `Download the result`, the exact bytes it was uploaded as. A run **refused when it was read** says `Run #5 · refused when read:` and the title of the problem the read met.

## The runs list

`/projects/<project>/runs` lists the runs, the newest first, one line each: `Run #4 · range 1111111...3333333 · quorum 0.18.0 · 2h ago · 3 kept`, and `· stored, not read` or `· refused when read` at the end of one that was. A run nothing was read of has no source to say. The platform answers 50 runs at a time and the page's `Show more runs` reads the next page with the cursor it was given, so a project with a thousand runs reads the same few at once.

## The summary

`/projects/<project>` is a project's dashboard, and says where it stands, in a head and five lines (0.1.0's `/projects/<project>/summary` goes there, with its query):

```text
example-project · last run #8 of ccccccc (3h ago, a full result)
open      7: security 5 · code-review 2
triage    4 undecided · 1 true · 1 false · 1 not exploitable · median 47s to decide, last 7 days
proofs    none validated: no validator runs on this platform yet
ageing    oldest open 12 days (security, high) · no due dates set
trend     kept per run, last 8: 3 1 4 1 5 9 2 6 · new this week 5 · resolved this week 2
```

- **open** counts the findings whose lifecycle is open and whose last occurrence was kept or unreviewed, by profile, the most first. A discarded finding is not open work.
- **triage** counts the judgement those findings hold now. A not exploitable judgement whose time has come counts as undecided. The **median** is of the judgements a person made in the last 7 days, from the finding being shown to the decision, over those that a time was measured for: setting a judgement back to undecided undoes a decision and is not one, resolving or reopening is no judgement, and a decision made through the API with no `elapsedMs` has no time to count. With none, the line leaves the median out.
- **ageing** is the open finding the platform first saw longest ago, in whole days, with the level its last occurrence kept it at, `unreviewed` for one left unreviewed. No finding has a due date in this version.
- **trend** is the findings the panel kept in each of the last 8 runs that were read, the oldest first, then how many findings were first seen in the last 7 days and how many are resolved by a decision made in them.

The platform counts all of it from one snapshot of its database, so that the open findings are the sum of their profiles and the triage counts add up to them, whatever is uploaded or decided while it counts. A project with no run read says `<project> · no run yet`.

## How long it takes

Reading a result is one transaction, and the run says how long it took: `ingestMs`, in milliseconds, the time from the start of the upload to the end of its reading. A result of the size of the third run of quorum's real-bug suite, 133 verdicts of 3 votes each, reads in well under two seconds, and a test holds the 95th percentile of twenty such uploads under two seconds. It is run by `make test-perf`, without the race detector that would slow it, and by a job of CI's own.

## Next

[Deploy on Kubernetes](../10-getting-started/20-deploy-on-kubernetes.md)
