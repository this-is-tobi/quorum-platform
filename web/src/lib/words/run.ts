import type { components } from '~/types/api'
import { relatedBasis } from './finding'
import { causeWords, flagWords, gapWords, leftOutWords, relatedOffWords } from './quorum'
import { releaseRange } from './shell'
import { provenanceOf, sourceWords } from './source'
import { commitWords, duration, count as full, isRecord, localDate, localTime, plural, usd } from './values'

type Run = components['schemas']['RunView']

/** What a run's words need besides the run: the releases of quorum the platform reads. */
export interface RunContext {
  quorum: { first: string, last: string }
}

/** A line of the run view that holds a list: its label, and what it lists, `none` for an empty list. */
interface DetailLine {
  label: string
  items: string[]
}

/** A profile of the run view as the cells of its row, and under it the line of its stages and the line of what recovery did. */
interface ProfileWords {
  profile: string
  research: string
  panel: string
  kept: string
  discarded: string
  unreviewed: string
  stages?: string
  recovered?: string
}

/** The headers of the profiles' table. */
export const profileColumns = { profile: 'Profile', research: 'Research', panel: 'Panel', kept: 'Kept', discarded: 'Discarded', unreviewed: 'Unreviewed' } as const

/** A card of the run's page: its title and the lines it holds (a line's label says what it is when a card holds more than one). */
interface CardWords {
  title: string
  lines: DetailLine[]
}

/** The run view's lines (Decision 34), each of them text that a result or a person wrote parts of. */
export interface RunWords {
  /** The page's title, `Run #3`; for a run not read, the sentence that says why. */
  head: string
  /** What the run is, after its number: its source, release, whether it is a full result or a public view, and who sent it. */
  about?: string
  facts?: string
  profiles: ProfileWords[]
  details: DetailLine[]
  /** The cards of what the result lists besides its profiles, each with its lines, in the order the page draws them. */
  cards: CardWords[]
  /** Whether the result's bytes are offered: for a run stored and not read. */
  download: boolean
}

/** The page's title: the run's number. */
export const runTitle = (number: number) => `Run #${number}`

const withheld = 'withheld from a public view'
const none = '—'

// What a result holds, read as an object's own keys and checked for its type: a result is an
// attacker's text, and `constructor` is no profile of it.
const own = (root: Record<string, unknown> | undefined, key: string): unknown => root !== undefined && Object.hasOwn(root, key) ? root[key] : undefined
const record = (value: unknown): Record<string, unknown> | undefined => isRecord(value) ? value : undefined
const finite = (value: unknown): number | undefined => typeof value === 'number' && Number.isFinite(value) ? value : undefined
const text = (value: unknown): string | undefined => typeof value === 'string' ? value : undefined
const records = (value: unknown): Record<string, unknown>[] | undefined => Array.isArray(value) ? value.filter(isRecord) : undefined

// A run whose CI claims it holds says who sent it in the line the page draws under this one (`RunProvenance`), with the links the
// claims make; the words here are for a run it has no claims of.
function aboutOf(run: Run): string {
  const parts = [sourceWords(run.source ?? {}), `quorum ${run.quorumVersion}`, run.view === 'public' ? 'a public view' : 'a full result']
  return (run.provenance === 'ci' && run.claims !== undefined ? parts : [...parts, provenanceOf(run)]).join(' · ')
}

/** Why a run was stored and not read, after `quorum <version>`: its release is newer than the platform's, or one it does not hold. */
export function storedReason(newer: boolean): string {
  return newer ? 'is newer than this platform' : 'is a release this platform does not hold'
}

// Whether the release is newer than the platform's is the platform's to say (`unread.newer`): the browser compares no version.
function storedWords(run: Run, { quorum }: RunContext): string {
  return `Run #${run.number} · stored, not read: quorum ${run.quorumVersion} ${storedReason(run.unread?.newer ?? false)}, which reads ${releaseRange(quorum.first, quorum.last)}. It is read once the platform is updated.`
}

// When the review started, as the result says it, in the browser's zone: `started 14:02:11 on 2026-12-06`.
function startedWords(startedAt: string): string | undefined {
  const at = new Date(startedAt)
  return Number.isNaN(at.getTime()) ? undefined : `started ${localTime(at)} on ${localDate(at)}`
}

