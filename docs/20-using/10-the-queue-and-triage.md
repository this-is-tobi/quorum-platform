# The queue and triage

A project's findings are a queue a person works through, and every decision a person makes of one is kept as a record that is added and never changed. This page is how the queue is read and filtered, what a finding's page holds, the three axes a decision is on and what each code means, when a judgement expires, what a suppression hides and what ends it, what happens when two people decide at once, and what a decision keeps: the occurrence of the run its person names, the one they were shown, or the finding's last occurrence when they name none. The queue and the page are answered by the API, which this page names, and drawn by the web app, whose filters, sorts, menus and batches are [below](#in-the-browser).

## The queue

`GET /v1/projects/{project}/findings` answers the project's findings, one row each, as the finding's **last occurrence** says: the verdict of the latest run that found it. A row holds:

- **Its number**, its profile, its file and line, its rule when one, and its summary, as the last run wrote them.
- **Its level**: the confidence of a kept finding, `high`, `medium` or `low`. An unreviewed or a discarded finding has none.
- **Its list**: `kept`, `unreviewed` or `discarded`. A verdict that reaches a level is kept. One that reaches none is `unreviewed` when counting its failed votes as keeps would reach an enabled level, because the outcome was never decided and it is neither kept nor cleared, and `discarded` otherwise.
- **Its votes**: how many kept it and how many were cast, then, for a kept finding, the lenses that rejected it, then the votes that gave no answer, each with the lens and quorum's word for why, `timeout` or `http`, with the status the provider answered when there was one. The lenses are the finding's own profile's: a security finding's votes are `reachability`, `impact` and `defenses`, a code review's are `real`, `introduced` and `consequential`.
- **Its judgement and its lifecycle**, which people decided, below, each with the id of the decision that holds it, `judgementDecision` and `lifecycleDecision`, absent while an axis has none.
- **Its run**, `run`: the number of the run whose occurrence the row shows, the last run that found the finding.
- **Its history in short**: `firstSeen`, when the platform first received a result that held the finding, `firstRun`, the first run that found it, and `runs`, how many runs held it.

