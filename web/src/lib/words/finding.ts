import type { components } from '~/types/api'
import { decisionWords } from './judgement'
import { failureWords, noneWords } from './quorum'
import { count, isRecord, localDate, numbered, plural } from './values'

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

function levelOf(page: FindingPage): string {
  const { list, confidence } = page.occurrence
  return list === 'kept' ? confidence ?? 'kept' : list
}

/** What names a scanner's candidate (Decision 35), none for a finding a model reported. */
function scannerWords(foundBy: Record<string, unknown> | undefined): string | undefined {
  if (foundBy?.kind !== 'scanner' || typeof foundBy.scanner !== 'string') {
    return undefined
  }
  return [
    `from the scanner ${foundBy.scanner}`,
    typeof foundBy.ruleId === 'string' ? `rule ${foundBy.ruleId}` : '',
    foundBy.fileLevel === true ? 'file-level' : '',
    foundBy.suppressed === true ? 'marked suppressed in its report, which quorum does not honour' : '',
  ].filter(part => part !== '').join(', ')
}

/** What stands between the parts of a head, and between a decision's words. */
export const headSeparator = ' · '

/**
 * The head of a finding's page (Decisions 34 and 35): on the left `<profile> · <level | unreviewed |
 * discarded> · <category> · kept by <k> of <t>`, then the rule's id when it cites one that is not the category (a word is
 * said once), `advisory`
 * for a profile whose `failOn` is `none`, `unmeasured` for the built-in profiles that measure
 * nothing, and what names a scanner's candidate; on the right where it was first seen and in how many runs, to which the page adds
 * what it says of the finding's identity (`identityWords`, which a page of the queue never loads). `parts` are
 * the left's words one by one, the level the second, for a page that draws it with its icon, each with
 * the separator that stands before it (none before the first). Every part is a result's text, so
 * whoever draws it draws it through `ShownText`.
 */
export function findingHead(page: FindingPage): { parts: Array<{ text: string, separator: string }>, right: string } {
  const { occurrence } = page
  const parts = [
    page.profile,
    levelOf(page),
    page.category,
    `kept by ${occurrence.keptVotes ?? 0} of ${occurrence.totalVotes ?? 0}`,
    occurrence.rule === undefined || occurrence.rule === page.category ? undefined : `rule ${occurrence.rule}`,
    occurrence.run.failOn === 'none' ? 'advisory' : undefined,
    unmeasured.has(page.profile) ? 'unmeasured' : undefined,
    scannerWords(occurrence.foundBy),
  ]
  const kept = parts.filter(part => part !== undefined)
  return {
    parts: kept.map((text, index) => ({ text, separator: index === 0 ? '' : headSeparator })),
    right: `first seen run #${page.firstRun} · in ${plural(page.runs, 'run')}`,
  }
}

/** What a public view says once, in place of its votes' reasoning (Decision 35): none for a full result. */
export function withheldWords(page: FindingPage): string | undefined {
  return page.occurrence.run.view === 'public' ? 'the public view withheld reasoning and the finder\'s discarded findings' : undefined
}

/**
 * Where a finding is, on its page: `<file>:<line>` (the file alone at line 0, `(no path)` for no file),
 * ` · in <function>` when the verdict names one and `(cited at line <n>, moved to its quote)` when the
 * harness moved it. `place` is the path and its line, `rest` what follows it, for a page that sets the
 * path apart in a mono face.
 */
export function whereParts(page: FindingPage): { place: string, rest: string } {
  const { line, citedLine } = page.occurrence
  const inFunction = page.function === undefined ? '' : ` · in ${page.function}`
  return { place: placeWords(fileOf(page), line), rest: `${inFunction}${citedLine === undefined || citedLine === line ? '' : ` (cited at line ${citedLine}, moved to its quote)`}` }
}