function factsOf(run: Run): string {
  return [
    run.profiles.map(profile => profile.profile).join(', '),
    run.startedAt === undefined ? undefined : startedWords(run.startedAt),
    run.durationMs === undefined ? undefined : `took ${duration(run.durationMs)}`,
    run.ingestMs === undefined ? undefined : `read in ${duration(run.ingestMs)}`,
  ].filter(part => part !== undefined && part !== '').join(' · ')
}

function profileWords(profile: Run['profiles'][number], meta: Record<string, unknown> | undefined, isPublic: boolean): ProfileWords {
  const held = record(own(record(own(meta, 'profiles')), profile.profile))
  const research = record(own(held, 'research'))
  const parts = finite(own(research, 'parts'))
  const listed = finite(own(research, 'listed'))
  const words: ProfileWords = { profile: profile.profile, research: none, panel: none, kept: full(profile.kept), discarded: full(profile.discarded), unreviewed: full(profile.unreviewed) }
  if (isPublic) {
    words.research = 'withheld'
    words.panel = 'withheld'
  } else if (parts !== undefined && listed !== undefined) {
    words.research = `${plural(parts, 'part')} · ${full(listed)} listed`
    words.panel = plural(profile.votes, 'vote')
  }

  const stages = ['research', 'dedup', 'panel'].flatMap((stage) => {
    const took = finite(own(record(own(held, 'stages')), stage))
    return took === undefined ? [] : [`${stage} ${duration(took)}`]
  })
  if (stages.length > 0) {
    words.stages = `stages: ${stages.join(' · ')}`
  }
  const recovery = record(own(held, 'recovery'))
  const [recovered, pieces, unread] = [finite(own(recovery, 'parts')), finite(own(recovery, 'pieces')), finite(own(recovery, 'unreadHunks'))]
  if (recovered !== undefined && pieces !== undefined && unread !== undefined) {
    words.recovered = `recovered: ${plural(recovered, 'part')} split into ${plural(pieces, 'piece')}, ${plural(unread, 'hunk')} unread`
  }
  return words
}

const listOrNone = (items: string[]) => items.length > 0 ? items : ['none']

function adaptedLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const adaptations = records(own(meta, 'adaptations'))
  // `trained`, on a window entry alone, says the window it moved to is the model's trained context and none the server holds.
  return adaptations && { label: 'adapted', items: listOrNone(adaptations.map(a => `${text(a.provider)}: ${text(a.setting)} from ${text(a.from)} to ${text(a.to)}${a.trained === true ? ', the model\'s trained context' : ''} (${causeWords(text(a.cause) ?? '')})`)) }
}

function lanesLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const lanes = record(own(meta, 'concurrency'))
  return lanes && {
    label: 'lanes',
    items: listOrNone(Object.entries(lanes).flatMap(([provider, lane]) => {
      const [start, lowest, highest, cuts] = ['start', 'lowest', 'highest', 'cuts'].map(key => finite(own(record(lane), key)))
      return start === undefined || lowest === undefined || highest === undefined || cuts === undefined
        ? []
        : [`${provider}: from ${start}, between ${lowest} and ${highest}, ${plural(cuts, 'cut')}`]
    })),
  }
}

function tokensLine(meta: Record<string, unknown> | undefined, isPublic: boolean): DetailLine | undefined {
  if (isPublic) {
    return { label: 'tokens', items: [withheld] }
  }
  const usage = record(own(meta, 'usage'))
  const [input, output, cost] = ['inputTokens', 'outputTokens', 'costUsd'].map(key => finite(own(usage, key)))
  if (input === undefined || output === undefined) {
    return undefined
  }
  return { label: 'tokens', items: [`${full(input)} in · ${full(output)} out${cost === undefined ? '' : ` · ${usd(cost)}`}`] }
}

// What one part of a provider's calls (its research or its votes) counts.
function callCounts(part: unknown): { calls: number, failed: number, retried: number } {
  const held = record(part)
  const failures = record(own(held, 'failed'))
  return {
    calls: finite(own(held, 'calls')) ?? 0,
    failed: Object.values(failures ?? {}).reduce<number>((sum, n) => sum + (finite(n) ?? 0), 0),
    retried: finite(own(held, 'retried')) ?? 0,
  }
}

