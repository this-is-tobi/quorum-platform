import type { components } from '~/types/api'
import { decisionWords, reasonWords } from './judgement'
import { failureWords, noneWords } from './quorum'
import { count, isRecord, localDate, numbered, plural, saidAsDate } from './values'

type FindingPage = components['schemas']['FindingPage']
type FindingRow = components['schemas']['FindingRow']
type Decision = components['schemas']['Decision']

/** The profiles quorum's profiles page calls unmeasured: the built-in ids whose rules measure nothing yet. */
const unmeasured = new Set(['best-practices', 'performance'])

/** The file a finding is in: the page names it in its history, every item of which is of the finding's file. */
export function fileOf(page: FindingPage): string {
  return page.history[0]?.file ?? ''
}

/**
 * Where a finding is (PF91): `<file>:<line>`, the file alone for a file-level finding, at line 0 or none,
 * and quorum's `(no path)` for an empty file, the part of a diff that no header names.
 */
export function placeWords(file: string, line: number | undefined): string {
  const named = file === '' ? '(no path)' : file
  return line === undefined || line < 1 ? named : `${named}:${line}`
}

/** What names a scanner's candidate (Decision 35), none for a finding a model reported. */
export function scannerWords(foundBy: Record<string, unknown> | undefined): string | undefined {
  if (foundBy?.kind !== 'scanner' || typeof foundBy.scanner !== 'string') {
    return undefined
  }
  return [
    foundBy.scanner,
    typeof foundBy.ruleId === 'string' ? `rule ${foundBy.ruleId}` : '',
    foundBy.fileLevel === true ? 'file-level' : '',
    foundBy.suppressed === true ? 'marked suppressed in its report, which quorum does not honour' : '',
  ].filter(part => part !== '').join(', ')
}

/** What stands between the words of a decision. */
export const headSeparator = ' · '

/**
 * Where a finding comes from, under its claim (Decisions 34 and 35): its profile, its category, and the id of its rule when it
 * cites one that is not the category (a word is said once). A finding's page and a blind label's say it alike. It is a result's
 * text, so whoever draws it draws it through `ShownText`.
 */
export function foundWords({ profile, category, rule }: { profile: string, category: string, rule?: string }): string {
  return `Found by ${profile} under ${category}${rule === undefined || rule === category ? '' : `, rule ${rule}`}.`
}

/**
 * What the panel made of a finding, after where it comes from: the confidence of one it kept, or that it left it unreviewed or
 * discarded it. `level` is the word a page sets apart, empty where none is named. A result's text, as above.
 */
export function panelWords(list: string, confidence: string | undefined): { before: string, level: string, after: string } {
  if (list === 'kept') {
    return confidence === undefined
      ? { before: 'The panel kept it.', level: '', after: '' }
      : { before: 'The panel\'s confidence is ', level: confidence, after: '.' }
  }
  return { before: list === 'unreviewed' ? 'The panel left it unreviewed.' : `The panel ${list} it.`, level: '', after: '' }
}

/**
 * The fact `Profile` of a finding's page: the profile, then `advisory` for one whose `failOn` is `none` and `unmeasured` for the
 * built-in profiles that measure nothing. A profile that is neither has no such fact, its name standing under the claim.
 */
export function profileWords(page: Pick<FindingPage, 'profile' | 'occurrence'>): string | undefined {
  const marks = [
    page.occurrence.run.failOn === 'none' ? 'advisory' : undefined,
    unmeasured.has(page.profile) ? 'unmeasured' : undefined,
  ].filter(mark => mark !== undefined)
  return marks.length === 0 ? undefined : [page.profile, ...marks].join(', ')
}

/** What a public view says once, in place of its votes' reasoning (Decision 35): none for a full result. */
export function withheldWords(page: FindingPage): string | undefined {
  return page.occurrence.run.view === 'public' ? 'the public view withheld reasoning and the finder\'s discarded findings' : undefined
}

/** The function a finding is in, beside its file over the code. */
export function insideWords(name: string): string {
  return `in ${name}`
}

/** What a finding's place says when the harness moved the line a model cited to its quote; nothing when it did not. */
export function movedWords(line: number | undefined, citedLine: number | undefined): string {
  return citedLine === undefined || citedLine === line ? '' : `(cited at line ${citedLine}, moved to its quote)`
}