/** Where a finding is, on one line: `place` and `rest` as `whereParts` gives them. */
export function whereWords(page: FindingPage): string {
  const { place, rest } = whereParts(page)
  return `${place}${rest}`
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

function excerptsOf(related: Record<string, unknown>): Array<components['schemas']['LabelPlace']> {
  const listed = Array.isArray(related.excerpts) ? related.excerpts as unknown[] : []
  return listed.flatMap((excerpt) => {
    if (!isRecord(excerpt) || typeof excerpt.file !== 'string' || typeof excerpt.start !== 'number' || typeof excerpt.end !== 'number' || typeof excerpt.name !== 'string') {
      return []
    }
    return [{ file: excerpt.file, start: excerpt.start, end: excerpt.end, kind: excerpt.kind === 'definition' ? 'definition' : 'caller', name: excerpt.name, cut: excerpt.cut === true }]
  })
}

/** A place of the related code: `<file>:<start>-<end>, the definition of <name>` or `, a caller of <name>`, with ` (cut)` for one cut at its cap. */
export function excerptWords(excerpt: components['schemas']['LabelPlace']): string {
  return `${excerpt.file}:${excerpt.start}-${excerpt.end}, ${excerpt.kind === 'definition' ? 'the definition of' : 'a caller of'} ${excerpt.name}${excerpt.cut ? ' (cut)' : ''}`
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

/**
 * The lines of a finding's `Related`: each excerpt as `<file>:<start>-<end>, the definition of
 * <name>` or `, a caller of <name>`, with ` (cut)` for one cut at its cap, then
 * `(read at <commit>, <the merge base | HEAD | the reviewed commit>)` when the run read related
 * code, the basis from the page's own fields; or `none: <quorum's
 * words>` for a finding that was given none. A verdict that was given no related code has no line.
 */
export function relatedLines(page: FindingPage): string[] {
  const { relatedCode } = page.occurrence
  if (relatedCode === undefined) {
    return []
  }
  const excerpts = excerptsOf(relatedCode)
  if (excerpts.length === 0) {
    return typeof relatedCode.none === 'string' ? [`none: ${noneWords(relatedCode.none)}`] : []
  }
  const lines = excerpts.map(excerptWords)
  const read = page.occurrence.run.relatedCode
  if (read?.status === 'on' && typeof read.commit === 'string') {
    const basis = relatedBasisOf(read.commit, page.occurrence.run.head)
    lines.push(`(read at ${read.commit.slice(0, 7)}${basis === '' ? '' : `, ${basis}`})`)
  }
  return lines
}

/** The date a decision stops holding, as `expires <date>` and the triage card say it: in the browser's zone, as every date of the app. */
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

/** The cards of a finding's page and the lines they hold. */
export const cards = {
  evidence: 'Evidence',
  votes: (kept: number, total: number) => `Votes · kept by ${kept} of ${total}`,
  context: 'Context',
  coverage: 'Coverage',
  related: 'Related',
  proof: 'Proof',
  proofWords: 'not validated: no validator runs on this platform yet',
  decisions: 'Decisions',
  noDecisions: 'None yet.',
  showAll: 'Show all',
} as const

/** The triage card (the design's 5.5). */
export const triageCard = {
  title: 'Triage',
  judgement: 'Judgement',
  lifecycle: 'Lifecycle',
  open: 'open',
  resolved: 'resolved',
  expires: (date: string) => `expires ${date}`,
  /** The card's words for a not exploitable judgement that has no date, in the place of `expires <date>`. */
  neverExpires: 'never expires',
  /** The buttons of a suppression, beside the judgement's. */
  suppress: 'Suppress',
  lift: 'Lift the suppression',
  recording: 'Recording…',
  /** What an `Undo` says when it cannot be sent: another decision of the finding is still being recorded. */
  notUndone: 'Not undone: another decision of this finding is still being recorded.',
  /** What a role that cannot decide attempted, for `Your role, <role>, cannot triage: <the roles that can> can.` */
  action: 'triage',
} as const

/** What a finding the platform does not hold says, and where it leads back to. */
export const noSuchFinding = { title: 'No such finding.', back: 'Back to the findings' } as const

/** What the page calls what it loads. */
export const loadingFinding = 'the finding'
