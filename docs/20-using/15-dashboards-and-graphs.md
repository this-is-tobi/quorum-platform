# Dashboards and graphs

A project's dashboard is the page you land on when you pick the project. It shows what waits for a person as seats in a half circle, lists what else needs one, draws where the findings are, what each run kept and what each profile found, and says what the last run did, how the judging goes and how far the labels are. This page is what each figure and each graph counts, what it leaves out, and how to read one back as a list.

## Every count opens the list it counts

On a dashboard, each count of the half circle's key, each profile and, past 174 findings, each folder, and each count above zero in a table is a link, and the link opens the queue at the filter the platform wrote for that count. In the map by file a folder is a heading, and past 174 findings one whose name holds a space or a colon is text, since no filter can say it. So does each count of a row on [the projects page](#the-projects-page). The queue then says `N of M`, and `N` is the number you clicked. The platform computes each count and its filter from the same reading of its database, so the two cannot disagree, and the web app builds no filter for a count of its own, with one exception: the line of the [possible matches](#the-projects-page) that wait across projects, whose count is read with the figures of how people answered them and whose filter the app writes. A count of nothing is text, since there is no list to open.

The browser draws and the platform computes. The graphs are drawn in the browser from numbers the platform sent, each from one reading, and the time of that reading is shown when you hover a graph's title: it is the browser's own tooltip, which only a pointer opens. Each part of a dashboard loads on its own: one that is loading keeps its heading (`What else needs a person` excepted, which is drawn only when something does), and one that fails to load says why in its place, with a `Reload` button, while the rest of the page is drawn all the same.

## Reading the marks