/** A queue row's `Level`: `high`, `medium` or `low` for a kept finding, `—` for any other. */
export function levelWords(row: Pick<FindingRow, 'list' | 'level'>): string {
  return row.list === 'kept' ? row.level ?? '—' : '—'
}

/** A queue row's `Claim`: its summary, after `unreviewed: ` or `discarded: ` for such a finding. */
export function claimWords(row: FindingRow): string {
  return row.list === 'kept' ? row.summary : `${row.list}: ${row.summary}`
}

/** One row of a finding's evidence, drawn as a marker, a number, the diff's own marker and the code. */
export interface EvidenceRow {
  /** The line of the new file the row is, none for a removed row and for every row when none is cited. */
  number: number | null
  /** The diff's own mark: `+`, `-` or a space. */
  marker: string
  text: string
  /** The row that shows the cited line, which is marked `▸`. */
  cited: boolean
}

const isNewFileLine = (row: string) => row === '' || row.startsWith('+') || row.startsWith(' ')

/**
 * The rows of a finding's evidence, numbered by quorum's rule: a `+` or space row counts a line of
 * the new file from the cited one, `line`, and a `-` row none, so that it has no number. The row
 * `evidenceRow` names is marked, if it is a row of the new file; when none is, no row is marked or
 * numbered. A file-level finding, at line 0, numbers no row, and no row is numbered below 1 (PF91).
 * A tab is shown as four spaces. The text is a diff's: it is drawn through `ShownText`.
 */
export function evidenceRows(evidence: string | undefined, evidenceRow: number | undefined, line: number): EvidenceRow[] {
  const rows = evidence === undefined || evidence === '' ? [] : evidence.split('\n')
  const cited = evidenceRow !== undefined && Number.isInteger(evidenceRow) && evidenceRow >= 0 && evidenceRow < rows.length && isNewFileLine(rows[evidenceRow] ?? '-')
    ? evidenceRow
    : undefined
  const numbers: Array<number | null> = rows.map(() => null)
  if (cited !== undefined && line >= 1) {
    let next = line
    for (let index = cited; index < rows.length; index += 1) {
      if (isNewFileLine(rows[index] ?? '-')) {
        numbers[index] = next
        next += 1
      }
    }
    let before = line
    for (let index = cited - 1; index >= 0; index -= 1) {
      if (isNewFileLine(rows[index] ?? '-')) {
        before -= 1
        numbers[index] = before >= 1 ? before : null
      }
    }
  }
  return rows.map((row, index) => {
    const first = row.codePointAt(0)
    const marker = first === undefined ? ' ' : String.fromCodePoint(first)
    return { number: numbers[index] ?? null, marker, text: row.slice(marker.length).replaceAll('\t', '    '), cited: index === cited }
  })
}

/**
 * What a finding's evidence says of its quote, under the rows. It names no line: quorum looks for the quote in all of
 * the evidence, so a quote it found may stand on another row than the cited one.
 */
export function quoteWords(matched: boolean): string {
  return matched ? 'the quoted code is in these lines' : 'the quoted code is not in these lines'
}

/** What the tests did to the cited line, in the words of a finding's `Coverage` line. */
export function coverageWords(state: string): string {
  return `the cited line: ${state === 'not-measured' ? 'not measured' : state}`
}

/** One lens's vote as a finding's `Votes` line says it. */
export interface VoteLine {
  lens: string
  /** `keep`, `reject` or `failed: <quorum's words>`. */
  answer: string
  reasoning?: string
  /** The cited line's coverage, beside the `absent` vote of best-practices (Decision 35). */
  coverage?: string
}

/** One vote as a line: the lens, `keep`, `reject` or how it failed, and its reasoning when the result holds any. */
export function voteLine(vote: components['schemas']['Vote']): VoteLine {
  const failed = vote.failure !== undefined || vote.error !== undefined
  const line: VoteLine = { lens: vote.lens, answer: failed ? `failed: ${failureWords(vote.failure)}` : vote.keep ? 'keep' : 'reject' }
  if (vote.reasoning !== undefined && vote.reasoning !== '') {
    line.reasoning = vote.reasoning
  }
  return line
}

/**
 * The lines of a finding's `Votes`, one per lens in the order the result lists them. A public
 * view holds no reasoning, so a line has none; best-practices' `absent` vote carries the cited
 * line's coverage beside it.
 */
