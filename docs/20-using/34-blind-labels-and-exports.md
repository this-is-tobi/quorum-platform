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

| Answer | It says |
| --- | --- |
| `true` | The claim is true |
| `false` | The claim is false |
| `not-exploitable` | The claim is true, and nobody can exploit it there |
| `unsure` | You cannot tell from what you were shown |

**The first answer is kept as you gave it.** The panel's verdict comes back with it: the list, the level, and each vote with its reason. You may then change your mind once, which is kept beside the first answer and not in its place, since the first alone is blind.

**A label is no decision.** It moves neither the judgement nor the lifecycle, and nobody who triages the finding is told of it. [The audit trail](../30-security/40-the-audit-trail.md#what-is-recorded) says that you labelled a finding, and not what you answered.

A label is of the claim you read. When a later run words the finding otherwise, or a person merges it into another, your answer stays with the claim it was given for.

## Through the API

| Request | What it does |
| --- | --- |
| `GET /v1/projects/{project}/audit-queue` | The next finding for you, with how many you answered and how many are left. `after`, a finding's id, goes past it without an answer |
| `POST /v1/projects/{project}/audit-answers` | Your answer, `{ "occurrence": "...", "stage": "blind", "answer": "true" }`, and the verdict in return. `"stage": "revised"` changes your mind, once |

[The API](../95-reference/10-api.md#the-routes-so-far) says what each answers and how each is refused.

## Next

[Configuration](./40-configuration.md)