The two ids and the run are what a decision made from a row sends, as `follows` and `run`, so that a person who decides from the queue follows the decision they saw and is shown the occurrence they saw, [as a decision says](#a-decision).

The order is the order to read in, and `sort` chooses it. `level`, the default, puts the high findings first, then the medium, then the low, then the unreviewed, then the discarded; and within each, the finding a run saw most recently first. `first-seen` puts the oldest finding first, `last-seen` the most recently seen first, and `file` orders by path, in byte order, then by line, and across projects takes one project after another, in the order of their slugs. Each ends in the finding's number, so that two findings never tie. A finding that two runs saw is placed by the later one.

### The filter

The filter is one line of words, sent as `q` exactly as the person typed it. The platform parses it, so that every client reads it the same way. A word is a filter, `status:open`, or free text.

| Word | Takes | When left out | Keeps |
| --- | --- | --- | --- |
| `status` | `open`, `resolved` or `all` | `open` | Findings whose lifecycle is that |
| `judgement` | `undecided`, `true`, `false`, `not-exploitable` or `all` | `undecided` | Findings whose judgement reads as that now: a not exploitable judgement that expired reads as undecided |
| `profile` | A profile's id, or `all` | `all` | Findings of that profile |
| `list` | `kept`, `discarded`, `unreviewed` or `all` | The kept and the unreviewed | Findings whose last occurrence is in that list |
| `file` | Part of a file's path | Every file | Findings whose file holds it, in any case |
| `folder` | A folder's path, or `.` for the repository's root | Every folder | Findings in a file that sits in that folder, and in none under it: `folder:src` lists `src/a.ts` and not `src/db/b.ts`. The path is compared whole, as it is written and in its case, with no slash at its end; `file` matches any part of a path |
| `level` | `high`, `medium`, `low` or `unreviewed` | Any | Kept findings of that confidence, or the findings in the unreviewed list |
| `run` | A run's number | Every finding | Findings the run holds an occurrence of, each row still showing the finding's last occurrence |
| `new` | A run's number | Every finding | Findings that run found first |
| `age` | `<from>-<to>` in whole days, or `<from>-` | Any age | Findings first seen from that many days ago to that many, both included: `age:8-30`, `age:91-` |
| `identity` | `proposed` | Any | Findings on either side of a [proposal](#a-proposal) that waits |
| `suppression` | `none`, `suppressed` or `all` | `none` | Findings whose [suppression](#suppression) does not hold now, the suppressed ones, or both: a suppression that ran out of its days no longer holds |
| Free text | Any other word | None | Findings that each word is in the file, the category, the rule, the function or the summary of, in any case |

With no filter the queue is the open findings nobody judged, of every profile, kept or unreviewed: `status:open  judgement:undecided  profile:all  suppression:none`. A word that is none of the twelve, `colour:red`, is answered 422 `filter.unknown`, `Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression.`, and a value a word does not take, `status:closed`, is answered 422 `filter.invalid`, `Filter status takes open, resolved or all.` The same is said of `folder` (`Filter folder takes a folder's path, or . for the root.`, for a word with no value), of `level` (`Filter level takes high, medium, low or unreviewed.`), of `run` and `new` (`Filter run takes a run's number.`, a number from 1), of `age` (`Filter age takes <from>-<to> in days, or <from>- for no end.`, the end no less than the start and no more than 36500) of `identity` (`Filter identity takes proposed.`, the one value it has: the findings with a [proposal](#a-proposal) that waits, on either side) and of `suppression` (`Filter suppression takes none, suppressed or all.`). A filter said twice is the last one said. A line that holds the character U+0000 or bytes that are no text is answered 422 `filter.invalid`, `The filter line may not hold U+0000 or bytes that are no text.`, since each word is handed to the database as text. A word is a filter when it is a name made of letters, digits, underscores and hyphens, a colon and a value, so a word that has a path before its colon, `src/a.ts:12`, is free text, and a name the platform does not know before a colon is the unknown filter above.

### What it says under the table

The answer holds, besides the rows:

- **`shown`**, how many findings the filter keeps, over every page, and **`total`**, how many the project holds (across projects, the active projects the person holds a role on together; on a filter that names a project, that project's, archived or not).
- **`discardedHidden`**, how many discarded findings the filter hides: those that the rest of the filter keeps and the `list` it asks for leaves out. Discarded findings are hidden unless asked for, and counted, so that a person who sees none knows that some are there; unreviewed findings are never hidden by default.
- **`hidden`**, `{ "suppressed" }`: how many suppressed findings the filter leaves out, those the rest of the filter keeps and whose [suppression](#suppression) holds now, which the queue says under its list. It is none when the filter asks for them, with `suppression:suppressed` or `suppression:all`.
- **`readRuns`**, how many runs of the project were read so far, which tells a project no run reached from one whose runs left it no finding (across projects, the runs of every active project the person holds a role on).
- **`lastRun`**, the latest run that was read, with its number, its `view` (`full` or `public`) and the commit its review's diff ended at, `head`, when its source names one. It is absent until a run was read.

### Pages

A page holds at most `limit` rows, 50 by default and 200 at most. When another page follows, `next` is its cursor, which `cursor` sends back. A cursor is a place in the order, not a count of the rows before it, so a decision made between two pages never moves a row past the person: a finding resolved on the first page leaves the queue, and the second page begins at the row that followed it. A cursor holds for the sort it was read in. A cursor that is none of the ones a page gave, which includes one of another sort and one that names a time the database cannot keep, is answered 422 `request.invalid`.

## The finding's page

`GET /v1/projects/{project}/findings/{finding}` answers one finding by its number:

- **What it is**: its number, profile, category, fingerprint, file and function, the first and last run that found it, and in how many runs.
- **Its last occurrence**, as it was stored: the verdict's line and the line it cited before it moved to its quote, its summary, its evidence and the row of it that counts, whether the quote matched, who found it, its test coverage, its votes with their reasoning, and its related code. With it, **its run's** number, view and `head`, `failOn`, the level at which the finding's profile fails a run, and the run's related-code summary.
- **Its judgement and its lifecycle** as they read now.
- **Its decisions**, the newest first, each with the one it follows and the one that follows it.
- **Its history**, what each run that ran its profile says of it, as [runs and history](./20-runs-and-history.md#the-history-line) describes.
- **Its identity**: `mergedInto`, for a finding that was confirmed as another's, the number of the finding it was merged into, who confirmed it and when; `aliases`, the numbers of the findings merged into it, a list that is empty for most; and `proposal`, for a finding on either side of a [proposal](#a-proposal) that waits, its `id`, the `other` finding's number and the finding's `role`, `new` or `candidate`.
- **Its neighbours**, `neighbours`, when `q` and `sort` say which list to walk (the same words as the queue's, the default list for none): `previous` and `next`, the numbers of the findings either side of it in that list, `total`, how many findings the filter keeps, and `position`, its place among them, from 1. A finding the filter does not keep, for one that was judged out of `judgement:undecided` a moment ago, has no `position` and still has the `previous` and `next` it would have had; and a word the project's filter does not read (`project`, which only the queue across projects reads) is answered 422 `filter.unknown`.

## In the browser

The web app draws the queue of a project at `/projects/<project>/findings`, the queue across projects at `/findings`, and a finding at `/projects/<project>/findings/<number>` ([the routes](../95-reference/40-architecture.md#the-routes) lists every address). The first page a person lands on is [the projects page](./05-projects.md), which opens each project's dashboard and from there its queue, and `Findings` in the bar outside a project opens the queue across projects. The queue is one page for both: it reads the project's findings, or those of every active project, as the address says, and starts clean whenever the project changes: its selection, the rows it loaded, a dialog or a menu left open, and the `Undo` of a toast are not carried from one project to another, and an answer that comes late for a project the person left is dropped.

The head of a project's queue holds `Export`, for whoever holds `findings.export` there, which saves [the project's findings and its labels as files](./34-blind-labels-and-exports.md#exporting-the-findings-of-a-project): of the whole project, whatever the filter says. The queue across projects has none, since a file is of one project.

### The filter

Over the list the filter reads as a sentence, `Show undecided from any profile at any confidence by file`, and across projects `Show undecided from any profile at any confidence in every project by file`. Each choice changes one word of the filter and replaces the address' `q`, or its `sort`, which makes one step of the browser's history: `Back` returns to the one before. Once the list is read, the judgement chosen says how many findings it shows, `undecided, 12`, and `<shown> of <total>` at the end of the sentence says how many the filter keeps of how many there are.

| Choice | Word it writes | Takes |
| --- | --- | --- |
| `Judgement` | `judgement` | `undecided`, `true`, `not exploitable`, `false`, `every judgement` |
| `Profile` | `profile` | `any profile` and the project's profiles, which the platform counts for the open findings; across projects, the profiles of the rows read so far |
| `Confidence` | `level` | `any confidence`, `high confidence`, `medium confidence`, `low confidence`, `unreviewed` |
| `Project`, across projects only | `project` | `every project` and the active projects, and the project the filter's `project` word names when it is archived, so that the choice is never blank while its filter applies |
| `Order` | none: the address' `sort`, [below](#the-orders) | The four orders |

`More filters` opens the rest. It is open whenever the filter holds a `status` other than `open`, part of a path (`file:`), the discarded findings (`list:all`) or anything no choice draws (free text, another word, or a value none offers, such as `list:kept`), and on a line the platform refuses: its button then does nothing, and tells a screen reader `It stays open while one of its filters is set.` The words `folder`, `run`, `new`, `age`, `identity` and `suppression` do not open it: each is a chip under the sentence. When what held it open goes while the person is using it, it stays open; what a person opened closes when they go to another project, or to every project.

| Field | Word it writes | Takes |
| --- | --- | --- |
| `Status` | `status` | `open`, `resolved`, `open and resolved` |
| `Part of the path` | `file` | Part of a file's path, applied once its writer stops typing for a third of a second |
| `Show discarded findings`, a checkbox | `list:all` | Adds the discarded findings, and the note under the list says how many were hidden |
| `The filter, typed` | The whole line | The filter as it is sent. `Enter` applies it |

A line the platform refuses shows the API's title as it was sent, in an alert under the line, and the queue draws no finding, since rows the filter did not choose would mislead. A word of the line that no choice and no field draws, free text or a value they do not offer, stays in the line as it is.

What a link carries and no choice draws, `folder:<path>` (the counts of a folder write it), `run:<n>`, `new:<n>`, `age:<from>-<to>` (the dashboards' graphs, the age of the undecided findings on the projects page and the 14-day line of What else needs a person write them), `identity:proposed` (the line of What else needs a person that asks for answers writes it) and `suppression:suppressed` or `suppression:all` (the queue's `List them` and the dashboard's count of the suppressed write them), is drawn as a chip under the sentence: `folder src/refunds` (`at the root` for `folder:.`), `Run #3`, `New in run #3`, `8 to 30 days old`, `91 days old or more`, `Possible matches`, `suppressed` or `with suppressed`, each with a button that takes its word out of the line. `Clear filters` is drawn when the line is not the default, which it sets back. Under the list, with the note of the discarded findings, the queue says `2 suppressed findings are not listed.` (`1 suppressed finding is not listed.`) when the filter leaves some out, with a button, `List them`, that adds `suppression:suppressed` to the person's line.

### The orders

The address' `sort` is the order of the list, which `Order` shows and changes.

| `Order` says | `sort` | Order |
| --- | --- | --- |
| `file` | None, the web app's default | By path, then line; across projects, by project first. A file's name heads its findings |
| `confidence` | `level` | High first, then medium, low, unreviewed, discarded; each most recently seen first |
| `oldest first` | `first-seen` | The finding first seen longest ago first |
| `newest first` | `last-seen` | The most recently seen first |

The web app sends its order with every read. A caller of the API that names none gets `level`, as before, and a link whose address says `sort=level` opens by confidence.

### The list

Each finding is a row: a checkbox, for a person who can decide; a pill; the claim; the lenses' votes and their words; and the menu, `Triage #<n>`, for a person who can decide. `Select all shown`, the checkbox over the list, is theirs too.

| Part | Holds |
| --- | --- |
| The pill | The line the panel cited, or `#<n>` for a finding with none, drawn as its judgement: the fill, the edge and the strike tell the four apart, not the colour alone. Assistive technology reads `48 in src/refunds/handler.ts: finding #142, undecided` |
| The claim | Whole, wrapped where it must, after `unreviewed: ` or `discarded: ` for such a finding, a link to the finding that the whole row answers to |
| Under the claim | `#142, missing-ownership, #21–#24 in 3 runs`: the finding's number, the rule when it cites one, and the runs that held it (`run #24` for one). Once the finding is judged, expired or resolved, what it is follows: `true`, `false: wrong claim`, `not exploitable: mitigated`, `false: checked elsewhere (2 locations)`, `true, resolved` |
| The votes | One mark a lens, a disc for a vote that kept it, a ring for one that rejected it and a struck ring for one that gave no answer |
| Beside them | The votes in words: `all three keep it`, `defenses dissents`, `impact and defenses dissent`, `impact failed (503)`; under those, the confidence and the profile, `high, access-control`, or the profile alone for a finding the panel did not keep |

By file, a heading over a file's findings names it, and across projects it names the project before the file: `storefront  src/cart/place.ts`. A finding in the part of a diff that no header names is under quorum's `(no path)`, and a file that goes on over two pages keeps one heading. In any other order the file stands under the claim, after the project across projects.

Under 940 pixels the votes and their words come under the claim, with the menu at the right of the first line, and the list never scrolls sideways, at 320 pixels either. A person's density choice sets the room above and below each row. Under the list, a line says what the queue leaves out and which run it reads: `unreviewed findings are always shown · 2 discarded hidden · run #1 of 3333333 is a full result`, or `a public view`, and the line `Proof: none validated, no validator runs on this platform yet.` The queue reads 50 findings at a time: `Show more findings` reads the next page.

A queue with nothing to show says why, under an empty half circle of seats, and offers what helps: `No result yet. Upload one: run quorum with -f json, then drop the file on Upload.` for a project with no run, with `Upload a result`; `No kept finding in 1 read run; 2 discarded.` for a project whose runs kept none, with `Show discarded findings`; and `No finding matches these filters.` for a filter that keeps none, with `Clear filters`. A queue that did not load says so, with a `Reload` that asks for it again.

### Triaging one finding

The menu of a row, named `Triage #<n>`, offers `Mark true`, `Mark false…`, `Mark not exploitable…`, `Set back to undecided`, `Resolve` (`Reopen` for a resolved finding) and, last, `Open finding #<n>`. `Mark true`, `Set back to undecided`, `Resolve` and `Reopen` are recorded at once. `Mark false…` and `Mark not exploitable…` open a dialog each, `Why false?` and `Why not exploitable?`: each opens on a `Reason` of framed choices (a row is its own label) and a note of two lines, which is optional and holds 2,000 characters. `Record false` and `Record not exploitable` are never disabled: pressed with no reason chosen, the button records nothing, says `Choose a reason.` under the choices and puts the focus on the first, and the sentence goes once a reason is chosen. `Checked elsewhere` asks `Where is that code?`, 1 to 16 places, one a line, each `path:start-end`. `Cancel` and `Escape` close a dialog and record nothing, and a refusal of the platform is said in the dialog, which stays open.

A toast draws a check before what it says, and its `Undo` as an outline button. It says what was recorded, `Recorded: true.`, `Recorded: false: wrong claim.`, `Recorded: resolved.` or `Recorded: reopened.`, and offers `Undo` for 8 seconds, which records what the decision replaced, `undecided` where nothing was decided, following the decision just made. A person who can only read has no checkbox, no menu and no bar, and is told `Your role, viewer, cannot decide: a triager or an admin can.` if the platform refuses a decision.

Each decision sends the run the person was shown and the decision it follows, so that two people deciding at once get the [conflict](#two-people-deciding-at-once). For a decision of the menu that is recorded at once, the queue says `Someone else decided this finding since you opened it: the page now shows their decision.` and shows it. A dialog of one finding [stays open with what was typed](#in-the-web-app).

**A finding decided from the queue stays in it.** Its row stays where it is, and its pill and the line under its claim say what holds now, so that the next decision follows the right one. The queue is read again when the person asks: by a change of the filter or of the order, by a reload, or by coming back from a finding.

### Triaging several: a batch

Ticking a row's checkbox selects it, and a click with `Shift` selects every row from the last one ticked, as a list of mail does. `Select all shown` selects the rows shown. From the first row selected, a bar named `Selected findings` stays at the foot of the window (where the window holds fewer than 18 times the size of the text, it stands at the end of the list instead): `<n> selected`, the actions of the row's menu as buttons in shorter words, `True`, `Not exploitable`, `False`, `Set undecided` and `Resolve` (`Reopen` only when every finding selected is resolved), and `Clear`. When every row shown is selected and more match the filter, up to 100, `Select all <t> matching this filter` reads the rest in one request and selects them all. After a change of the filter or of the order, the rows shown are the ones before until the list is read again, and that button waits until it is.

An action decides the findings selected in one request, each with the decision and the run its row showed (the [batch](../95-reference/10-api.md) of the API), and `False` and `Not exploitable` open the dialogs, titled `Why false? (3 findings)` and `Why not exploitable? (3 findings)`. The toast says `Recorded true on 3 findings.`, with `Undo`, which takes the batch back with one request for each group of findings that held the same decision before, each following the decision just made. Where others decided some findings first, the toast says `Recorded on 2 of 3: 1 finding was decided by someone else since you loaded them. The queue now shows their decisions.`, and those rows show the other person's decision; where a project was archived, a finding is gone or a finding was merged into another since, `Recorded on 2 of 3: 1 finding could not be decided; the queue now shows them as they are.` A batch of more than 100 findings is not sent: `At most 100 findings at once: narrow the filter.` The decisions of a batch are recorded one by one, each in a transaction of its own: a finding that is not recorded changes nothing of the others.

### Across projects

`/findings` is the queue of every active project the person holds a role on: the same list with each project named, a `Project` choice in the sentence, and each finding linked to its project's page. A decision is made in the project of the row, and one batch may hold findings of several projects. The numbers of two projects' findings are their own, which the project's name tells apart. By file the list takes one project after another, in the order of their slugs, and goes by path and then line within each, so that a path two projects hold is headed once under each.

A person may decide on some projects and only read others. A row of a project they only read has no menu, and the bar counts what they may decide of what they selected: `3 of 5 selected: you cannot decide 2 of them.` Its actions decide those 3 and leave the others as they are. With none to decide it says `5 selected: you cannot decide them.` and offers `Clear` alone.

### The keys of the queue

The list is a grid with one tab stop: `Tab` enters it and leaves it, and the arrows move inside. `Up` and `Down` move a finding, keeping the column (a file's heading is no stop, and `Up` from the first finding reaches `Select all shown`); `Left` and `Right` move among a row's checkbox, claim link and menu button; `Home` and `End` go to the first and last of the row; `Ctrl+Home` and `Ctrl+End` to the first and last row; `Page Up` and `Page Down` by 10 rows, and a move past the last row loaded reads the next page and goes on. `Space` ticks the checkbox in focus, `Shift+Space` selects the row from any of its controls, and `Enter` opens the claim's finding or the menu. While a menu or a dialog is open, the keys are its own, [as the accessibility page says](./45-themes-and-accessibility.md#the-keyboard). Where a decision takes the focus's control away, as the bar a batch hides, the focus goes to the grid, and a dialog gives it back to what opened it.

### The finding page in the browser

The page reads the finding as its code: the claim stands under the line it cites, and the panel that voted on it stands beside the code. It is two columns from 940 pixels, one below, and it decides with buttons and radio buttons: the person's keys are the browser's and the kit's, and no letter decides anything. Over it, a line holds `Findings`, which leads back to the list the person came from, with its filter and sort, the finding's number, and the pager: `<i> of <t>`, `Previous` and `Next`, for the finding's neighbours in that list. The address' `q` and `sort`, which the queue writes into its links, go to the platform with the finding and on to the neighbours' links, so that `Next` walks the filter and the sort the person works in, **past the 50 rows the queue had loaded**, and at the start and the end of the list the button with nowhere to go is drawn disabled, not left out, so that the pager keeps its place: the focus goes to the other button when the one pressed becomes disabled, or to the page's heading when both are. A finding the filter no longer lists, because the person just judged it out of `judgement:undecided`, says `<t> in the list` in place of its place, and keeps its `Next`. A finding opened from the queue across projects carries the filter less its `project` words, so that the pager walks that finding's own project. While the next finding loads the last one stays drawn, its form, its buttons and its banners out of reach, so that nothing is decided against a finding the person has left.

**The code** is the finding's evidence, under its file and `in <function>`, numbered by quorum's rule (a file-level finding's rows have no number), with the row of the cited line filled with a colour of its own. It is cut under that row for the claim, and each of the two parts scrolls sideways on its own and takes the focus, so that a keyboard reaches a long line. Its last line says `the quoted code is in these lines` or `the quoted code is not in these lines`, each with its mark: the quote is looked for in all of the evidence, so it may stand on another row than the cited one.

**The claim** is the page's heading, under a rule in the colour of its judgement. Under it, where it comes from, `Found by <profile> under <category>, rule <rule>.`, the rule said when it is not the category, and what the panel made of it: `The panel's confidence is high.`, `The panel left it unreviewed.` or `The panel discarded it.`. Then comes the form, or what already holds.

**The form** is a choice of `True`, `Not exploitable` and `False`, and one button that records, which reads `Record the judgement` until a choice is made and then what it records, `Record it as true`. `Not exploitable` and `False` open their reasons under the choices, as `Why not exploitable?` and `Why false?` of the queue's menu ask them: the reason, the places for `checked-elsewhere`, a note, and after how many days a not exploitable judgement expires. The button is never disabled: pressed with nothing chosen it says `Choose a judgement.` and the focus goes to the first choice. A refusal is said under the form, which keeps what was chosen and typed. A toast says `Recorded: true.` and offers `Undo` for 8 seconds.

**A judged finding** says what holds in place of the form: the judgement's mark and words, `False: checked elsewhere`, who judged it and how long ago (`judged it on <date>` past 30 days), `It expires on <date>.` or `It never expires.` for a not exploitable one, the note and the places. A person who may decide it, on a project that is not archived and a finding that was not merged, also has `Judge it again`, which opens the form with nothing chosen and a `Cancel` beside its button; when the page reads the finding again and another judgement was made meanwhile, a form with nothing chosen closes, so that who made it is read first, and one with a choice [stays and says theirs](#in-the-web-app). A not exploitable judgement that expired says `Not exploitable expired on <date>, so it is undecided again.` over the form. A viewer reads `Your role, viewer, cannot triage: a triager or an admin can.` in the form's place, and an archived project's finding has no form.

**A suppressed finding** has a banner over its code, `Suppressed by <name> until <date>.`, then what ends it before that: `It is out of the list until then, or until the line it cites changes.` (`its file changes` for a file's re-check), and `until a person lifts it` where it has neither a date nor a re-check. For a person who may decide, the banner holds `Lift the suppression`.

**The panel** stands beside the code, and under it on a narrow screen. It counts the votes, `2 keep it`, `1 rejects it` and, when a vote failed, `1 failed`, then gives a lens a row: the mark of its vote, the lens and `keeps it`, `rejects it` or `failed: <quorum's words>`, and its reasoning, cut after six lines with `Show all`. From 940 pixels a wire goes from the cited line, or from the claim when no line is cited, to the mark of each vote: a full line for one that keeps, a dashed one for one that rejects, and none for one that failed. The wires say nothing the words do not, and a screen reader is not told of them.

A decision that needs no reason is recorded at once, and so is the lifting of a suppression; `Suppress` opens [its dialog](#suppression), which the page reads when it is first asked for. The queue's menu and a batch do not suppress. A suppression's toast says `Recorded: suppressed.` or `Recorded: suppression lifted.` and has no `Undo`: the other button is its way back. While a decision is recorded the buttons of the form, of the acts and of the banner wait, not those of a proposal, and the one pressed says `Recording…`. After one, the verdict, the decisions, the pager and the count beside `Findings` in the bar are read again from the platform. The focus never goes to the page's body: when what was pressed is replaced, the form by `Judge it again`, `Resolve` by `Reopen`, the focus goes to what took its place, as it does when a dialog closes after recording, and after the conflict of an act, where the toast says `Someone else decided this finding since you opened it: the page now shows their decision.` and the page shows the decision that won. The form and the dialog of a suppression [keep what was typed](#in-the-web-app).

The page keeps no state of one finding for the next: when the person moves with `Previous` or `Next`, or to another project's finding, what was chosen in the form, a dialog left open, a recording in flight and the `Undo` of a toast are dropped, and an answer that comes late for the finding the person left is ignored. A finding the project does not hold says `No such finding.` with `Back to the findings`, which keeps the filter.

### What is known of a finding

Under the code, `What is known of it` holds a line a fact, each only when the finding has it:

- **Status**: `open` or `resolved`.
- **Place**: `<file>:<line>`, with `(cited at line 86, moved to its quote)` when the quote was found elsewhere than the voters cited, the file alone or `(no path)` as in the list, and, for a run a CI job submitted, `View on <host>`.
- **First seen** and **Last seen**: `run #<n>`, a link to the run, the last with `, found in <r> runs`.
- **Identity**: the finding's [identity](#findings-followed-through-an-edit).
- **Profile**: `<profile>`, with `advisory` and `unmeasured`, only for a profile that is one of them.
- **Scanner**: what reported a [scanner's candidate](#what-changes-by-profile).
- **Tests**, when the result measured it: `the cited line: partial`.
- **Related code**, the code the voters were shown beside it: `src/db/client.ts:10-24, the definition of query`, `src/routes/items.ts:31-40, a caller of runQuery (cut)`, and `(read at <commit>, <the merge base | HEAD | the reviewed commit>)` for where it was read, taken from the page's own fields, or `none: <quorum's words>`.
- **Proof**: `not validated: no validator runs on this platform yet`.
- **Decisions**, the newest first, each as `<what it decided> · <who> · <how long ago>`, a judgement's with its mark, then `· expires <date>` for a not exploitable one (`· never expires` where an admin decided it has no date) and `· in a batch of <n>` for a decision a batch made, `<n>` counting those it made on this project, with its note under it, or `None yet.`; a suppression says itself, `Suppressed by <name> · until <date> · re-check when its row changes · <how long ago>` (`never expires` where it has no date), its lifting `Suppression lifted by <name>` or `Suppression lifted by the rule: its row changed in run #<n>`, and one that ran out of its days has `Suppression expired on <date>` over them, with no time.

Under the facts stand the acts that are not a judgement, for a person who may decide, on a project that is not archived and a finding that was not merged: `Set undecided`, when a judgement holds, `Resolve` or `Reopen`, and `Suppress`, for a finding that is not suppressed.

Beside them, or under them on a narrow screen, **Its history**, `<r> runs`, is [the history](./20-runs-and-history.md#the-history-line), newest first, each run's `#<n>` a link to that run and each path in a monospaced face, the first ten and `Show all <r> runs` for the rest, among them `#14 not seen, the run had a gap (<reason>), so no evidence`, `#13 not seen, the profile asked its finder nothing, so no evidence` and `#15 not seen, no <scanner> report was read, so no evidence`.

Every text of a result or of a person, a summary, a path, a rule, a quote, a note, is drawn as text and never read as markup.

### What changes by profile

| Profile | What the page shows |
| --- | --- |
| `security` | Its lenses as the result names them (`reachability`, `impact`, `defenses`), a CWE category, and related code when the verdict has it |
| `code-review` | `real`, `introduced`, `consequential`, and `advisory` in `Profile`, since its `failOn` is `none` |
| `best-practices` | `asked`, `absent`, `introduced`; the rule's id (`rule io-errors` under the claim), the result holding no rule's text; the cited line's coverage beside `absent`'s vote; `unmeasured` |
| `performance` | `visible`, `hot`, `unmitigated`; its rule's id; related code for `hot`; `unmeasured` |
| `access-control` | `unguarded`, `exposed`, `restricted`, a CWE category, related code for `unguarded` and `exposed`, and `advisory` |
| `ci-workflows` | `outsider`, `gains`, `unguarded`, a CWE category, and `advisory` |
| `llm-apps` | `steered`, `gains`, `unguarded`, a CWE category, related code for `steered` and `unguarded`, and `advisory` |
| A profile of the team's own | Its lenses and categories as its result writes them, and `advisory` when its `failOn` is `none` |
| A profile that extends another | Its own id and lenses, and nothing of its base, which a result does not record |
| A scanner's candidate | In `Scanner`, `<scanner>, rule <ruleId>`, then `, file-level` and `, marked suppressed in its report, which quorum does not honour` when so |
| A public view | `the public view withheld reasoning and the finder's discarded findings` once: under the panel's count, or where the code would be when the result holds none |

`Profile` says `advisory` for any profile whose `failOn` is `none`, and `unmeasured` for the two built-in profiles whose rules measure nothing. A profile that is neither has no such line, its name standing under the claim.

## Three axes

A person decides a finding on three axes: its judgement, its lifecycle and its [suppression](#suppression). Each is its own chain of decisions, and what holds an axis now is the last decision of its chain.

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

A decision that is none of these is answered 422 `decision.invalid`, whose title is `<field>: <rule>`: `reason: false needs wrong-claim or checked-elsewhere`, `locations: checked-elsewhere needs 1 to 16, each path:start-end`, `reason: not-exploitable needs not-in-execute-path, not-controllable or mitigated`. No other judgement takes a reason, and only `checked-elsewhere` takes places. A decision for a project that is archived is refused, whatever it says: 409 `project.archived`, whose title is `<slug> is archived: it takes no new result.` A body that holds a field the API document does not list is answered 422 `decision.invalid` as well, `body: only the fields the API document lists`, so that a misspelt field is never a decision recorded without it. The third axis, the suppression of a finding, is [below](#suppression): it takes no reason and no places.

### The lifecycle

The lifecycle is `open` until a person resolves the finding, `resolved`, and `open` again when a person reopens it. **One run that does not see a finding never resolves it**: a person resolves it by a decision, or the project's [rule](#a-rule-that-resolves) does, when an admin set one, after a number of complete runs on the default branch that did not see it.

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

The body holds the fields below and no other. `never` is the one a person leaves out: it is `true` for an admin's not exploitable judgement that never expires, [below](#when-a-judgement-expires), or for an admin's suppression that never expires and has a re-check, [below](#suppression). `recheck` is a suppression's alone.

The answer is 201 with the decision: its `id`, the `axis`, `value`, `reason`, `locations` and `note`, who made it, `decider.name`, when, `createdAt`, when it expires, `expiresAt`, and the decision it follows, `supersedes`. A decision is made by the person who is signed in, and is dated by the platform. Nothing a decision names can change it afterwards: the platform's role can read a decision and add one, and can neither update nor delete one.

**`follows` is the decision of the axis the person was shown**, or none when they were shown none. A decision follows the one it replaces, so an axis is one chain, and a finding's page says for each decision which decision follows it: `supersededBy`. That is read from the decision that names this one, and nothing writes it.

**`run` is the run whose occurrence of the finding the person was shown**, which the finding's page and the queue's row name. The decision keeps that run's occurrence as its evidence, [below](#what-a-decision-keeps). A run that holds no occurrence of the finding, a number no run has included, is answered 422 `decision.invalid`, `run: the number of a run that holds an occurrence of this finding`. When `run` is left out, the decision keeps the finding's last occurrence at the time it is recorded, which is not what the person saw if a run was read since their page loaded.

**`elapsedMs` is how long the person took**, from the finding's page loading to the decision, measured by the app. It is kept from 0 to 86,400,000 milliseconds: a negative time is kept as 0, and a time over a day as a day.

## When a judgement expires

**A not exploitable judgement holds for the days the organization set, 180 until an admin sets others.** The decision says when, `expiresAt`, that many days after it was made. From then the judgement reads as `undecided`, with `expired: { on }`, and the queue's `judgement:undecided` keeps the finding again, so that a mitigation nobody checked since is looked at again. The expired decision is still the last of its chain, and the next decision follows it. No other judgement expires.

**The days are the organization's, set by an admin.** The platform page ends with `How long a decision holds`: two sentences with a field each, `Not exploitable holds for <n> days.` and `A suppression holds for <n> days.`, each 1 to 3,650 days, and `Save`. `GET /v1/settings/triage` answers `{ "notExploitableDays", "suppressionDays" }` to every role that reads findings, since the dialogs that record a judgement say how long it holds; `PUT /v1/settings/triage` needs `settings.write`, which only an admin holds, and answers 422 `settings.days-invalid`, `Each expiry is 1 to 3,650 days.`, for a day count outside the bounds. A decision takes the days at the time it is recorded and keeps the time it expires at, so that a change of the days reaches no decision made before it. The `Why not exploitable?` dialog says `It expires after <n> days, then reads undecided again.` with the organization's days, read each time it opens: it says nothing while it reads and `Loading the expiries…`, in a status region, after 300 ms, and says so with a `Reload` when it did not load, and none of it stops the person from deciding. An admin's dialog of a single finding has the checkbox `Never expire` besides, which sends `"never": true` and changes the line to `It never expires.`; a triager's has none, and neither has a batch's, whose request takes no `never`.

**An admin may decide that a not exploitable judgement never expires.** The decision then carries `"never": true`, and the answer has no `expiresAt`: the judgement holds until a person decides again. Any other role that sends it is answered 403 `decision.never-needs-admin`, `Only an admin decides that a decision never expires.`, and so is a decision on an alias, 409 `finding.merged`, before it is read. Only a not exploitable judgement and a suppression take `never`: sent with any other decision it is 422 `decision.invalid`, `never: only a not-exploitable judgement or a suppression takes it`.

## Suppression

A person suppresses a finding to take it out of the queue until a reason to look at it again comes. The suppression is the third axis of a finding, `none` or `suppressed`, decided as the other two are (`decisions.write`, which a triager and an admin hold) with `"axis": "suppression"`. **It hides this finding and no other:** a finding of the same file, category or function is not suppressed with it, and a finding that a later run makes anew is its own, whatever [a proposal](#a-proposal) says of it. The body holds `value`, `suppressed` or `none`, `recheck` and `never` as below, and `note`; a reason or places are 422 `decision.invalid` (`reason: a suppression takes none`), as is a `value` that is neither (`value: the suppression is none or suppressed`) and a batch (`axis: judgement or lifecycle`: [a batch](#triaging-several-a-batch) decides the judgement and the lifecycle alone).

**What it hides.** A suppressed finding is left out of the queue's default list, `suppression:none`, and out of the counts of work to do: the `undecided`, `true`, `false`, `notExploitable` and `unreviewed` counts of the summaries and of the open groups, the oldest open finding, the findings shown 14 days or more without a decision, and the proposals that wait for an answer when their new finding is the suppressed one. **The counts of what is open hold it**, and say how many are suppressed: `suppressed` is a count of its own, which the others add up to `open` with, the key of a dashboard's half circle and a row of the projects page say how many are suppressed, and the queue says under its list `2 suppressed findings are not listed.` with `List them`, which writes `suppression:suppressed` into the filter, so that the suppressed findings are one click away and are never lost. The graph of how often the kept findings held holds a finding whatever its suppression says: a suppression says nothing of whether a claim held.

**What ends it.** Every suppression ends by its date, and may end sooner by a re-check.

- **The date.** It holds for the days the organization set, `suppressionDays` (180 until an admin sets others, [above](#when-a-judgement-expires)), counted from the time it is recorded; the decision keeps the date, `expiresAt`. From then the finding reads as not suppressed, with `expired: { "on" }` on its page, and the queue lists it again. Nothing is recorded when it expires: the decision stays the last of its chain, the decisions list says `Suppression expired on <date>` over it, and the next suppression follows it.
- **The row.** `recheck: "row"`: a later run whose occurrence of the finding cites another row of the code than the one the suppression was made on lifts it. The row is kept as a SHA-256 of its text with trailing white space trimmed, so that a run that only moves the row or changes the lines around it lifts nothing, and a finding a later run does not find holds its suppression. This is the default of the dialog.
- **The file.** `recheck: "file"`: a later run whose result is a review of a range, a diff, that lists the finding's file among the files it reviewed for the finding's profile, in whatever status, lifts it, whether or not the run found the finding again: a file that changed may have fixed it. A review of paths, or of a working tree, says nothing of what changed and lifts nothing.
- **The date alone.** No `recheck`: it holds until its date.

**What a re-check does.** It records a decision of its own, `none` with `deciderType` `rule`, naming the re-check, `recheck`, and the run whose reading fired it, `run`, after the suppression it lifts, in the transaction that reads the run. The decisions list says `Suppression lifted by the rule: its row changed in run #20` (`its file changed in run #20`). A rule never overrides a person: when a person decides the same finding at the same time, the rule leaves that finding be, and the person's decision stands. A finding that was merged into another is lifted as the finding it was merged into, which the queue reads: a rule never writes a decision of an alias.

**Never expiring.** An admin may send `"never": true` for a suppression that has a re-check: it then has no `expiresAt`, and the decisions list says `Suppressed by <name> · re-check when its row changes · never expires`. With none it is 422 `decision.never-needs-recheck`, `A suppression that never expires needs a re-check: its row or its file.`, since nothing else would end it. The refusals come in this order: a finding that was merged into another is 409 `finding.merged`, whatever the decision says of `never`; then another role's `never`, with a re-check or without one, is 403 `decision.never-needs-admin`, as a not exploitable judgement's is; then an admin's `never` with no re-check is the 422.

**Lifting it.** A person lifts a suppression with a `none` decision, which follows the one that holds the axis, as any decision does: the finding page's `Lift the suppression`. The decisions list says `Suppression lifted by <name>`.

**In the browser.** `Suppress` opens `Suppress #<n>`: `A suppressed finding leaves the queue until its suppression ends. It hides this finding alone.`, then `Until <date> (<n> days, the organization's setting)`, read from the platform each time the dialog opens, which says nothing while it reads and `Loading the expiries…` after 300 ms, and, when it did not load, says so with a `Reload`: none of it stops the person from suppressing. The `Re-check` is a group of three, `When its row changes: the line of code it cites`, `When its file changes: any line of it` and `On the date alone`, the first chosen; an admin also has the checkbox `Never expire (a re-check is then needed)` beside them, which the dialog refuses together with `On the date alone` before it asks anything, and which changes the date line to `It never expires.`. The `Note` is at most 2,000 characters. `Escape` and `Cancel` close the dialog and give the focus back to `Suppress`; a refusal is said under the re-checks, and the focus goes to the one chosen. Its code is read when it is first asked for, so that a finding page that suppresses nothing never loads it; when it did not load, a toast says so with `Reload`.

## A rule that resolves

A project has no rule until an admin sets one, in [the section `Rules` of its settings](./05-projects.md) or with `PUT /v1/projects/{project}/rules`: **a finding is resolved once N complete runs on the default branch did not see it**, N from 2 to 20. A project that has no default branch cannot have one, 422 `rules.needs-default-branch`: the platform has no branch to count the runs of.

**A run counts when** it was read, a CI job submitted it (its provenance is `ci`), its `ref` is the project's default branch, `refs/heads/<default branch>`, and the event that started the job is `push`, `schedule` or `workflow_dispatch`. A run a person uploaded, a run of a pull request, a run of another branch, and a run that was stored unread or refused count for nothing: they neither resolve a finding nor stand in the way of one. A pull request's review therefore never removes work from the queue, and [results from CI](./25-results-from-ci.md#a-rule-needs-a-review-of-the-default-branch) says what the job must run on for a rule to have runs to count.

**A finding is not seen by a counting run** when [its history](./20-runs-and-history.md#the-history-line) says `not seen` for it: the run reviewed the finding's file whole, in the finding's profile, and holds no verdict of it. A run whose silence is no evidence, because the file was left out, reviewed in part or unreviewed, or the run had a gap, is skipped: it counts toward nothing, and it does not start the count over. A run that finds the finding again starts the count over, whatever its provenance, and so does the newest run that a resolution of the rule's names as one that did not see the finding: the rule never resolves a finding again with an absence it used. The rule resolves a finding when the run that was just read counts, does not see the finding, and the N counting runs that did not see it, that run included, follow one another, the runs that say nothing of it set aside.

**What it records**, in the transaction that reads the run, is a decision of the lifecycle: `resolved`, `deciderType` `rule`, naming the rule, after the decision that held the axis, with the evidence that made it: `after`, N; `branch`, the default branch the runs were counted on, as it was; and `absences`, each of the N runs, oldest first, `{ "run", "file" }`, with the file that run reviewed whole. The decisions list says `Resolved by the rule after 3 complete runs on main: not seen in runs #15, #16 and #17 (src/a.ts reviewed whole)`, with no name, since no person decided it. Each absence is therefore logged: a person can read which runs the rule relied on, and that line stays as it was whatever the rule is later set to.

**It reads the lifecycle alone.** A finding whose judgement is `true` or `not-exploitable`, or that is suppressed, still resolves: the rule says the code no longer shows it, and the judgement and the suppression stay as they were. A finding that is already resolved, by a person or by the rule, is not resolved again, and a finding that was merged into another is never given a decision of the rule's own: the finding it was merged into is resolved or not.

**A rule never overrides a person.** When a person decides the same finding at the same time, the rule leaves that finding be and the person's decision stands, as [a re-check](#suppression) does.

**Reopening.** A finding that the rule resolved, and that a later run finds again, is reopened by the rule: an `open` decision of the lifecycle with `deciderType` `rule` and the evidence `foundIn`, the run that found it, which the decisions list says `Reopened by the rule: found again in run #20`. Any run counts for it, an upload or a pull request's too, since a finding that is found again is open, but a run numbered before the last of the absences that resolved it does not: a result that is read late, and whose run was numbered before those absences, is the history of the finding and reopens nothing. It happens while the project has a rule and when it has none, so that taking the rule away strands no finding the rule resolved. **A finding a person resolved is never reopened by the rule**, and a person's reopening is their own decision, which the rule respects by never using an absence twice: it counts only the runs after the newest run that its own resolution of the finding named, as it counts only the runs after the last that found the finding. A finding the rule resolved after runs 2, 3 and 4, and that a person reopened, is resolved by the rule again by the third complete run after run 4 that does not see it, with those three runs as its absences, and not by the next one. A person's reopening of a resolution a person made changes nothing of the count.

**Changing it.** Setting another N, or taking the rule away (`"resolveAfterRuns": null`, which the settings page does when its box is cleared and saved), changes no decision the rule made. A project that is archived takes no change to its rule (409 `project.archived`) and no run, so that its rule counts nothing.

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

A 409 can also be `project.archived`, a plain problem with no `current`: the project was archived since the person opened the finding, and an admin restores it on [the projects page](./05-projects.md).

Or it can be `finding.merged`, `This finding was merged into another; record the decision on that one.`, a plain problem as well, whose `detail` names the finding it was merged into: the finding was confirmed as another's, an alias (see [a proposal](#a-proposal)), and the older finding answers for both, so the decision is that one's to record. The finding is read under a lock that a confirm of it needs too, so that a decision and a confirm at once either refuse the decision or record it before the merge, and never after.

### In the web app

What a person typed is not lost to a conflict, except in a batch. The form of a finding's page, its `Suppress` dialog, the queue's `Why false?` and `Why not exploitable?` dialogs of one finding and the same two dialogs of a [blind label](./34-blind-labels-and-exports.md)'s card stay open, with the choice, the reason, the places and the note as they were, and say above their button `Decided meanwhile: false: wrong claim, by Ada Lovelace.` (that decision in the words of the toasts, and `by the rule` for a decision no person made), then `What you wrote is kept. Record it over that decision, or cancel.` A decision names who made it by a display name alone, so these words never say it was someone else: it may be your own, made in another tab or by a press whose answer was lost. The button reads `Record it over that decision`, and what it records follows the decision that is named there, and no other: a decision made since is another conflict, which names that one. `Cancel` records nothing, and the page, the row or the card shows that decision. A conflict that names no decision says `This finding was decided meanwhile.` and reads the finding again, which names it.

The finding's page says the same, before any press, when it reads the finding again and another judgement holds while one is chosen in the form; a form with nothing chosen closes, so that who judged is read first. A press that fails says it too, when that read came while the platform had not answered.

After a refusal that no other press gets past (an archived project, a role that may no longer decide, a finding gone or merged into another), what was typed stays where the page still draws it, their decision stays said, and nothing offers to record over it. A dialog of the queue drops the notice when the person may no longer decide.

The decisions that are recorded at once (`Resolve`, `Reopen`, `Lift the suppression`, `Set undecided`, `Mark true`, and a label's `Record it as the judgement` for `true`) hold nothing typed and say so in a toast. Where the `Judge it again` form holds a choice, only `Set undecided`, and the `Undo` of a judgement, say it above the form's button instead; `Resolve`, `Reopen` and `Lift the suppression` always say it in a toast. A batch's dialog does hold a reason, places and a note. It closes once the batch is answered with its outcomes, and what was typed is not kept for the findings that were decided meanwhile, which [its toast counts](#triaging-several-a-batch); a batch that is refused, or gets no answer, keeps the dialog open with what was typed.

## Findings followed through an edit

A finding is its fingerprint, and a fingerprint holds the code of the row a verdict cites, so an edit of that row makes a finding the platform has not met. The page says what it makes of each, in its fact `Identity`:

- **`exact`**: the finding is its fingerprint, and every run that found the fingerprint is one of its runs. A push that only moved the code to another line changes nothing: it is the same finding, [as the runs page says](./20-runs-and-history.md#the-key). A finding that others were merged into says so, `exact, with #130 merged` or `exact, with #130 and #131 merged`.
- **`possibly the same as #123`**: a finding has the profile, file, category and function of an older one that the run did not find, and the platform asks whether an edit moved it. It does not decide: the new finding is undecided whatever the older one holds, and nothing joins until a person answers. The page says it on either side of the pair, and names the other.

The finding's page of either side draws **Possibly the same finding** over its code. On the new finding it says `This finding may be #123 after an edit: the same profile, file, category and function, handleUpload. Confirm to make them one finding, keeping #123's history and triage; split to keep them apart.`, and on the older one `#130 may be this finding after an edit: …`. Under it the two findings stand side by side, one over the other on a narrow screen, each as `#130, new in run #20` or `#123, last seen in run #19`, with its place and its claim over its code, which is text to read and nothing to press. A person who may decide, a triager or an admin, has two buttons; a viewer reads `Your role, viewer, cannot confirm or split: a triager or an admin can.`, and an archived project's page has neither.

- **`Confirm: one finding`** asks first, in a dialog, `Make #130 part of #123?`: `#130's runs join #123's history; #123's triage holds. This cannot be taken back from the page.` `Make them one` answers, `Cancel` and `Escape` ask nothing and give the focus back to the button. The new finding becomes an alias of the older, and a toast says `#130 merged into #123.`
- **`Split: two findings`** asks nothing, since it moves no history: both findings stay as they are, the pair is never proposed again, and a toast says `#130 and #123 kept apart.`

An answer takes the focus to the page's heading, since the buttons leave with the proposal. What a confirm keeps is the older finding's: its number, its decisions, its judgement and its lifecycle hold, and its history lists the runs of both findings, so that the finding is counted once, in every queue and every count. The alias keeps what it held, unread, and leaves every list. Its page, opened from an old link or a person's bookmark, says `Merged into #123 by Ada Lovelace on 2026-12-12.` with `Open #123`, and draws no form and no button that decides. A decision sent from a page that was open before the merge is refused with a toast that says `This finding was merged into another; record the decision on that one.`, and the page reads the finding again, so that the banner with `Open #123` takes the place of the form and the buttons, and a dialog that was open closes. That is not a `decision.conflict`, which redraws what holds with the decision that came first and leaves the rest of the page as it was. There is no way back from a confirm in the page.

Two places ask for the answers. **What else needs a person**, on a project's dashboard, has a line `3 possible matches to confirm` (`1 possible match …`), after the runs that need a look and before the findings nobody judged, that opens the queue at `status:all judgement:all identity:proposed`, where each proposal is two rows. On the projects page the matches of every project are one line, which opens the queue across projects at the same filter and also says how people have answered the others, `20 possible matches to confirm. Of the 19 people decided, 14 were one finding and 5 were two.`; with none to confirm that sentence stands under the part, and with none decided there is no sentence. They are read from `GET /v1/stats/proposals`, [of the aggregates](../95-reference/10-api.md#the-aggregates). The sentence is never a bare percentage: how many people decided comes first, which says how far to trust the rest.

## A proposal

When a run's read makes a finding that has the profile, file, category and function of an older one the run did not find, the platform asks whether they are one finding that an edit moved. The new finding is undecided whatever the older one is, and nothing merges until a person answers. `GET /v1/projects/{project}/findings/{finding}/proposals` lists the proposals a finding is on either side of, the new finding as `finding` and the older as `candidate`, each with its `state`: `pending`, `confirmed`, `split`, or `superseded`.

A person with the right to decide, a triager or an admin, answers a proposal that waits, from either finding's page:

- **Confirm**, `POST .../proposals/{proposal}/confirm`: the two are one finding. The new finding becomes an alias of the older, and `mergedInto` says so. Nothing it holds is rewritten: its occurrences stay its own, and its decisions stay in the record, unread, and it takes no new one: a decision on it is 409 `finding.merged`. The older finding answers for both: its decisions hold, its `history` lists the runs of both, its last run, its last seen and its count of runs are the later and the sum of the two, and a later run that finds the alias's fingerprint is counted for it. The alias leaves every queue, list and count, so that one finding is counted once. Another proposal that waits with the alias as its candidate names the older finding from then on, since what its new finding may be is what the alias was: a finding edited twice before anyone answers is not lost to the order the answers come in. One that cannot be pointed there is `superseded`, which says that its candidate was merged into another finding and the pair could not be pointed at that one: its new finding is the older finding itself, or a person answered that pair already. When the older finding is merged in its turn, its aliases become the new one's, so that an alias is always merged into a finding that is merged into none.
- **Split**, `POST .../proposals/{proposal}/split`: the two are two findings. Both stay as they are, and the pair is never proposed again.

The body is a JSON object, `{}` or `{ "elapsedMs": 4200 }`, and is required as a decision's is: a request with no body at all is 400 `request.invalid`. `elapsedMs` is kept as a decision's time is. An answer is the proposal. Of two people who answer at once, the first is answered 200, and the second 409 `proposal.decided`, `The proposal was confirmed or split already.`, whichever answers they were. A proposal one of whose findings was merged into another since, which a confirm of another proposal does, is 409 `proposal.merged`, `One of the two findings was merged into another since.`: so is a confirm that read a proposal before such a confirm pointed it at the older finding, and the page reads it again. A proposal of another finding, or none, is 404 `proposal.not-found`, `No proposal of this id for this finding.`, and a project that is archived takes no answer: 409 `project.archived`.

## What a decision keeps

A decision keeps the occurrence of the finding it was made on, so that it is read as it was made even when later runs change the finding. That is the occurrence of the run the person named in `run`, which is what their page showed, and, when they named none, the finding's last occurrence at the time the decision was recorded:

- **The run**, its number and the SHA-256 of its result, which names the exact bytes.
- **The occurrence** of that run: its list, line and cited line, its summary, its evidence and the row of it that counts, whether the quote matched, its votes kept and total, its confidence and its function, and its votes, each as the lens, whether it kept, and why it gave no answer.
- **The proof**, `validation`, which is empty in this version: no validator runs on this platform.

Beside it, the decision keeps who decided it, a person, when, and how long they took (a decision of a batch keeps its batch instead of the time it took), and, in the finding's page, which decision follows it.

## Next

[Dashboards and graphs](./15-dashboards-and-graphs.md)