export function voteLines(page: FindingPage): VoteLine[] {
  const { occurrence } = page
  return occurrence.votes.map((vote) => {
    const line = voteLine(vote)
    if (occurrence.run.view === 'public') {
      delete line.reasoning
    }
    if (page.profile === 'best-practices' && vote.lens === 'absent' && occurrence.testCoverage !== undefined) {
      line.coverage = coverageWords(occurrence.testCoverage)
    }
    return line
  })
}

/** What stands beside a lens's answer: its reasoning, then the coverage of the cited line when the vote has one, none for neither. */
export function voteWhy(line: VoteLine): string {
  return [line.reasoning, line.coverage].filter((part): part is string => part !== undefined).join(' · ')
}

/** How a lens voted, which its mark and its wire are drawn by: one that gave no answer voted neither way. */
export function voteKind(answer: string): 'keep' | 'reject' | 'failed' {
  return answer.startsWith('failed') ? 'failed' : answer === 'keep' ? 'keep' : 'reject'
}

/** A lens's answer as the panel says it, after the lens's name. */
export function answerWords(answer: string): string {
  return answer === 'keep' ? 'keeps it' : answer === 'reject' ? 'rejects it' : answer
}

/**
 * The panel's count, over its votes: who keeps and who rejects always, a zero said too, and who failed only when a vote failed.
 * Each part is the number, which a page draws large, and its words.
 */
export function tally(votes: VoteLine[]): { count: number, words: string }[] {
  const cast = (kind: string) => votes.filter(vote => voteKind(vote.answer) === kind).length
  const kept = cast('keep')
  const rejected = cast('reject')
  const failed = cast('failed')
  return [
    { count: kept, words: kept === 1 ? 'keeps it' : 'keep it' },
    { count: rejected, words: rejected === 1 ? 'rejects it' : 'reject it' },
    ...failed === 0 ? [] : [{ count: failed, words: 'failed' }],
  ]
}

/** What the panel's list of votes is called. */
export const votesName = 'Votes'

/** What the lists of a finding's code are called, which a keyboard scrolls: the one of them, or the two the claim stands between. */
export const evidenceNames = {
  all: 'Evidence',
  before: 'Evidence, up to the cited line',
  after: 'Evidence, after the cited line',
} as const

function excerptsOf(related: Record<string, unknown>): Array<components['schemas']['LabelPlace']> {
  const listed = Array.isArray(related.excerpts) ? related.excerpts as unknown[] : []
  return listed.flatMap((excerpt) => {
    if (!isRecord(excerpt) || typeof excerpt.file !== 'string' || typeof excerpt.start !== 'number' || typeof excerpt.end !== 'number' || typeof excerpt.name !== 'string') {
      return []
    }
    return [{ file: excerpt.file, start: excerpt.start, end: excerpt.end, kind: excerpt.kind === 'definition' ? 'definition' : 'caller', name: excerpt.name, cut: excerpt.cut === true }]
  })
}

/** A place of the related code, its lines apart from what it is of the name: `<file>:<start>-<end>` and `, the definition of <name>` or `, a caller of <name>`, with ` (cut)` for one cut at its cap. */
function excerptParts(excerpt: components['schemas']['LabelPlace']): { place: string, words: string } {
  return { place: `${excerpt.file}:${excerpt.start}-${excerpt.end}`, words: `, ${excerpt.kind === 'definition' ? 'the definition of' : 'a caller of'} ${excerpt.name}${excerpt.cut ? ' (cut)' : ''}` }
}

/** A place of the related code on one line: `place` and `words` as `excerptParts` gives them. */
export function excerptWords(excerpt: components['schemas']['LabelPlace']): string {
  const { place, words } = excerptParts(excerpt)
  return `${place}${words}`
}

/** How a source names the commit related code is read at, as quorum's reports say it. */
export function relatedBasis(source: Record<string, unknown> | undefined): string {
  switch (source?.kind) {
    case 'range':
      return 'the merge base'
    case 'local':
    case 'staged':
      return 'HEAD'
    case 'paths':
      return 'the reviewed commit'
    default:
      return ''
  }
}

/**
 * How a finding's page names the commit related code was read at, from its own fields and no second
 * request: the run's head is the commit its diff ended at, which a range's source and a local or staged
 * one name and a paths source does not. A commit that is the head is `HEAD`, one that is not is the
 * range's merge base, and a run whose source has no head read the commit it was told to review. A
 * result that holds no commit has no basis.
 */
