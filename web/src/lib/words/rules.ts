import { count } from './values'

/** The runs a rule resolves after, which the platform allows: from the second to the twentieth, and the count the card starts with. */
export const rulesRuns = { min: 2, max: 20, default: 3 } as const

/**
 * The project settings page's Rules card: the rule that resolves a finding once complete runs on the default branch no longer see
 * it. A branch is a project's own text, so a sentence that holds one is drawn through `ShownText`. The role that cannot set the
 * rule is told what it is (`holds`), and which roles can (`action`, which `deniedWords` completes).
 */
export const rulesCard = {
  title: 'Rules',
  lead: 'A rule resolves a finding once complete runs on the default branch no longer see it.',
  complete: (branch: string) => `A complete run is a CI run on ${branch} that reviewed the finding's file whole.`,
  resolveAfter: 'Resolve a finding after',
  runsOn: (branch: string) => `complete runs on ${branch} that do not see it`,
  range: `${rulesRuns.min} to ${rulesRuns.max} complete runs.`,
  // The picture of the sentence: a ring for each complete run that does not see the finding, then what becomes of it.
  notSeen: 'not seen',
  resolved: 'resolved',
  andMore: (runs: number) => `and ${count(runs)} more`,
  needs: 'A rule needs a review that runs on every push to the default branch: the workflow\'s push trigger names the project\'s default branch. A push counts for a finding only when it reviewed the finding\'s file whole.',
  guide: {
    text: 'Reviewing pushes to the default branch',
    href: 'https://github.com/this-is-tobi/quorum/blob/main/docs/20-using/80-reports.md#reviewing-pushes-to-the-default-branch',
  },
  noBranch: 'Set the project\'s default branch in its details to use a rule.',
  save: 'Save',
  saved: 'Saved.',
  action: 'set a rule',
  what: 'the rule',
  holds: (runs: number | null, branch: string) => runs === null
    ? 'No rule: findings resolve when a person resolves them.'
    : `Findings resolve after ${runs} complete runs on ${branch} that do not see them.`,
} as const
