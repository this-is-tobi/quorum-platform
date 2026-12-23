# Blind labels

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

Open `Blind labels`, in the sidebar under the project's name, at `/projects/<project>/labels`. It shows one claim, and how far you are: `You answered 12. 31 are left.`

1. **Read the claim**, the code it cites and, for a run of a CI job on GitHub, the file at that commit, through `View on github.com`.
2. **Choose an answer**, then `Answer`:

   | On the page | In the API | Choose it when |
   | --- | --- | --- |
   | `True: the code does what the claim says` | `true` | The claim is true |
   | `False: the code does not` | `false` | The claim is false |
   | `True, and not exploitable here` | `not-exploitable` | The claim is true, and nobody can exploit it there |
   | `I cannot tell` | `unsure` | What you were shown does not settle it |

   `Skip` goes to the next finding and keeps nothing. The one you skipped comes again after the last.
3. **Read the verdict**, which takes the question's place: `You said false. The panel kept it with high confidence, 3 votes of 4.` Under it are each vote with its reason, and the judgement the finding holds. `Open finding #128` leads to its page.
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
| As many say `true` as `false` | None, until one more person says. The card counts it as a disagreement |
| More say the one than the other | What most of them say |

- **A label is blind** when the answers given before the verdict, as they were before anyone changed theirs, give the same label alone. A judgement, or a change of mind, never makes a label blind.
- **What was said of a finding merged into another** counts for the one that is left. If somebody answered both, their first answer counts.
- **A finding a rule resolved keeps its label:** whether its claim was true does not depend on the code still being there. What a rule decided is nobody's word.

[The dashboard's card `Labels`](./15-dashboards-and-graphs.md#labels) counts them.

### How far two people agree

A label is worth what people agree on, so the card compares two answers wherever it can: the first two people who answered a finding blind with `true` or `false`, before any change. **Cohen's kappa** corrects that agreement for chance. It is 1 when the two always agree, 0 when they agree as often as two people who answer at random in the same proportions, and below 0 when they agree less than that.

- **Under 30 pairs no kappa is given,** only the counts, since on a handful it swings on one answer: `9 of 12 pairs agree: 5 both true, 4 both false. Too few to correct for chance, which starts at 30 pairs.`
- **When everybody gives one answer** kappa is undefined, and the card says so.
- **With more than two people** the pair of a finding is whoever answered it first and second. Kappa then measures the team, and not any two of its people.

### How many it takes

Showing that a change to the panel loses no true finding, within a margin of 10 points, takes 150 to 170 findings labelled true. The card counts towards that.

## Through the API

| Request | What it does |
| --- | --- |
| `GET /v1/projects/{project}/audit-queue` | The next finding for you, with how many you answered and how many are left. `after`, a finding's id, goes past it without an answer |
| `POST /v1/projects/{project}/audit-answers` | Your answer, `{ "occurrence": "...", "stage": "blind", "answer": "true" }`, and the verdict in return. `"stage": "revised"` changes your mind, once |
| `GET /v1/projects/{project}/labels` | How many findings are labelled, how many of the labels are blind, and how far two people agree. It needs `findings.read` alone |

[The API](../95-reference/10-api.md#the-routes-so-far) says what each answers and how each is refused.

## Next

[Configuration](./40-configuration.md)
