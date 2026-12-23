# Dashboards and graphs

A project's dashboard is the page you land on when you pick the project. It says in five figures where the project stands, draws five graphs of how its findings are judged, how old they are and how often the panel's claims held, lists what needs a person first and says how far its labels are. This page is what each figure and each graph counts, what it leaves out, and how to read one back as a list.

## Every count opens the list it counts

Each tile of a project's dashboard that has a list to open, each bar segment and each count above zero in a table or a card is a link, and the link opens the queue at the filter the platform wrote for that count. The queue then says `N of M`, and `N` is the number you clicked. The web app never builds a filter of its own: the platform computes the count and the filter from the same reading of its database, so the two cannot disagree. A count of nothing is text, since there is no list to open.

The browser draws and the platform computes. The graphs are drawn in the browser from numbers the platform sent, each from one reading, and the time of that reading is shown when you hover a graph's title: it is the browser's own tooltip, which only a pointer opens. A graph that fails to load says why, with a `Reload` button, and the rest of the page is drawn all the same.

## The five tiles

| Tile | What it counts | Where it leads |
| --- | --- | --- |
| Open | The project's open findings, and under it how many are undecided, how many unreviewed and, when there are any, how many [suppressed](./10-the-queue-and-triage.md#suppression) (`12 undecided · 1 unreviewed · 2 suppressed`) | The queue of the open findings, the suppressed among them |
| Last run | The number of the last run that was read, when it came, how many findings it kept and how many gaps its result lists | The run's page |
| Judged, last 7 days | The judgements a person made in the last 7 days, and the median time they took, from the finding being shown to the decision | None: it counts decisions, not a list |
| Oldest undecided | The whole days the oldest open undecided finding has waited, and its profile and level | The queue of the undecided findings, the oldest first |
| No decision after 14 days | The open findings first seen 14 days ago or more that no person judged, of all those shown 14 days or more, or `none shown 14 days or more` where there are none | The queue of those findings |

The whole tile is one link, named by its label, its value and its line, so that a screen reader reads one stop. The median leaves out what has no time to count: setting a judgement back to undecided undoes a decision and is not one, resolving or reopening is no judgement, a decision made through the API with no `elapsedMs` has no time, and a decision of a batch keeps no time either, since one batch is one choice for many findings. A project no result has reached shows `—` in every tile and one card, `Awaiting first run`, in place of the graphs; the card offers the upload to anyone who may upload, and, to an admin of an active project, a link to the card `Results from CI` of its settings, `Add one step to its CI`, for a team that would rather have its CI send the result; anyone else reads the sentence without that step.

The head of the page names the project, links its repository when it is an `https` address (any other address is shown as text, never as a link), and says the default branch and the last run: its number, its commit, when it came and whether it was a full result or a public view.

## The change of a pull request

Under the tiles, a project whose CI submits a result for a pull request shows one more line, `Change`, which says what the newest of those runs did to the findings: `pull request 231: 2 new, 1 not seen (its file reviewed whole), no gap`. The line is one link, to the run's page.

**Which run it reads.** The newest run, among the project's last 20 that were read, that a CI job submitted for a pull request: its claims name one, as the ref `refs/pull/231/merge` does. A run of a push, a run a person uploaded and a run stored and not read are never it, however new they are, so a push after the pull request's run does not move the line. A project with no such run among its last 20 shows no `Change`.

**What it counts.**