export function relatedBasisOf(commit: string | undefined, head: string | undefined): string {
  if (commit === undefined || commit === '') {
    return ''
  }
  if (head === undefined || head === '') {
    return 'the reviewed commit'
  }
  return commit === head ? 'HEAD' : 'the merge base'
}

/** One line of a finding's related code: a place and what it is, or a sentence of its own. */
export interface RelatedLine {
  place?: string
  words: string
}

/**
 * The lines of a finding's `Related code`: each excerpt as `excerptParts` gives it, then `(read at <commit>, <the merge base |
 * HEAD | the reviewed commit>)` when the run read related code, the basis from the page's own fields; or `none: <quorum's
 * words>` for a finding that was given none. A verdict that was given no related code has no line.
 */
export function relatedLines(page: FindingPage): RelatedLine[] {
  const { relatedCode } = page.occurrence
  if (relatedCode === undefined) {
    return []
  }
  const excerpts = excerptsOf(relatedCode)
  if (excerpts.length === 0) {
    return typeof relatedCode.none === 'string' ? [{ words: `none: ${noneWords(relatedCode.none)}` }] : []
  }
  const lines: RelatedLine[] = excerpts.map(excerptParts)
  const read = page.occurrence.run.relatedCode
  if (read?.status === 'on' && typeof read.commit === 'string') {
    const basis = relatedBasisOf(read.commit, page.occurrence.run.head)
    lines.push({ words: `(read at ${read.commit.slice(0, 7)}${basis === '' ? '' : `, ${basis}`})` })
  }
  return lines
}

/** The date a decision stops holding, as the verdict, a decision's line and the banner say it: in the browser's zone, as every date of the app. */
export function expiresOn(at: string): string {
  return localDate(new Date(at))
}

/** What a decision made with others says of the batch it was one of. */
export function inBatch(size: number): string {
  return ` · in a batch of ${size}`
}

/**
 * The tail of a judgement's line that says how long it holds: ` · expires <date>`, or ` · never expires` for a not exploitable judgement
 * that has no date, which only an admin's decision has: the API gives the decision no field of its own for it.
 */
function judgementExpiryTail(decision: Decision): string {
  if (decision.expiresAt !== undefined) {
    return `${headSeparator}expires ${expiresOn(decision.expiresAt)}`
  }
  return decision.axis === 'judgement' && decision.value === 'not-exploitable' ? `${headSeparator}never expires` : ''
}

/** What a re-check is called in a suppression's line, and what a rule that lifted one says fired it. */
const rechecks = {
  row: { when: 're-check when its row changes', changed: 'its row changed' },
  file: { when: 're-check when its file changes', changed: 'its file changed' },
} as const

/** The words of a suppression's decision, without the time and the batch: who suppressed it and until when, or who lifted it, a person or a rule. */
function suppressionWords(decision: Decision): string {
  if (decision.value !== 'suppressed') {
    if (decision.deciderType === 'rule') {
      return `Suppression lifted by the rule${decision.recheck === undefined || decision.run === undefined ? '' : `: ${rechecks[decision.recheck].changed} in run #${decision.run}`}`
    }
    return `Suppression lifted by ${decision.decider.name}`
  }
  const parts = [`Suppressed by ${decision.decider.name}`]
  if (decision.expiresAt === undefined) {
    parts.push(...decision.recheck === undefined ? [] : [rechecks[decision.recheck].when], 'never expires')
  } else {
    parts.push(`until ${expiresOn(decision.expiresAt)}`, ...decision.recheck === undefined ? [] : [rechecks[decision.recheck].when])
  }
  return parts.join(headSeparator)
}

/** A list as a sentence says it: `#4`, `#4 and #9`, `#4, #9 and #11`. */
function andList(items: readonly string[]): string {
  return items.length < 2 ? items.join('') : `${items.slice(0, -1).join(', ')} and ${items.at(-1)}`
}

/**
 * The words of a lifecycle decision a rule made, from the facts it kept (Decision 22): what it resolved, after how many complete
 * runs on which branch, the runs that did not see the finding and the file they reviewed whole; or what it reopened, with the run
 * that found the finding again. A fact the decision does not hold, which a later release may leave out, is left out of the line.
 */
