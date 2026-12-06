import type { components } from '~/types/api'
import { decisionWords } from './judgement'
import { failureWords, noneWords } from './quorum'
import { isRecord, plural, timeWords } from './values'

type FindingPage = components['schemas']['FindingPage']
type FindingRow = components['schemas']['FindingRow']
type Decision = components['schemas']['Decision']

/** The profiles quorum's profiles page calls unmeasured: the built-in ids whose rules measure nothing yet. */
const unmeasured = new Set(['best-practices', 'performance'])

/** The file a finding is in: the page names it in its history, every item of which is of the finding's file. */
function fileOf(page: FindingPage): string {
  return page.history[0]?.file ?? ''
}

/**
 * Where a finding is (PF91): `<file>:<line>`, the file alone for a file-level finding, at line 0 or none,
 * and quorum's `(no path)` for an empty file, the part of a diff that no header names.
 */
function placeWords(file: string, line: number | undefined): string {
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

/**
 * The head of a finding's page (Decisions 34 and 35): on the left `<profile> · <level | unreviewed |
 * discarded> · <category> · kept by <k> of <t>`, then the rule's id when it cites one, `advisory`
 * for a profile whose `failOn` is `none`, `unmeasured` for the built-in profiles that measure
 * nothing, and what names a scanner's candidate; on the right where it was first seen. Every part
 * is a result's text, so whoever draws it draws it through `ShownText`.
 */
export function findingHead(page: FindingPage): { left: string, right: string } {
  const { occurrence } = page
  const parts = [
    page.profile,
    levelOf(page),
    page.category,
    `kept by ${occurrence.keptVotes ?? 0} of ${occurrence.totalVotes ?? 0}`,
    occurrence.rule === undefined ? undefined : `rule ${occurrence.rule}`,
    occurrence.run.failOn === 'none' ? 'advisory' : undefined,
    unmeasured.has(page.profile) ? 'unmeasured' : undefined,
    scannerWords(occurrence.foundBy),
  ]
  return {
    left: parts.filter(part => part !== undefined).join(' · '),
    right: `first seen run #${page.firstRun} · in ${plural(page.runs, 'run')} · identity: exact`,
  }
}

/** What a public view says once, in place of its votes' reasoning (Decision 35): none for a full result. */
export function withheldWords(page: FindingPage): string | undefined {
  return page.occurrence.run.view === 'public' ? 'the public view withheld reasoning and the finder\'s discarded findings' : undefined
}

/**
 * Where a finding is, on its page: `<file>:<line>` (the file alone at line 0, `(no path)` for no file),
 * ` · in <function>` when the verdict names one and `(cited at line <n>, moved to its quote)` when the
 * harness moved it.
 */
export function whereWords(page: FindingPage): string {
  const { line, citedLine } = page.occurrence
  const where = `${placeWords(fileOf(page), line)}${page.function === undefined ? '' : ` · in ${page.function}`}`
  return citedLine === undefined || citedLine === line ? where : `${where} (cited at line ${citedLine}, moved to its quote)`
}

/** A queue row's `Level`: `high`, `medium` or `low` for a kept finding, `—` for any other. */
export function levelWords(row: FindingRow): string {
  return row.list === 'kept' ? row.level ?? '—' : '—'
}

/** A queue row's `Where`: `<file>:<line>` (the file alone at line 0, `(no path)` for no file), then ` · <rule>`. */
export function rowWhere(row: FindingRow): string {
  return `${placeWords(row.file, row.line)}${row.rule === undefined ? '' : ` · ${row.rule}`}`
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
 * What a finding's evidence says of its quote, under the rows: `the quote matched line <n>` or `the quote
 * did not match the cited line`, and, for a finding with no line (below 1, or none: a file-level finding),
 * `the quote matched` or `the quote did not match`, which name no line that does not exist (PF98).
 */
export function quoteWords(matched: boolean, line: number | undefined): string {
  const lined = line !== undefined && line >= 1
  if (matched) {
    return lined ? `the quote matched line ${line}` : 'the quote matched'
  }
  return lined ? 'the quote did not match the cited line' : 'the quote did not match'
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

/**
 * The lines of a finding's `Votes`, one per lens in the order the result lists them. A public
 * view holds no reasoning, so a line has none; best-practices' `absent` vote carries the cited
 * line's coverage beside it.
 */
export function voteLines(page: FindingPage): VoteLine[] {
  const { occurrence } = page
  return occurrence.votes.map((vote) => {
    const failed = vote.failure !== undefined || vote.error !== undefined
    const line: VoteLine = { lens: vote.lens, answer: failed ? `failed: ${failureWords(vote.failure)}` : vote.keep ? 'keep' : 'reject' }
    if (occurrence.run.view !== 'public' && vote.reasoning !== undefined && vote.reasoning !== '') {
      line.reasoning = vote.reasoning
    }
    if (page.profile === 'best-practices' && vote.lens === 'absent' && occurrence.testCoverage !== undefined) {
      line.coverage = coverageWords(occurrence.testCoverage)
    }
    return line
  })
}

interface Excerpt {
  file: string
  start: number
  end: number
  kind: string
  name: string
  cut: boolean
}

function excerptsOf(related: Record<string, unknown>): Excerpt[] {
  const listed = Array.isArray(related.excerpts) ? related.excerpts as unknown[] : []
  return listed.flatMap((excerpt) => {
    if (!isRecord(excerpt) || typeof excerpt.file !== 'string' || typeof excerpt.start !== 'number' || typeof excerpt.end !== 'number' || typeof excerpt.name !== 'string') {
      return []
    }
    return [{ file: excerpt.file, start: excerpt.start, end: excerpt.end, kind: String(excerpt.kind), name: excerpt.name, cut: excerpt.cut === true }]
  })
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
 * The lines of a finding's `Related`: each excerpt as `<file>:<start>-<end>, the definition of
 * <name>` or `, a caller of <name>`, with ` (cut)` for one cut at its cap, then
 * `(read at <commit>, <the merge base | HEAD | the reviewed commit>)` when the run read related
 * code, the basis from the run's source (none when the source names none); or `none: <quorum's
 * words>` for a finding that was given none. A verdict that was given no related code has no line.
 */
export function relatedLines(page: FindingPage, source: Record<string, unknown> | undefined): string[] {
  const { relatedCode } = page.occurrence
  if (relatedCode === undefined) {
    return []
  }
  const excerpts = excerptsOf(relatedCode)
  if (excerpts.length === 0) {
    return typeof relatedCode.none === 'string' ? [`none: ${noneWords(relatedCode.none)}`] : []
  }
  const lines = excerpts.map(excerpt => `${excerpt.file}:${excerpt.start}-${excerpt.end}, ${excerpt.kind === 'definition' ? 'the definition of' : 'a caller of'} ${excerpt.name}${excerpt.cut ? ' (cut)' : ''}`)
  const read = page.occurrence.run.relatedCode
  if (read?.status === 'on' && typeof read.commit === 'string') {
    const basis = relatedBasis(source)
    lines.push(`(read at ${read.commit.slice(0, 7)}${basis === '' ? '' : `, ${basis}`})`)
  }
  return lines
}

/**
 * A decision as a finding's `Decisions` says it: `<the judgement's words | resolved | reopened> ·
 * <name> · <time>`, then ` · expires <date>`, and the note, which a person wrote, on a line of its own.
 */
export function decisionLine(decision: Decision, now: Date): { line: string, note?: string } {
  const expires = decision.expiresAt === undefined ? '' : ` · expires ${new Date(decision.expiresAt).toISOString().slice(0, 10)}`
  const line = `${decisionWords(decision)} · ${decision.decider.name} · ${timeWords(new Date(decision.createdAt), now)}${expires}`
  return decision.note === undefined || decision.note === '' ? { line } : { line, note: decision.note }
}