A judgement has a shape as well as a colour, so that no mark is told by its colour alone: a ring for `undecided`, a disc for `true`, a ring with a dot for `not exploitable` and a struck ring for `false`. The key under the half circle shows each shape beside its words. In the map by file, a finding's number wears its judgement: a filled pill with an edge, a solid one, an edge alone or a struck number. In the graphs of runs, a filled seat or piece is new in that run and an outlined one seen before, and a triangle under a column says its run had a gap. [Themes and accessibility](./45-themes-and-accessibility.md#what-the-marks-mean) says what the marks mean. The text of these pages follows [the browser's own font size](./45-themes-and-accessibility.md#the-size-of-the-text); what a graph draws keeps its pixels.

## What waits for a person

The page's title says how many open findings nobody has judged, `Twelve findings wait for a person` (in letters up to twelve), or why none does: `Nothing waits for a person`, `Every open finding is suppressed` or `Nothing is open`.

Beside it, or above it on a narrow screen, a half circle seats one finding in each seat: every open finding that is not [suppressed](./10-the-queue-and-triage.md#suppression), from the left undecided, true, not exploitable and false, each with a shape of its own as well as a colour. In its middle is the number that waits and, under it, `wait, of 31 open`, a link to the open findings, the suppressed among them. Past 174 findings, one seat stands for several of them, and a line says how many: `One seat stands for 5 findings. A judgement with fewer still has a seat.` With every open finding suppressed the half circle's seats are all free, and with nothing open its middle says `0` over `open`.

A key counts each judgement, then, when there are any, the suppressed findings, which have no seat, and the unreviewed ones, which are seated by their judgement. What is underlined there is a link. It lies under the half circle, and on a narrow screen after the sentence below.

Under the title, the sentence: `The panel kept 31 that are still open. People have judged 12 of them. The oldest one waiting was first seen 5 days ago (security, high).` `5 days ago` is a link to the undecided findings, the oldest first, and the brackets give the oldest one's profile and level. `Judge the next one` opens the most confident undecided finding (`Read the next one` for whoever may not judge), and `Upload a result` is there for whoever may upload.

A project no result has reached has every seat free, under the title `Waiting for a first run`. It offers the upload to anyone who may upload, and, to an admin of an active project, a link to `Results from CI` in its settings, `Add one step to its CI`, for a team that would rather have its CI send the result; anyone else reads the sentence without that step.

## What else needs a person

At most eight lines, each a count or a run and where to go on it. The findings nobody has decided for 14 days come first, `4 have had no decision for 14 days, of 9 shown that long` (`1 has had …`): of the findings first seen 14 days ago or more that are not suppressed, those still open and undecided. Then come the lines in the order the platform sends them: runs that were refused when read, runs stored and not read, runs with gaps, proposals that wait for an answer, new findings not yet judged and old undecided ones. Each line links to the run or to the findings it is about; the proposals' line opens the queue at `status:all judgement:all identity:proposed`, [where the two findings of each are listed](./10-the-queue-and-triage.md#findings-followed-through-an-edit). On a project's dashboard the lines leave the project's name out, and on an archived project the lines that ask for a decision are left out. When no line applies, the part is not drawn.

## Where they are

While the half circle seats one finding in each seat, this is a map by file: the folders, the one with the most to judge first, their files, and on each file a number for each of its findings, the line the panel cited, drawn in the finding's judgement. Each number opens its finding; a finding that cites no line shows its own number instead. The map lists the findings that have a seat and no other.

Past that, it is the eight folders with the most to judge, a bar each, as long as its findings. Every bar is drawn to one scale. A folder's name opens its open findings, and `7 of 12 wait` the undecided ones; the 12 count the suppressed findings, which the bar leaves out, and the line then says so, `7 of 12 wait, 3 suppressed`. A line says how many folders hold an open finding when the list leaves some out.

## What each run kept, and by profile

- **What each run kept.** A column for each of the last 20 runs that were read, oldest first: the findings the run found first filled, above those seen before. While no run kept more than 14, a finding is a seat of the column, and past that a column is a bar. A run with a gap is flagged and a public view noted. A finding a run did not keep is not fixed: the table says whether the run read its file whole.
- **By profile.** The open findings each profile found, seated or as a bar, and how many of them wait, with the suppressed ones said as for a folder. The table keeps every figure: open, undecided, true, not exploitable, false and unreviewed. It counts the open findings whose last occurrence was kept or unreviewed. Discarded findings are not counted, and a public view's are unknown.

Each has a `Chart` and a `Table` view. The table holds the same numbers as the plot, with a link on each count that opens a list, and is the way in for a keyboard and a screen reader. A caption under each graph says what it leaves out.

## The last run

`Run #12 read 1f3a9c2, 3h ago: a full result. It kept 4 findings, 3 of them new, and had no gap.` The run is a link, and so is a count of gaps. Under it, the project's repository, a link when it is an `https` address (any other address is shown as text, never as a link), and its default branch.

### The change of a pull request

A project whose CI submits a result for a pull request shows one more sentence there, which says what the newest of those runs did to the findings: `Pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap.` It is a link to the run's page.

**Which run it reads.** The newest run, among the project's last 20 that were read, that a CI job submitted for a pull request: its claims name one, as the ref `refs/pull/231/merge` does. A run of a push, a run a person uploaded and a run stored and not read are never it, however new they are, so a push after the pull request's run does not move the sentence. A project with no such run among its last 20 does not show it.

**What it counts.**

- **New.** The findings the run found first: kept in this run, and found by no run before it. At none it says `no new finding`; otherwise `1 new`, `2 new`. It is the `New` of the run's own row in the table of what each run kept.
- **Not seen.** The project's open findings, of the profiles the run ran, that the run holds no verdict of while it reviewed their file whole: the same reading as a finding's history gives for that run (`not seen (src/handler.ts reviewed whole)`, on [the history line](./20-runs-and-history.md#the-history-line)). It says `1 not seen (its file reviewed whole)` or, of several, `3 not seen (their files reviewed whole)`, and leaves the part out at none. A run that left a file out, reviewed it in part, or had a gap of its profile says nothing of the findings in it, so they are not counted, and neither are the findings of a profile the run did not run, nor those that are resolved.
- **Gaps.** The gaps the run's result lists: `no gap`, `1 gap`, `2 gaps`.

Not seen is not fixed: the sentence counts the open findings a pull request's run did not find again, and no finding is resolved or judged because of it. A person decides, as for any other.

## How the judging goes

First the week in a sentence, `6 judged in the last 7 days, 40 seconds each at the median.` The median leaves out what has no time to count: setting a judgement back to undecided undoes a decision and is not one, resolving or reopening is no judgement, a decision made through the API with no `elapsedMs` has no time, and a decision of a batch keeps no time either, since one batch is one choice for many findings.

Then three graphs, each with its `Chart` and `Table` view.

- **How long they have waited.** The undecided findings in four bins of whole days since a run first found them: 0 to 7, 8 to 30, 31 to 90 and 91 or more. The age counts from that run, not from when the code was written. The platform holds no due dates, so none is drawn.
- **How soon a first judgement comes.** For each of the last 12 weeks, the median and the 90th percentile of the time from the run that first found a finding to its first judgement by a person, on a logarithmic scale. A week with fewer than 5 findings judged is drawn hollow. Batch decisions count here, and their time on the page does not count in the median of the week's sentence.
- **How often the panel was right.** For the kept findings a person judged, how many held, with the likely range of the share (a 95% Wilson interval, drawn only for a group of 5 judged or more). It can be grouped by agreement, level or profile. The kept findings nobody judged are not counted, and the caption says how many they are.

## Labels

The last part says how far the project's [labels](./34-blind-labels-and-exports.md#what-the-labels-say) are, in sentences and in counts:

- how many true labels there are of the 150 to 170 [a measurement of the panel needs](./34-blind-labels-and-exports.md#how-many-it-takes), with a meter;
- how many findings are labelled true and how many false, and how many of those labels are blind;
- how far [two people agree](./34-blind-labels-and-exports.md#how-far-two-people-agree) on the findings both answered;
- how many disagreements wait for one more person, when there are any.

It names nobody and no finding. `Label findings blind` leads whoever may label to the page where they do; a viewer and an archived project have the part without it. `Export` opens [the dialog of the project's files](./34-blind-labels-and-exports.md#exporting-the-findings-of-a-project), the labels' two among them, for whoever holds `findings.export`, in an archived project too. Before anybody answered or judged a finding, it says `No finding is labelled yet.`

## The projects page

The projects page, at `/`, is the first page of the app, and reads across every active project the person holds a role on (an archived project is left out, and one they hold no role on is in no figure of it, a median included). Until a project exists it is the first run's page instead, which says how to add one. [Projects](./05-projects.md#the-list) says what its rows hold. Its figures:

| Where | What it counts |
| --- | --- |
| The title | The open findings no person has judged, added over the rows, and how many projects have some. The [suppressed](./10-the-queue-and-triage.md#suppression) ones are not among them |
| The sentences under it | `41 runs came in the last 7 days. Two read less than they were given, one is stored and not read, and one project has had no run yet.`, the numbers up to twelve in letters: the runs received in the last 7 days, those of them read with a gap, those stored and not read, and the projects no result has reached. Each part is left out at zero |
| A row's counts | `12 wait` over `of 31 open`: the open findings of the project that nobody has judged and no suppression holds, of all its open ones, the suppressed among them. Then, where there are some, `4 suppressed, 2 unreviewed`, each a link to those findings, and the days since the platform first saw the oldest one that waits |
| A row's half circle | The open findings that are not suppressed, by judgement. Its name, which a screen reader reads, says each count and how many are suppressed and unreviewed |

Under the list, **What else needs a person** is the same part as on a dashboard, read across projects: a line about one project names it, and the two that are of all of them, the findings nobody has decided for 14 days and the possible matches, name none. Its first line is the one of the findings nobody has decided for 14 days, over all the projects, which opens the queue across projects. The other lines come in the order the platform sends them, at most eight lines in all: runs refused when they were read, runs stored and not read, the last run of each project that lists a gap, the [possible matches](./10-the-queue-and-triage.md#findings-followed-through-an-edit), the findings each project's last run found first that nobody judged, and the undecided findings older than 30 days. Within a kind they come by project name, and by run number from the newest. A line with a count of zero is not sent. The possible matches of every project are one line, which ends with how people have answered the others, `20 possible matches to confirm. Of the 19 people decided, 14 were one finding and 5 were two.`; with none to confirm, that sentence stands under the part.

**How the judging goes** is the same part as a dashboard's, read across projects: the week in a sentence, `6 judged in the last 7 days, 40 seconds each at the median.`, then the age of the undecided findings and the time to a first judgement by week. How often the panel was right is answered for one project at a time, and is on each dashboard. Each count of the age bins opens the queue across projects at the filter the platform wrote for it.

When projects exist and no run has come to any of them, each graph says `No run yet in any project.`, with the upload for anyone who may upload.

## Next

[Runs and history](./20-runs-and-history.md)