function ruleLifecycleWords(decision: Decision): string {
  if (decision.value === 'open') {
    return `Reopened by the rule${decision.foundIn === undefined ? '' : `: found again in run #${decision.foundIn}`}`
  }
  const after = decision.after === undefined || decision.branch === undefined ? '' : ` after ${decision.after} complete runs on ${decision.branch}`
  const absences = decision.absences ?? []
  if (absences.length === 0) {
    return `Resolved by the rule${after}`
  }
  const files = [...new Set(absences.map(absence => absence.file))]
  return `Resolved by the rule${after}: not seen in runs ${andList(absences.map(absence => `#${absence.run}`))} (${andList(files)} reviewed whole)`
}

/** The line a suppression that ran out of days adds over its decision: the date its days were over. */
export function expiredLine(on: string): string {
  return `Suppression expired on ${expiresOn(on)}`
}

/**
 * A decision as a finding's `Decisions` says it: `<the judgement's words | resolved | reopened> ·
 * <name> · <time>`, then ` · expires <date>`, ` · in a batch of <n>` for one made in a batch, and the
 * note, which a person wrote, on a line of its own. A suppression says itself, `Suppressed by <name> · until <date> ·
 * re-check when its row changes · <time>`, and the lifting of one, `Suppression lifted by <name>` or `by the rule: its row
 * changed in run #20`. What a rule resolved or reopened says itself too, with no name: `Resolved by the rule after 3 complete runs on
 * main: not seen in runs #15, #16 and #17 (src/a.ts reviewed whole)` and `Reopened by the rule: found again in run #20`. The line comes in three parts around the time, which the page draws as a `<time>` of its own
 * (`at`, the moment it counts from): `head` up to it, `tail` after it.
 */
export function decisionLine(decision: Decision): { head: string, at: string, tail: string, note?: string } {
  const batch = decision.batch === undefined ? '' : inBatch(decision.batch.size)
  const line = decision.axis === 'suppression'
    ? { head: `${suppressionWords(decision)}${headSeparator}`, at: decision.createdAt, tail: batch }
    : decision.axis === 'lifecycle' && decision.deciderType === 'rule'
      ? { head: `${ruleLifecycleWords(decision)}${headSeparator}`, at: decision.createdAt, tail: batch }
      : {
          head: `${decisionWords(decision)}${headSeparator}${decision.decider.name}${headSeparator}`,
          at: decision.createdAt,
          tail: `${judgementExpiryTail(decision)}${batch}`,
        }
  return decision.note === undefined || decision.note === '' ? line : { ...line, note: decision.note }
}

/** The pager of a finding's page (the design's 5.5): the finding's own number, the two ends and where it stands in the list. */
export const pager = {
  label: 'Findings in the queue',
  previous: 'Previous',
  next: 'Next',
  title: (number: number) => `Finding ${numbered(number)}`,
  /** `<i> of <t>`, for a finding the filter lists. */
  position: (position: number, total: number) => `${count(position)} of ${count(total)}`,
  /** `<t> in the list`, for a finding the filter no longer lists (W15). */
  unlisted: (total: number) => `${count(total)} in the list`,
} as const

/**
 * What the polite region says when the page draws another finding (Next, Previous, any reuse of the page): its heading and where
 * it stands, `Finding #<n>, <i> of <t>.`, `Finding #<n>, <t> in the list.` for one the filter no longer lists, or `Finding #<n>.`
 * where the page has no pager. It names the heading, as a route announcer reads a page's title, and never the claim, which is a
 * result's text.
 */
export function announceFinding(number: number, neighbours: { position?: number, total: number } | undefined): string {
  const where = neighbours === undefined ? '' : neighbours.position === undefined ? pager.unlisted(neighbours.total) : pager.position(neighbours.position, neighbours.total)
  return `${pager.title(number)}${where === '' ? '' : `, ${where}`}.`
}

/** What the lists of a finding's facts hold besides a fact of their own: a list of none, and the button that shows the rest of a text. */
export const cards = {
  noDecisions: 'None yet.',
  showAll: 'Show all',
} as const

