import type { components } from '~/types/api'
import { commitWords, count, numbered, plural } from './values'

type LabelQueue = components['schemas']['LabelQueue']
type LabelVerdict = components['schemas']['LabelVerdict']
type LabelProgress = components['schemas']['LabelProgress']

/** What a person may answer of a claim, as the platform names it. */
export type LabelValue = components['schemas']['LabelAnswer']['answer']

/** What the page of the blind labels says, but for the sentences that follow what the platform answered. */
export const labelWords = {
  /** What stands in the panel's place before the answer, which says nothing of the panel, not even that anyone voted. */
  covered: 'What the panel said stays covered until you answer.',
  firstKept: 'Your first answer is kept as it is.',
  /** What a role that cannot label attempted, for `Your role, <role>, cannot label findings: <the roles that can> can.` */
  action: 'label findings',
  loading: 'the next finding',
  archived: 'An archived project has nothing to label.',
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

/**
 * Where the claim is, on the line under where it comes from: `Line 31 at 3f2a9c1`, the line the run wrote and the commit whose
 * files its review read. Either stands alone, and a finding of a whole file, at line 0, has no line to say.
 */
export function lineWords(line: number | undefined, commit: string | undefined): string {
  const at = commit === undefined || commit === '' ? '' : commitWords(commit)
  if (line === undefined || line < 1) {
    return at === '' ? '' : `At ${at}`
  }
  return at === '' ? `Line ${line}` : `Line ${line} at ${at}`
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

/** What the dashboard's card says beside its sentences. */
export const labelsCard = {
  title: 'Labels',
  loading: 'the labels',
  none: 'A label says whether a finding\'s claim is true: what people answer before they see the verdict, or judge after.',
  go: 'Label findings blind',
} as const

/** How many findings are labelled each way: `41 findings labelled true, 62 false. 80 of the 103 labels are blind.` */
export function labelledWords({ true: yes, false: no, blind }: Pick<LabelProgress, 'true' | 'false' | 'blind'>): string {
  const all = yes + no
  if (all === 0) {
    return 'No finding is labelled yet.'
  }
  const which = all === 1
    ? `The label is ${blind === 1 ? '' : 'not '}blind.`
    : `${count(blind)} of the ${count(all)} labels ${blind === 1 ? 'is' : 'are'} blind.`
  return `${count(yes)} ${yes === 1 ? 'finding' : 'findings'} labelled true, ${count(no)} false. ${which}`
}

/** How far the labels are from what a measurement of the panel needs: `41 of the 150 to 170 true labels a measurement of the panel needs.` */
export function targetWords({ true: yes, target }: Pick<LabelProgress, 'true' | 'target'>): string {
  return yes < target.from
    ? `${count(yes)} of the ${target.from} to ${target.to} true labels a measurement of the panel needs.`
    : `${count(yes)} true labels, enough for a measurement of the panel, which needs ${target.from} to ${target.to}.`
}

/** What the meter of the true labels draws, for a reader: how many there are of how many a measurement needs at least. */
export function meterWords(yes: number, needed: number): string {
  return `${count(yes)} of ${count(needed)}`
}

/**
 * How far two people agree on the findings they both answered blind, as counts: `35 of 50 pairs agree: 20 both true, 15 both false.`
 * Kappa, their agreement beyond chance, is said from as many pairs as the platform gives it, and what stands in its place when it gives none.
 */
export function agreementOfTwo({ pairs, minPairs, kappa }: Pick<LabelProgress, 'pairs' | 'minPairs' | 'kappa'>): string {
  const agree = pairs.bothTrue + pairs.bothFalse
  const all = agree + pairs.firstTrue + pairs.secondTrue
  const out = pairs.leftOut === 0
    ? ''
    : ` ${count(pairs.leftOut)} ${pairs.leftOut === 1 ? 'finding two people answered is no pair' : 'findings two people answered are no pairs'}: they did not both say true or false.`
  if (all === 0) {
    return `No two people answered the same finding blind with true or false yet.${out}`
  }
  const agreed = `${count(agree)} of ${count(all)} ${all === 1 ? 'pair agrees' : 'pairs agree'}`
  const both = `${count(pairs.bothTrue)} both true, ${count(pairs.bothFalse)} both false`
  if (all < minPairs) {
    return `${agreed}: ${both}. Too few to correct for chance, which starts at ${minPairs} pairs.${out}`
  }
  if (kappa === undefined) {
    return `${agreed}, all ${pairs.bothTrue > 0 ? 'true' : 'false'}. Kappa says nothing when everybody gives one answer.${out}`
  }
  return `${agreed}: ${both}. Kappa ${kappa.toFixed(2)}.${out}`
}

/** How many findings as many people say are true as false: `3 disagreements wait for one more person.`, and nothing at none. */
export function disagreementWords(disagreements: number): string {
  return disagreements === 0 ? '' : `${count(disagreements)} ${disagreements === 1 ? 'disagreement waits' : 'disagreements wait'} for one more person.`
}
