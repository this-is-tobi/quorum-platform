import type { components } from '~/types/api'
import { commitWords, count, numbered, plural } from './values'

type LabelQueue = components['schemas']['LabelQueue']
type LabelVerdict = components['schemas']['LabelVerdict']

/** What a person may answer of a claim, as the platform names it. */
export type LabelValue = components['schemas']['LabelAnswer']['answer']

/** What the page of the blind labels says, but for the sentences that follow what the platform answered. */
export const labelWords = {
  lead: 'Say whether each claim is true before you see what the panel said. Your first answer is kept as it is.',
  /** What a role that cannot label attempted, for `Your role, <role>, cannot label findings: <the roles that can> can.` */
  action: 'label findings',
  loading: 'the next finding',
  archived: 'An archived project has nothing to label.',
  claim: 'The claim',
  code: 'The code it cites',
  noCode: 'The result quotes no code.',
  related: 'Related code',
  question: 'Is the claim true?',
  answers: [
    { value: 'true', words: 'True: the code does what the claim says' },
    { value: 'false', words: 'False: the code does not' },
    { value: 'not-exploitable', words: 'True, and not exploitable here' },
    { value: 'unsure', words: 'I cannot tell' },
  ],
  choose: 'Choose an answer.',
  answer: 'Answer',
  skip: 'Skip',
  votes: 'Votes',
  judgement: 'Judgement',
  change: 'Change my answer',
  changeNote: 'Your first answer stays, and is the one that counts as blind.',
  changeQuestion: 'What do you say now?',
  changeIt: 'Change it',
  cancel: 'Cancel',
  record: 'Record it as the judgement',
  next: 'Next finding',
  /** What the toast says of a finding the person answered or decided on elsewhere since, with the platform's own reason. */
  goingOn: (title: string) => `${title} Here is the next one.`,
  unreached: 'The answer did not reach the platform',
  open: (number: number) => `Open finding ${numbered(number)}`,
  /** The commit whose files the review read, after the place of the finding. */
  at: (commit: string) => `at ${commitWords(commit)}`,
} as const satisfies { answers: ReadonlyArray<{ value: LabelValue, words: string }>, [key: string]: unknown }

/** How far the person is: `You answered 12. 31 are left.`, then the findings that public views leave out, when there are any. */
export function progressWords({ answered, left, publicViews }: Pick<LabelQueue, 'answered' | 'left' | 'publicViews'>): string {
  const out = publicViews === 0
    ? ''
    : publicViews === 1
      ? ' 1 more comes from a public view, which withholds what was discarded, so it is left out.'
      : ` ${count(publicViews)} more come from public views, which withhold what was discarded, so they are left out.`
  return `You answered ${count(answered)}. ${count(left)} ${left === 1 ? 'is' : 'are'} left.${out}`
}

const said: Record<LabelValue, string> = {
  true: 'true',
  false: 'false',
  'not-exploitable': 'true and not exploitable',
  unsure: 'that you cannot tell',
}

/** What the person said, first and then after they changed their mind, and what the panel did: `You said false. The panel kept it with high confidence, 3 votes of 4.` */
export function verdictWords(answers: readonly LabelValue[], verdict: LabelVerdict): string {
  const you = `You said ${answers.map(answer => said[answer]).join(', then ')}.`
  if (verdict.list === 'unreviewed') {
    return `${you} The panel left it unreviewed.`
  }
  const votes = verdict.votes.filter(vote => vote.keep && vote.failure === undefined && vote.error === undefined).length
  const did = verdict.list === 'kept' ? `kept it${verdict.level === undefined ? '' : ` with ${verdict.level} confidence`}` : 'discarded it'
  return `${you} The panel ${did}, ${plural(votes, 'vote')} of ${verdict.votes.length}.`
}

/** What the page says when no finding waits for the person: that they went through them all, that there is none, or what public views withhold. */
export function nothingToLabel({ answered, publicViews }: Pick<LabelQueue, 'answered' | 'publicViews'>): { title: string, why: string } {
  const title = answered > 0 ? 'Nothing left to label' : 'Nothing to label'
  if (publicViews > 0) {
    return {
      title,
      why: publicViews === 1
        ? '1 finding comes from a public view, which withholds what was discarded, so it cannot be labelled blind.'
        : `${plural(publicViews, 'finding')} come from public views, which withhold what was discarded, so none of them can be labelled blind.`,
    }
  }
  return {
    title,
    why: answered > 0
      ? 'You answered or decided on every finding of a full result.'
      : 'No finding of a full result waits for you: the project has none, or you decided on each.',
  }
}
