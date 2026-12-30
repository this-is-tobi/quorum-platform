# Blind labels and exports

This page says how to measure the panel with labels, how to take [a project's findings to another tool](#exporting-the-findings-of-a-project), and how to take [its labels to `quorum bench`](#exporting-the-labels-for-quorum-bench).

How often is the panel right? The decisions of a project cannot say: whoever decides a finding has read its level and its votes, and reads the claim in their light. A **blind label** is what a person says of a finding's claim before the platform shows them what the panel said of it, so the two can be compared.

Labelling needs `decisions.write` on the project, which [a triager and an admin hold](./30-roles-and-members.md#the-three-roles).

## What you are shown

| Shown before you answer | Left out until you answer |
| --- | --- |
| The claim, as the run wrote it | Whether the panel kept it, discarded it or left it unreviewed |
| The file, the line and the rows of the diff it quotes | Its level, `high`, `medium` or `low` |
| The places of the related code the voters read | Each vote and its reason |
| Its profile, its category and its rule | Its judgement, its lifecycle and every decision, and who made them |
| The commit the review read, and the file's address on the forge for a run of a CI job on GitHub | Its number, which opens the page that shows all of this |

Other people's labels are shown to nobody, before you answer or after.

**Skip a finding you have already read: the platform cannot know that you have.** It leaves out what you decided on, since you did that where the verdict is shown, and nothing records that you only read a page.

## Which findings come, and in which order

- **All three lists alike.** What the panel discarded comes as often as what it kept, so a label can say that the panel missed something. That is why you are not told which list a claim is from.
- **A full result only.** A finding whose last run is a [public view](./20-runs-and-history.md#the-run-view) is left out, since such a view may withhold what was discarded, and the answer counts how many were.
- **Not what you answered or decided.** A finding you labelled, or decided anything on, does not come back, nor does the one it was merged into.
- **One random order, the same for everyone.** It says nothing of a finding, and two people who each label a part of a project meet on the same ones.
- **No archived project.** It has nothing to label, and takes no answer.

## Answering

Open `Blind labels`, in the bar of the project's pages, at `/projects/<project>/labels`. It shows one claim, and how far you are: `You answered 12. 31 are left.` The claim reads as on [a finding's page](./10-the-queue-and-triage.md#the-finding-page-in-the-browser): under the line it cites, with where it comes from under it. The panel's place, beside the code and under it on a narrow screen, holds one sentence until you answer: `What the panel said stays covered until you answer.`

1. **Read the claim**, the code it cites, the places of the related code under it and, for a run of a CI job on GitHub, the file at that commit, through `View on github.com`.
2. **Choose an answer**, then `Answer`:

   | On the page | In the API | Choose it when |
   | --- | --- | --- |
   | `True: the code does what the claim says` | `true` | The claim is true |
   | `False: the code does not` | `false` | The claim is false |
   | `True, and not exploitable here` | `not-exploitable` | The claim is true, and nobody can exploit it there |
   | `I cannot tell` | `unsure` | What you were shown does not settle it |

   `Skip` goes to the next finding and keeps nothing. The one you skipped comes again after the last.
3. **Read the verdict**, which takes the question's place: `You said false. The panel kept it with high confidence, 3 votes of 4.` Under it is the judgement the finding holds, `The finding is undecided.`, and `Open finding #128`, which leads to its page. The votes, each with its reason, take the covered sentence's place, as on a finding's page: from 940 pixels a wire goes from the cited line, or from the claim when no line is cited, to the mark of each vote, and none to one that failed.
4. **`Next finding`** brings the next claim, with nothing of this one left on the page.

No keyboard shortcut answers, since a key pressed by mistake would be kept as your blind answer.

**The first answer is kept as you gave it.** `Change my answer` lets you change your mind once, now that you have read the verdict. The change is kept beside the first answer and not in its place, since the first alone is blind.

**A label is no decision.** It moves neither the judgement nor the lifecycle, and nobody who triages the finding is told of it. When you want what you said to be the finding's judgement, press `Record it as the judgement`: it is then [a decision](./10-the-queue-and-triage.md#a-decision) like any other, with a reason for `false` and `not exploitable`. The button is not there when you cannot tell, or when the finding holds that judgement already.

When you answered or decided on a finding in another window meanwhile, the page says so and goes on to the next.

[The audit trail](../30-security/40-the-audit-trail.md#what-is-recorded) says that you labelled a finding, and not what you answered.

A label is of the claim you read. When a later run words the finding otherwise, or a person merges it into another, your answer stays with the claim it was given for.

## What the labels say

A finding's **label** is what people made of its claim: true, or false. Each person has one word on a finding: what they answered blind, or what they changed that to. Someone who answered nothing has the judgement they made, while it holds. Only `true` and `false` count, so `not-exploitable` and `unsure` make no label.

| What people say | The label |
| --- | --- |
| One person, or several who agree | What they say |
| As many say `true` as `false` | None, until one more person says. The dashboard counts it as a disagreement |
| More say the one than the other | What most of them say |

- **A label is blind** when the answers given before the verdict, as they were before anyone changed theirs, give the same label alone. A judgement, or a change of mind, never makes a label blind.
- **What was said of a finding merged into another** counts for the one that is left. If somebody answered both, their first answer counts.
- **A finding a rule resolved keeps its label:** whether its claim was true does not depend on the code still being there. What a rule decided is nobody's word.

[The part `Labels` of the dashboard](./15-dashboards-and-graphs.md#labels) counts them.

### How far two people agree

A label is worth what people agree on, so the dashboard compares two answers wherever it can: the first two people who answered a finding blind with `true` or `false`, before any change. **Cohen's kappa** corrects that agreement for chance. It is 1 when the two always agree, 0 when they agree as often as two people who answer at random in the same proportions, and below 0 when they agree less than that.

- **Under 30 pairs no kappa is given,** only the counts, since on a handful it swings on one answer: `9 of 12 pairs agree: 5 both true, 4 both false. Too few to correct for chance, which starts at 30 pairs.`
- **When everybody gives one answer** kappa is undefined, and the dashboard says so.
- **With more than two people** the pair of a finding is whoever answered it first and second. Kappa then measures the team, and not any two of its people.

### How many it takes

Showing that a change to the panel loses no true finding, within a margin of 10 points, takes 150 to 170 findings labelled true. The dashboard counts towards that.

## Through the API

| Request | What it does |
| --- | --- |
| `GET /v1/projects/{project}/audit-queue` | The next finding for you, with how many you answered and how many are left. `after`, a finding's id, goes past it without an answer |
| `POST /v1/projects/{project}/audit-answers` | Your answer, `{ "occurrence": "...", "stage": "blind", "answer": "true" }`, and the verdict in return. `"stage": "revised"` changes your mind, once |
| `GET /v1/projects/{project}/labels` | How many findings are labelled, how many of the labels are blind, and how far two people agree. It needs `findings.read` alone |

[The API](../95-reference/10-api.md#the-routes-so-far) says what each answers and how each is refused.

## Exporting the findings of a project

A project's open findings leave the platform as one file of SARIF 2.1.0, `<project>.sarif`, which code scanners write and other tools read. It holds what quorum's own SARIF of a review holds, the same rules, levels and messages, with what people decided since.

It needs `findings.export` on the project, which [a triager and an admin hold](./30-roles-and-members.md#the-permissions): the file takes the claims about the code out of the platform.

1. **Press `Export`**, at the head of the project's `Findings` or in the part `Labels` of its dashboard. The dialog has a part for each kind of file: how much it would hold now, what it leaves out and why.
2. **Press `Download the findings`.** The file is of the whole project, whatever the list is filtered by. For DefectDojo, tick `Include the 12 that people set aside` first.

`Downloaded acme-payments.sarif. The audit log says who took it.` says that the file came. A refusal is said in the same place, and the button asks again.

A browser that is signed in saves the file from its address too:

```text
https://platform.example.com/v1/projects/acme-payments/exports/sarif
```

[The audit trail](../30-security/40-the-audit-trail.md#what-is-recorded) says who exported what and when, with the file's SHA-256. A file that the trail has no entry of was never sent.

### What the file holds

One result for each open finding that its last run kept or left unreviewed, or that a person judged `true`, whichever branch that run was of. The highest levels come first, and then the last seen.

| Level | Which findings |
| --- | --- |
| `error` | A kept finding at or above the level its profile fails a review at, `failOn`, in the last run that saw it |
| `note` | Another kept finding of `low` confidence |
| `warning` | Every other: kept with `high` or `medium` confidence, left unreviewed, or discarded by the panel and judged `true` |

- **What people set aside is left out:** a finding judged `false` or `not-exploitable`, or suppressed, while that holds. The dialog's box, or `?suppressed=true` at the end of the address, includes them, each with one suppression that says why, `Judged false: wrong-claim.`, and the note its decision holds.
- **It names nobody,** and holds no voter's reasoning: how each lens voted, and not why.
- **`baselineState`** is `new` for a finding that the last run on the project's default branch was the first to see, and `unchanged` for every other. That is the last run [a rule would count](./10-the-queue-and-triage.md#a-rule-that-resolves): one that CI submitted, of a push, a schedule or a manual start. `runs[0].properties.commit` is the commit it reviewed. A project whose runs are all uploaded by hand has neither.
- **Every text in it is plain,** as quorum writes it: a mention, a reference and an address are broken, so that a viewer links none of them, and a hidden character is shown.

**What is left out is counted,** in `runs[0].properties.leftOut`:

| Key | How many findings |
| --- | --- |
| `set-aside` | People set them aside, and the file was not asked for them |
| `no-path` | Their file is no place in a repository, `../x.js` or a name that begins with `/`: one such place makes GitHub refuse a whole file |
| `over-bounds` | They were past what a file holds: 25,000 results, 9.5 MB once gzipped, or 64 MiB as it is sent. The lowest levels go first |

In a project with [public views](./20-runs-and-history.md#the-run-view), `runs[0].properties.publicViews` says how many of its runs withhold their discarded findings.

Two files are made at once, of either format. A third request is answered `503` `export.busy`: try it again in a few seconds.

### For GitHub code scanning

Each result becomes an alert of the repository, under `Security`. Leave out what people set aside: GitHub reads no suppression, and would open an alert for each finding somebody dismissed.

The platform sends nothing to GitHub, and no job's token can take the file. A person saves it where a job can read it, and the job uploads it:

```yaml
on:
  workflow_dispatch:
    inputs:
      commit:
        description: The commit that the file names
        required: true
permissions: {}
jobs:
  alerts:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      security-events: write
    steps:
    - uses: actions/checkout@d23441a48e516b6c34aea4fa41551a30e30af803 # v6.1.0
      with:
        ref: ${{ inputs.commit }}
        persist-credentials: false
    - name: Fetch the file from where your team keeps it
      run: ./ci/fetch-findings.sh acme-payments.sarif
    - uses: github/codeql-action/upload-sarif@536ab0cf61cdc964bbc218ac93b5274e7c297b2c # v4.39.7
      with:
        sarif_file: acme-payments.sarif
        category: quorum
        ref: refs/heads/main
        sha: ${{ inputs.commit }}
```

- **Check out the commit that the file names.** GitHub knows an alert again by a hash of the line it is on, which the action computes from the checkout. Of another commit the hashes are of other lines, and a later upload opens the same alerts anew.
- **Keep the file as private as the code it speaks of.** It says where the code is weak.
- **`category: quorum`** is what quorum-action uploads a pull request's findings under, so that GitHub compares the pull request with these. Upload the default branch's from here, and leave pull requests to the action.
- **Two projects of one repository take a category each,** `quorum-<project>`: of two files of one category, the later takes the earlier's place, and the alerts of the other project close.
- **An alert dismissed on GitHub is dismissed there alone,** and a decision made here changes the alerts at the next upload.

### For DefectDojo

Import the file as a scan of the type `SARIF`, with [what people set aside](#what-the-file-holds) in it: DefectDojo reads the suppressions, and records what people set aside as false positives that are not active.

The test type it makes is `quorum (SARIF)`. By default DefectDojo knows a finding again by its title, line, file and description, which change when a run words the claim otherwise. An instance that sets the deduplication of this test type to `unique_id_from_tool` knows it by quorum's fingerprint, which each result holds.

## Exporting the labels for quorum bench

`quorum bench` measures the panel on findings whose truth is known: it hands the panel each one and counts what it keeps, with one configuration or several. A project's labels are such findings, so the platform writes them as the suite the bench reads, [a panel suite](https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/70-bench.md#panel-suites).

There are two files, so that what you tune is not tested on what you tuned it with. The dialog that [`Export`](#exporting-the-findings-of-a-project) opens has a button for each, under `Cases for quorum bench`, once there is a case to put in it:

| File | What it is for | In the dialog | Its address |
| --- | --- | --- | --- |
| `<project>-tune.yaml` | Trying prompts, guidelines, models and lenses, as often as you like | `Download the cases to tune with` | `/v1/projects/<project>/exports/bench-cases?split=tune` |
| `<project>-held-out.yaml` | Testing what you chose, once you chose it | `Download the held-out cases` | `/v1/projects/<project>/exports/bench-cases?split=held-out` |

**The held-out file must never tune a prompt or a guideline.** Once you change something because of what it says, it tests nothing any more. It holds about one case in five, and [blind labels](#what-the-labels-say) alone.

Both need `findings.export`, as the findings do, and the project's repository, in its settings, as `https://<host>/<owner>/<name>`. Without one the answer is `409` `export.no-repository`, and `409` `export.no-case` when no label makes a case of the file yet. The audit trail says who took which.

### Running them

Give the file a directory of its own as `suite.yaml`, and check it before you spend a token:

```bash
mkdir acme-payments-tune
mv ~/Downloads/acme-payments-tune.yaml acme-payments-tune/suite.yaml
git clone https://github.com/example/acme-payments clones/github.com/example/acme-payments
quorum bench --dry-run --clones clones -c quorum.yaml acme-payments-tune
```

quorum reads the code of a case from your clone and fetches nothing. The dry run checks the file whole, names each commit that a clone lacks, with how deep to fetch it, and calls no model.

- **A commit no branch holds,** as a pull request's after a squash, is not in a new clone. Fetch it by its id: `git -C clones/github.com/example/acme-payments fetch origin <commit>`.
- **Every configuration runs the profile of every case** and leaves `relatedCode` off, since the bench turns it on and off itself.
- **`--case <id>` runs the cases you name.** Use it to go past one that a configuration refuses, such as a scanner's finding with no rule, of a profile that requires one.

### What a case is

A finding with [a label](#what-the-labels-say), true or false, makes one case:

- **The claim is the one that somebody first spoke of,** with the commit and the change its run read. A later run that words the finding otherwise changes nothing, so a case keeps its id and its file for good. Only its label, its note and the places that refute it follow what people say.
- **The id** is the project, the run, the file's name and the line, `acme-payments-41-app-12`. It decides the file: the first byte of its SHA-256 is below 51 for a held-out case.
- **The note** says how it was labelled, `true by 2 people, blind, agreed; from run 41`. It names nobody.
- **`refutedBy`** is the places that a judgement `false` for `checked-elsewhere` names. Those that quorum would read otherwise are left out: the judgement was made on another commit, or the place is in a file that the change of a range touches, whose lines quorum reads as they were before it.
- **The claim is as the panel read it,** a mention and an address with it, but for a hidden character, which is shown. A file is for the bench, and not for a page.

**What makes no case is counted.** `GET /v1/projects/{project}/exports` says how many cases and findings each file would hold now, and `benchCases.leftOut` how many findings that people spoke of make no case:

| Key | Why |
| --- | --- |
| `no-label` | Nobody said true or false: they could not tell, or said that it is not exploitable |
| `disagreement` | As many people said true as false |
| `no-commit` | The run names no commit to read the claim at again: a review of changes that were in none |
| `no-line`, `no-path`, `no-text` | The finding has no line, its file is no place in a repository, or its claim or its category is empty |
| `not-blind` | Its id is a held-out one, and its label is not blind. It is in neither file, or it would tune what it should test |
| `over-bounds` | It is past what quorum reads of a suite, 1,000 cases or 1 MiB. The claims that were spoken of last stay |

## Next

[Configuration](./40-configuration.md)