function callsLine(meta: Record<string, unknown> | undefined, isPublic: boolean): DetailLine | undefined {
  if (isPublic) {
    return { label: 'calls', items: [withheld] }
  }
  const calls = record(own(meta, 'calls'))
  return calls && {
    label: 'calls',
    items: listOrNone(Object.entries(calls).map(([provider, held]) => {
      const [research, vote] = [callCounts(own(record(held), 'research')), callCounts(own(record(held), 'vote'))]
      return `${provider}: ${plural(research.calls + vote.calls, 'call')}, ${research.failed + vote.failed} failed, ${research.retried + vote.retried} retried`
    })),
  }
}

function gapsLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const gaps = records(own(meta, 'incomplete'))
  return gaps && {
    label: 'gaps',
    items: listOrNone(gaps.map((gap) => {
      const file = text(gap.file)
      return `${text(gap.profile)}: ${gapWords(text(gap.reason) ?? '')}${file === undefined ? '' : ` · ${file}`}`
    })),
  }
}

function leftOutLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const left = records(own(meta, 'leftOut'))
  return left && { label: 'left out', items: listOrNone(left.map(file => `${text(file.file)}: ${leftOutWords(text(file.reason) ?? '', text(file.rule))}`)) }
}

function flagsLine(meta: Record<string, unknown> | undefined): DetailLine | undefined {
  const flags = records(own(meta, 'flags'))
  return flags && {
    label: 'flags',
    items: listOrNone(flags.map((flag) => {
      const [profile, file, line] = [text(flag.profile), text(flag.file), finite(flag.line)]
      const where = file === undefined ? '' : ` · ${file}${line === undefined ? '' : `:${line}`}`
      return `${profile === undefined ? '' : `${profile}: `}${flagWords(text(flag.code) ?? '')}${where}`
    })),
  }
}

function relatedLine(meta: Record<string, unknown> | undefined, source: Record<string, unknown> | undefined): DetailLine | undefined {
  const related = record(own(meta, 'relatedCode'))
  const [commit, findings, given] = [text(own(related, 'commit')), finite(own(related, 'findings')), finite(own(related, 'given'))]
  if (own(related, 'status') === 'on' && commit !== undefined && findings !== undefined && given !== undefined) {
    const basis = relatedBasis(source)
    return { label: 'related', items: [`read at ${commitWords(commit)}${basis === '' ? '' : `, ${basis}`}: ${given} of ${plural(findings, 'finding')} given some`] }
  }
  const reason = text(own(related, 'reason'))
  return own(related, 'status') === 'off' && reason !== undefined ? { label: 'related', items: [`off: ${relatedOffWords(reason)}`] } : undefined
}

/** The coverage card's line: how many files the run's profiles covered, and how many of them it reviewed whole, in part and left. */
export function coverageLine(files: number, whole: number, part: number, left: number): string {
  return `${full(files)} ${files === 1 ? 'file' : 'files'}: ${full(whole)} reviewed whole · ${full(part)} in part · ${full(left)} left`
}

/** One file the run did not review whole: where it is, what became of it and which profile covered it. */
interface CoverageFile {
  key: string
  file: string
  words: string
}

/** What the coverage card draws: its line, the shares of its bar, and each file not reviewed whole. */
export interface CoverageWords {
  line: string
  bar: { whole: number, part: number, left: number }
  files: CoverageFile[]
}

const fileStatusWords: Record<string, string> = { partial: 'reviewed in part', excluded: 'excluded', unreviewed: 'not reviewed' }

// Why a file was not reviewed whole: a reason of the result's left-out list when it is one, else a reason of a gap.
function whyWords(reason: string, rule: string | undefined): string {
  const left = leftOutWords(reason, rule)
  return left === reason ? gapWords(reason) : left
}

