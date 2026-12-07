# Dashboards and graphs

A project's dashboard is the page you land on when you pick the project. It says in five figures where the project stands, draws five graphs of how its findings are judged, how old they are and how often the panel's claims held, and lists what needs a person first. This page is what each figure and each graph counts, what it leaves out, and how to read one back as a list.

## Every count opens the list it counts

Each figure, each bar segment and each count in a table is a link, and the link opens the queue at the filter the platform wrote for that count. The queue then says `N of M`, and `N` is the number you clicked. The web app never builds a filter of its own: the platform computes the count and the filter from the same reading of its database, so the two cannot disagree. A count of nothing is not a link, since there is no list to open.

The browser draws and the platform computes. The graphs are drawn in the browser from numbers the platform sent, each from one reading, and the time of that reading is shown when you hover or focus a graph's title. A graph that fails to load says why, with a `Reload` button, and the rest of the page is drawn all the same.

## The five tiles

| Tile | What it counts | Where it leads |
| --- | --- | --- |
| Open | The project's open findings, and under it how many are undecided and how many unreviewed | The queue of the open findings |
| Last run | The number of the last run that was read, when it came, how many findings it kept and how many gaps its result lists | The run's page |
| Judged, last 7 days | The judgements a person made in the last 7 days, and the median time they took, from the finding being shown to the decision | None: it counts decisions, not a list |
| Oldest undecided | The whole days the oldest open undecided finding has waited, and its profile and level | The queue of the undecided findings, the oldest first |
| No decision after 14 days | The open findings first seen more than 14 days ago that no person judged, of all those shown 14 days or more | The queue of those findings |

The whole tile is one link, named by its label, its value and its line, so that a screen reader reads one stop. The median leaves out what has no time to count: setting a judgement back to undecided undoes a decision and is not one, resolving or reopening is no judgement, and a decision made through the API with no `elapsedMs` has no time. A project no result has reached shows `—` in every tile and one card, `Awaiting first run`, in place of the graphs; the card offers the upload to anyone who may upload.

The head of the page names the project, links its repository when it is an `https` address (any other address is shown as text, never as a link), and says the default branch and the last run: its number, its commit, when it came and whether it was a full result or a public view.

## The graphs

Each graph has a `Chart` and a `Table` view. The table holds the same numbers as the plot, with a link on each count that opens a list, and is the way in for a keyboard and a screen reader. A caption under each graph says what it leaves out.

- **Open findings by judgement.** A bar for each profile, in the order undecided, true, not exploitable, false. It counts the open findings whose last occurrence was kept or unreviewed. Discarded findings are not counted, and a public view's are unknown. On the overview the bars are projects.
- **Kept findings per run.** A column for each of the last 20 runs that were read, oldest first: the findings the run found first at the base, those seen before above. A run with a gap is flagged and a public view noted. A finding a run did not keep is not fixed: the table says whether the run read its file whole.
- **Age of undecided findings.** Four bins of whole days since a run first found the finding: 0 to 7, 8 to 30, 31 to 90 and 91 or more. The age counts from that run, not from when the code was written. The platform holds no due dates, so none is drawn.
- **Time to a first judgement.** For each of the last 12 weeks, the median and the 90th percentile of the time from the run that first found a finding to its first judgement by a person. A week with fewer than 5 findings judged is drawn hollow. Batch decisions count here, and their time on the page does not count in the median time to decide of the tile.
- **How often the panel's kept claims held.** For the kept findings a person judged, how many held, with the likely range of the share (a 95% Wilson interval, drawn only for a group of 5 judged or more). It can be grouped by agreement, level or profile. The kept findings nobody judged are not counted, and the caption says how many they are.

## Needs attention

The card lists at most eight lines, in the order the platform sends them: runs that were refused when read, runs stored and not read, runs with gaps, new findings not yet judged and old undecided ones. Each line links to the run or to the findings it is about. On a project's dashboard the lines leave the project's name out.

## Next

[Runs and history](./20-runs-and-history.md)