/** `What is known of it`, under a finding's code: each fact's name, and what the facts that have no other source say. */
export const facts = {
  title: 'What is known of it',
  status: 'Status',
  open: 'open',
  resolved: 'resolved',
  place: 'Place',
  firstSeen: 'First seen',
  lastSeen: 'Last seen',
  identity: 'Identity',
  profile: 'Profile',
  scanner: 'Scanner',
  tests: 'Tests',
  related: 'Related code',
  proof: 'Proof',
  proofWords: 'not validated: no validator runs on this platform yet',
  decisions: 'Decisions',
} as const

/** A run as a fact names it. */
export function runName(number: number): string {
  return `run ${numbered(number)}`
}

/** What follows the run a finding was last seen in: in how many runs it was found. */
export function lastSeenWords(runs: number): string {
  return `, found in ${plural(runs, 'run')}`
}

/** The acts under a finding's facts, beside the ones the queue's menus name. */
export const acts = {
  label: 'Other acts',
  undecided: 'Set undecided',
} as const

/** What the buttons of a finding's page say beside their own names, and the words of a suppression's banner and lift. */
export const triageCard = {
  /** The buttons of a suppression, beside the judgement's. */
  suppress: 'Suppress',
  lift: 'Lift the suppression',
  recording: 'Recording…',
  /** What an `Undo` says when it cannot be sent: another decision of the finding is still being recorded. */
  notUndone: 'Not undone: another decision of this finding is still being recorded.',
  /** What a role that cannot decide attempted, for `Your role, <role>, cannot triage: <the roles that can> can.` */
  action: 'triage',
} as const

/** The form a finding is judged by, under its claim. */
export const judgeWords = {
  legend: 'Your judgement',
  choices: [
    { value: 'true', label: 'True' },
    { value: 'not-exploitable', label: 'Not exploitable' },
    { value: 'false', label: 'False' },
  ],
  choose: 'Choose a judgement.',
  /** The button that records, which says what it records once a choice is made. */
  record: (choice: '' | 'true' | 'not-exploitable' | 'false') => choice === '' ? 'Record the judgement' : `Record it as ${choice.replace('-', ' ')}`,
  again: 'Judge it again',
  cancel: 'Cancel',
  /** What the form calls the reasons it loads when a judgement that needs one is chosen. */
  reasons: 'the reasons',
} as const

const sentence = (words: string) => `${words.charAt(0).toUpperCase()}${words.slice(1)}`

/** What holds on a judged finding, in the words of the block under its claim: `False: checked elsewhere`. The places stand apart. */
export function verdictWords({ value, reason }: { value: string, reason?: string }): string {
  const said = value === 'not-exploitable' ? 'not exploitable' : value
  return sentence(reason === undefined ? said : `${said}: ${reasonWords(reason)}`)
}

/** Who judged a finding, before the time, which the page draws as a `<time>` of its own: a date takes `on` before it. */
export function judgedBy(name: string, at: string, now: Date): string {
  return `${name} judged it ${saidAsDate(at, now) ? 'on ' : ''}`
}

/** How long a not exploitable judgement holds: one with no date is an admin's, and never expires. */
export function expiryWords(expiresAt: string | undefined): string {
  return expiresAt === undefined ? 'It never expires.' : `It expires on ${expiresOn(expiresAt)}.`
}

/** What a finding whose judgement expired says over its form. */
export function expiredVerdictWords(on: string): string {
  return `Not exploitable expired on ${expiresOn(on)}, so it is undecided again.`
}

/** The banner of a suppressed finding: who suppressed it and until when, and what ends it before then. */
export function suppressedWords(decision: Decision | undefined): { lead: string, rest: string } {
  if (decision === undefined) {
    return { lead: 'Suppressed.', rest: '' }
  }
  const dated = decision.expiresAt !== undefined
  const lead = `Suppressed by ${decision.decider.name}${decision.expiresAt === undefined ? '' : ` until ${expiresOn(decision.expiresAt)}`}.`
  const change = decision.recheck === 'row' ? 'the line it cites changes' : decision.recheck === 'file' ? 'its file changes' : undefined
  const until = dated
    ? `until then${change === undefined ? '' : `, or until ${change}`}`
    : `until ${change ?? 'a person lifts it'}`
  return { lead, rest: `It is out of the list ${until}.` }
}

/** What a finding the platform does not hold says, and where it leads back to. */
export const noSuchFinding = { title: 'No such finding.', back: 'Back to the findings' } as const

/** What the page calls what it loads. */
export const loadingFinding = 'the finding'