function coverageFiles(run: Run): CoverageFile[] {
  const leftOut = new Map(records(own(run.meta, 'leftOut'))?.map(entry => [text(entry.file), text(entry.rule)]))
  const listed = new Set<string>()
  return run.profiles.flatMap(({ profile }) => (records(own(record(own(record(own(run.meta, 'profiles')), profile)), 'coverage')) ?? []).flatMap((entry) => {
    const [file, status, reason] = [text(entry.file), text(entry.status), text(entry.reason)]
    const key = JSON.stringify([profile, file])
    const range = Array.isArray(entry.left) && entry.left.length > 0
    if (file === undefined || status === undefined || listed.has(key) || (status === 'reviewed' && !range)) {
      return []
    }
    listed.add(key)
    const words = status === 'reviewed' ? fileStatusWords.partial! : Object.hasOwn(fileStatusWords, status) ? fileStatusWords[status]! : status
    const why = reason === undefined ? '' : ` (${whyWords(reason, leftOut.get(file))})`
    return [{ key, file, words: `${words}${why} · ${profile}` }]
  }))
}

/**
 * What the coverage card says of a run that was read: the files its profiles covered by the counts the platform
 * gives (a file is one profile's coverage of one path), left being those excluded, left unreviewed and those a gap
 * names; and each file not reviewed whole, as the result's own coverage lists it. Nothing for a run not read.
 */
export function coverageWords(run: Run): CoverageWords | undefined {
  const { files } = run
  if (files === undefined) {
    return undefined
  }
  const left = files.excluded + files.unreviewed + files.gap
  const total = files.whole + files.part + left
  return {
    line: total === 0 ? 'none' : coverageLine(total, files.whole, files.part, left),
    bar: { whole: files.whole, part: files.part, left },
    files: coverageFiles(run),
  }
}

// The card each line of a run's page belongs to, and the order the cards come in.
const cardTitles: Record<string, string> = {
  gaps: 'Gaps',
  adapted: 'Adapted',
  lanes: 'Lanes',
  tokens: 'Tokens and calls',
  calls: 'Tokens and calls',
  'left out': 'Left out',
  flags: 'Flags',
  related: 'Related',
}
const cardOrder = ['Gaps', 'Adapted', 'Lanes', 'Tokens and calls', 'Left out', 'Flags', 'Related']

function cardsOf(details: DetailLine[]): CardWords[] {
  return cardOrder.flatMap((title) => {
    const lines = details.filter(line => cardTitles[line.label] === title)
    return lines.length === 0 ? [] : [{ title, lines }]
  })
}

/**
 * The lines of the run view (Decision 34): its head, when it ran, each profile with its stages and
 * what recovery did, then the lines of what adapted, the lanes, the tokens, the calls, the gaps,
 * what was left out, the flags and the related code, which the page draws as cards. A line is `none` when its list is empty and is
 * left out when the result holds no such field, a public view's tokens and calls read `withheld`.
 * A run that was stored and not read, or refused when it was read, has its head alone.
 */
export function runWords(run: Run, context: RunContext): RunWords {
  if (run.status === 'stored-unread') {
    return { head: storedWords(run, context), profiles: [], details: [], cards: [], download: true }
  }
  if (run.status === 'refused') {
    return { head: `Run #${run.number} · refused when read: ${run.refusal?.title ?? 'the platform has no reason of it'}`, profiles: [], details: [], cards: [], download: false }
  }
  const { meta } = run
  const isPublic = run.view === 'public'
  const details = [
    adaptedLine(meta),
    lanesLine(meta),
    tokensLine(meta, isPublic),
    callsLine(meta, isPublic),
    gapsLine(meta),
    leftOutLine(meta),
    flagsLine(meta),
    relatedLine(meta, run.source),
  ].filter(line => line !== undefined)
  return {
    head: runTitle(run.number),
    about: aboutOf(run),
    facts: factsOf(run),
    profiles: run.profiles.map(profile => profileWords(profile, meta, isPublic)),
    details,
    cards: cardsOf(details),
    download: false,
  }
}

/** The words of a run's page besides what the result says: its actions, its cards, and the state of a run the platform does not hold. */
export const runPage = {
  findings: 'Open its findings',
  download: 'Download the result',
  profiles: 'Profiles',
  coverage: 'Coverage',
  loading: 'the run',
  noSuchRun: { title: 'No such run.', back: 'Back to the runs' },
} as const