- **New.** The findings the run found first: kept in this run, and found by no run before it. At none it says `no new finding`; otherwise `1 new`, `2 new`. It is the `New` of the run's own row in the table of kept findings per run.
- **Not seen.** The project's open findings, of the profiles the run ran, that the run holds no verdict of while it reviewed their file whole: the same reading as a finding's history gives for that run (`not seen (src/handler.ts reviewed whole)`, on [the history line](./20-runs-and-history.md#the-history-line)). It says `1 not seen (its file reviewed whole)` or, of several, `3 not seen (their files reviewed whole)`, and leaves the part out at none. A run that left a file out, reviewed it in part, or had a gap of its profile says nothing of the findings in it, so they are not counted, and neither are the findings of a profile the run did not run, nor those that are resolved.
- **Gaps.** The gaps the run's result lists, as the `Last run` tile counts them: `no gap`, `1 gap`, `2 gaps`.

Not seen is not fixed: the line counts the open findings a pull request's run did not find again, and no finding is resolved or judged because of it. A person decides, as for any other.

## The graphs

Each graph has a `Chart` and a `Table` view. The table holds the same numbers as the plot, with a link on each count that opens a list, and is the way in for a keyboard and a screen reader. A caption under each graph says what it leaves out.

- **Open findings by judgement.** A bar for each profile, in the order undecided, true, not exploitable, false. It counts the open findings whose last occurrence was kept or unreviewed, those whose suppression holds apart from the others: the bars leave them out of the judgements. Discarded findings are not counted, and a public view's are unknown. On the overview the bars are projects.
- **Kept findings per run.** A column for each of the last 20 runs that were read, oldest first: the findings the run found first at the base, those seen before above. A run with a gap is flagged and a public view noted. A finding a run did not keep is not fixed: the table says whether the run read its file whole.
- **Age of undecided findings.** Four bins of whole days since a run first found the finding: 0 to 7, 8 to 30, 31 to 90 and 91 or more. The age counts from that run, not from when the code was written. The platform holds no due dates, so none is drawn.
- **Time to a first judgement.** For each of the last 12 weeks, the median and the 90th percentile of the time from the run that first found a finding to its first judgement by a person. A week with fewer than 5 findings judged is drawn hollow. Batch decisions count here, and their time on the page does not count in the median time to decide of the tile.
- **How often the panel's kept claims held.** For the kept findings a person judged, how many held, with the likely range of the share (a 95% Wilson interval, drawn only for a group of 5 judged or more). It can be grouped by agreement, level or profile. The kept findings nobody judged are not counted, and the caption says how many they are.

## Labels

The last card says how far the project's [labels](./34-blind-labels-and-exports.md#what-the-labels-say) are, in sentences and in counts:

- how many findings are labelled true and how many false, and how many of those labels are blind;
- how many true labels there are of the 150 to 170 [a measurement of the panel needs](./34-blind-labels-and-exports.md#how-many-it-takes);
- how far [two people agree](./34-blind-labels-and-exports.md#how-far-two-people-agree) on the findings both answered;
- how many disagreements wait for one more person, when there are any.

It names nobody and no finding. `Label findings blind` leads whoever may label to the page where they do; a viewer and an archived project have the card without it. `Export` opens [the dialog of the project's files](./34-blind-labels-and-exports.md#exporting-the-findings-of-a-project), the labels' two among them, for whoever holds `findings.export`, in an archived project too. Before anybody answered or judged a finding, the card says `No finding is labelled yet.`

## Needs attention

The card lists at most eight lines, in the order the platform sends them: runs that were refused when read, runs stored and not read, runs with gaps, proposals that wait for an answer, new findings not yet judged and old undecided ones. Each line links to the run or to the findings it is about; the proposals' line opens the queue at `status:all judgement:all identity:proposed`, [where the two findings of each are listed](./10-the-queue-and-triage.md#findings-followed-through-an-edit). On a project's dashboard the lines leave the project's name out. When none of them applies, the card says what it checked: `Nothing needs attention: every last run was read whole, its new findings are judged, and no undecided finding is older than 30 days.` An undecided finding that the last run did not find and that is under 30 days old is on no line, so the sentence does not say that every finding is judged.

## The overview

The overview is the page at `/`, and it reads across every active project the person holds a role on (an archived project is left out, and one they hold no role on is in no figure of it, a median included). Its head says how many projects the figures are of and when they were read. Until a project exists it is the first run's page instead, which says how to add one.

| Tile | What it counts |
| --- | --- |
| Undecided | The open findings no person judged, and under it how many findings are open in all and, when there are any, how many of them are [suppressed](./10-the-queue-and-triage.md#suppression) (`of 51 open findings · 3 suppressed`) |
| Judged, last 7 days | The judgements a person made in the last 7 days, and the median time they took to decide, or `no decision timed yet` |
| No decision after 14 days | The open findings first seen 14 days ago or more that no person judged, of all those shown 14 days or more, or `none shown 14 days or more` where there are none |
| Runs, last 7 days | The runs received in the last 7 days, and under it how many of those read have a gap and how many were stored and not read, each part left out at zero |

Below the tiles come three graphs, each read across projects: the open findings by judgement with a bar for each project, the age of the undecided findings and the time to a first judgement by week. A project's bar and its row in the table are its dashboard, and each piece of a bar and each count in the table opens that project's queue at the filter the platform wrote. The counts across projects, the tiles' and the age bins', open the queue across projects at the filter the platform wrote for them; a count of one project opens that project's queue, and a count of nothing is text, since there is no list to open.

**What needs attention** is the same card as on a dashboard, with each line naming its project. The platform sends at most eight lines in this order: runs refused when they were read, runs stored and not read, the last run of each project that lists a gap, the [proposals](./10-the-queue-and-triage.md#findings-followed-through-an-edit) each project holds that wait for an answer (`3 possible matches to confirm in acme-payments`), the findings each project's last run found first that nobody judged, and the undecided findings older than 30 days. Within a kind they come by project name, and by run number from the newest. A line with a count of zero is not sent. Under the card, one line says how the proposals have been answered across the active projects, `Proposals: 12 of 15 decided were confirmed, 3 split, 2 waiting`, or `Proposals: none decided yet, 2 waiting` while none was, and nothing where no project has a proposal.

The last card, **Projects**, lists the eight projects with the most undecided findings, by name among equals: the last run with its time and what became of it (`no gap`, its gaps, `stored, not read` or `refused when read`), the open and the undecided findings, and the days the oldest undecided finding has waited. A project no result has reached says `awaiting first run` and a dash in each count. When projects exist and no run came to any of them, the tiles read `—` and each graph says `No run yet in any project.`, with the upload for anyone who may upload.

## Next

[Runs and history](./20-runs-and-history.md)
