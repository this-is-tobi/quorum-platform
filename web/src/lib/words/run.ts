import type { Fact, FactItem } from '~/lib/facts'
import type { RunMarkState } from '~/lib/run-mark'
import type { components } from '~/types/api'
import { runMark } from '~/lib/run-mark'
import { relatedBasis } from './finding'
import { causeWords, flagWords, leftOutWords, relatedOffWords } from './quorum'
import { releaseRange } from './shell'
import { provenanceOf, sourceWords } from './source'
import { gapWords, storedReason } from './unread'
import { commitWords, counted, duration, count as full, isRecord, localDate, localTime, startingCapital, usd } from './values'

type Run = components['schemas']['RunView']

/** What a run's words need besides the run: the releases of quorum the platform reads. */
export interface RunContext {
  quorum: { first: string, last: string }
}

/** A profile of the run view as the cells of its row, and under it the line of its stages and the line of what recovery did. */
interface ProfileWords {
  profile: string
  research: string
  panel: string
  kept: string
  /** What `kept` counts, for the page to seat. */
  keptCount: number
  discarded: string
  unreviewed: string
  stages?: string
  recovered?: string
}

/** The headers of the profiles' table. */
export const profileColumns = { profile: 'Profile', research: 'Research', panel: 'Panel', kept: 'Kept', discarded: 'Discarded', unreviewed: 'Unreviewed' } as const

/** What the run's page says, each of them text that a result or a person wrote parts of. */
export interface RunWords {
  title: string
  /** What the run took and left, or why it was not read; nothing when the result says none of it. */
  lead?: string
  /** The first box: who sent the result. A CI job's claims are drawn under it (`RunProvenance`). */
  sent: string
  /** The second box: the release that wrote the result and whether it is full or public, its source, and what is kept of it. */
  stored: { release: string, source?: string, kept?: string }
  /** The third box: what became of the result. */
  state: { mark: RunMarkState, title: string, lines: string[] }
  profiles: ProfileWords[]
  met: Fact[]
  took: Fact[]
  /** Whether the run has findings to open, and whether its bytes are offered. */
  findings: boolean
  download: boolean
}

const withheld = 'withheld from a public view'
const none = '—'

// What a result holds, read as an object's own keys and checked for its type: a result is an
// attacker's text, and `constructor` is no profile of it.
const own = (root: Record<string, unknown> | undefined, key: string): unknown => root !== undefined && Object.hasOwn(root, key) ? root[key] : undefined
const record = (value: unknown): Record<string, unknown> | undefined => isRecord(value) ? value : undefined
const finite = (value: unknown): number | undefined => typeof value === 'number' && Number.isFinite(value) ? value : undefined
const text = (value: unknown): string | undefined => typeof value === 'string' ? value : undefined
const records = (value: unknown): Record<string, unknown>[] | undefined => Array.isArray(value) ? value.filter(isRecord) : undefined

function titleOf(run: Run): string {
  if (run.status === 'stored-unread') {
    return `Run #${run.number} is stored, not read`
  }
  if (run.status === 'refused') {
    return `Run #${run.number} was refused when read`
  }
  const kept = run.profiles.reduce((sum, profile) => sum + profile.kept, 0)
  return `Run #${run.number} kept ${kept === 0 ? 'no finding' : counted(kept, 'finding')}`
}

// Each part is said only when the result says it: a public view holds no votes, and no file is said when none was left.
function takenAndLeft(run: Run): string | undefined {
  const votes = run.view === 'public' || run.profiles.length === 0 ? undefined : run.profiles.reduce((sum, profile) => sum + profile.votes, 0)
  // What the operator left out is their choice and no gap: the page tells it in what it left out and in its coverage.
  const left = run.files === undefined ? 0 : run.files.part + run.files.unreviewed + run.files.gap
  const parts = [
    run.durationMs === undefined ? undefined : `it took ${duration(run.durationMs)}`,
    votes === undefined ? undefined : `the panel cast ${votes === 0 ? 'no vote' : counted(votes, 'vote')}`,
    left === 0 ? undefined : `${counted(left, 'file')} ${left === 1 ? 'was' : 'were'} not reviewed whole`,
  ].filter(part => part !== undefined)
  if (parts.length === 0) {
    return undefined
  }
  const sentence = parts.length === 1 ? parts[0]! : `${parts.slice(0, -1).join(', ')}, and ${parts.at(-1)}`
  return `${startingCapital(sentence)}.`
}

// Whether a version is a release's, and whether that release is newer than the platform's, are the platform's to say
// (`unread`): the browser reads no version.
function leadOf(run: Run, { quorum }: RunContext): string | undefined {
  if (run.status === 'stored-unread') {
    const why = `quorum ${run.quorumVersion} ${storedReason(run.unread?.newer ?? false, run.unread?.notReleased)}`
    return run.unread?.notReleased
      ? `${why}. The result is kept as it is: review again with a release to see its findings.`
      : `${why}, which reads ${releaseRange(quorum.first, quorum.last, '–')}. It is read once the platform is updated.`
  }
  return run.status === 'refused' ? 'Its findings are in no list and no count.' : takenAndLeft(run)
}

function storedOf(run: Run): RunWords['stored'] {
  if (run.status === 'read') {
    return { release: `quorum ${run.quorumVersion}, ${run.view === 'public' ? 'a public view' : 'a full result'}`, source: sourceWords(run.source ?? {}) }
  }
  const stored: RunWords['stored'] = { release: `quorum ${run.quorumVersion}` }
  if (run.source !== undefined) {
    stored.source = sourceWords(run.source)
  }
  if (run.status === 'stored-unread') {
    stored.kept = 'every byte is kept, and can be downloaded'
  }
  return stored
}

function stateOf(run: Run): RunWords['state'] {
  const gaps = records(own(run.meta, 'incomplete'))?.length ?? 0
  const mark = runMark({ status: run.status, gaps })
  if (run.status === 'stored-unread') {
    return run.unread?.notReleased
      ? { mark, title: 'Not read', lines: ['this platform reads releases only'] }
      : { mark, title: 'Not read yet', lines: ['it waits for an update of the platform'] }
  }
  if (run.status === 'refused') {
    return { mark, title: 'Refused when read', lines: [run.refusal?.title ?? 'the platform has no reason of it'] }
  }
  const read = run.ingestMs === undefined ? [] : [`in ${duration(run.ingestMs)}`]
  return gaps === 0
    ? { mark, title: 'Read whole', lines: read }
    : { mark, title: `Read, with ${counted(gaps, 'gap')}`, lines: [...read, 'a gap is work the review could not finish'] }
}

// When the review started, as the result says it, in the browser's zone: `started 14:02:11 on 2026-12-06`.
function startedWords(startedAt: string): string | undefined {
  const at = new Date(startedAt)
  return Number.isNaN(at.getTime()) ? undefined : `started ${localTime(at)} on ${localDate(at)}`
}

function timeFact(run: Run): Fact | undefined {
  const words = [
    run.startedAt === undefined ? undefined : startedWords(run.startedAt),
    run.durationMs === undefined ? undefined : `took ${duration(run.durationMs)}`,
  ].filter(part => part !== undefined)
  return words.length === 0 ? undefined : { label: 'Time', items: [{ text: words.join(' · ') }] }
}

function profileWords(profile: Run['profiles'][number], meta: Record<string, unknown> | undefined, isPublic: boolean): ProfileWords {
  const held = record(own(record(own(meta, 'profiles')), profile.profile))
  const research = record(own(held, 'research'))
  const parts = finite(own(research, 'parts'))
  const listed = finite(own(research, 'listed'))
  const words: ProfileWords = { profile: profile.profile, research: none, panel: none, kept: full(profile.kept), keptCount: profile.kept, discarded: full(profile.discarded), unreviewed: full(profile.unreviewed) }
  if (isPublic) {
    words.research = 'withheld'
    words.panel = 'withheld'
  } else if (parts !== undefined && listed !== undefined) {
    words.research = `${counted(parts, 'part')} · ${full(listed)} listed`
    words.panel = counted(profile.votes, 'vote')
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
    words.recovered = `recovered: ${counted(recovered, 'part')} split into ${counted(pieces, 'piece')}, ${counted(unread, 'hunk')} unread`
  }
  return words
}

const listOrNone = (items: FactItem[]) => items.length > 0 ? items : [{ text: 'none' }]

function adaptedFact(meta: Record<string, unknown> | undefined): Fact | undefined {
  const adaptations = records(own(meta, 'adaptations'))
  // `trained`, on a window entry alone, says the window it moved to is the model's trained context and none the server holds.
  return adaptations && { label: 'Adapted', items: listOrNone(adaptations.map(a => ({ text: `${text(a.provider)}: ${text(a.setting)} from ${text(a.from)} to ${text(a.to)}${a.trained === true ? ', the model\'s trained context' : ''} (${causeWords(text(a.cause) ?? '')})` }))) }
}

function lanesFact(meta: Record<string, unknown> | undefined): Fact | undefined {
  const lanes = record(own(meta, 'concurrency'))
  return lanes && {
    label: 'Lanes',
    items: listOrNone(Object.entries(lanes).flatMap(([provider, lane]) => {
      const [start, lowest, highest, cuts] = ['start', 'lowest', 'highest', 'cuts'].map(key => finite(own(record(lane), key)))
      return start === undefined || lowest === undefined || highest === undefined || cuts === undefined
        ? []
        : [{ text: `${provider}: from ${start}, between ${lowest} and ${highest}, ${counted(cuts, 'cut')}` }]
    })),
  }
}

function tokensFact(meta: Record<string, unknown> | undefined, isPublic: boolean): Fact | undefined {
  if (isPublic) {
    return { label: 'Tokens', items: [{ text: withheld }] }
  }
  const usage = record(own(meta, 'usage'))
  const [input, output, cost] = ['inputTokens', 'outputTokens', 'costUsd'].map(key => finite(own(usage, key)))
  if (input === undefined || output === undefined) {
    return undefined
  }
  return { label: 'Tokens', items: [{ text: `${full(input)} in · ${full(output)} out${cost === undefined ? '' : ` · ${usd(cost)}`}` }] }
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

function callsFact(meta: Record<string, unknown> | undefined, isPublic: boolean): Fact | undefined {
  if (isPublic) {
    return { label: 'Calls', items: [{ text: withheld }] }
  }
  const calls = record(own(meta, 'calls'))
  return calls && {
    label: 'Calls',
    items: listOrNone(Object.entries(calls).map(([provider, held]) => {
      const [research, vote] = [callCounts(own(record(held), 'research')), callCounts(own(record(held), 'vote'))]
      return { text: `${provider}: ${counted(research.calls + vote.calls, 'call')}, ${full(research.failed + vote.failed)} failed, ${full(research.retried + vote.retried)} retried` }
    })),
  }
}

function gapsFact(meta: Record<string, unknown> | undefined): Fact | undefined {
  const gaps = records(own(meta, 'incomplete'))
  return gaps && {
    label: 'Gaps',
    items: listOrNone(gaps.map((gap) => {
      const item: FactItem = { text: `${text(gap.profile)}: ${gapWords(text(gap.reason) ?? '')}` }
      const file = text(gap.file)
      if (file !== undefined) {
        item.under = file
      }
      return item
    })),
  }
}

function leftOutFact(meta: Record<string, unknown> | undefined): Fact | undefined {
  const left = records(own(meta, 'leftOut'))
  return left && { label: 'Left out', items: listOrNone(left.map(file => ({ path: `${text(file.file)}`, text: `: ${leftOutWords(text(file.reason) ?? '', text(file.rule))}` }))) }
}

function flagsFact(meta: Record<string, unknown> | undefined): Fact | undefined {
  const flags = records(own(meta, 'flags'))
  return flags && {
    label: 'Flags',
    items: listOrNone(flags.map((flag) => {
      const [profile, file, line] = [text(flag.profile), text(flag.file), finite(flag.line)]
      const item: FactItem = { text: `${profile === undefined ? '' : `${profile}: `}${flagWords(text(flag.code) ?? '')}` }
      if (file !== undefined) {
        item.under = `${file}${line === undefined ? '' : `:${line}`}`
      }
      return item
    })),
  }
}

function relatedFact(meta: Record<string, unknown> | undefined, source: Record<string, unknown> | undefined): Fact | undefined {
  const related = record(own(meta, 'relatedCode'))
  const [commit, findings, given] = [text(own(related, 'commit')), finite(own(related, 'findings')), finite(own(related, 'given'))]
  const fact = (words: string): Fact => ({ label: 'Related code', items: [{ text: words }] })
  if (own(related, 'status') === 'on' && commit !== undefined && findings !== undefined && given !== undefined) {
    const basis = relatedBasis(source)
    return fact(`read at ${commitWords(commit)}${basis === '' ? '' : `, ${basis}`}: ${full(given)} of ${counted(findings, 'finding')} given some`)
  }
  const reason = text(own(related, 'reason'))
  return own(related, 'status') === 'off' && reason !== undefined ? fact(`off: ${relatedOffWords(reason)}`) : undefined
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

// A file the review read whole can still be named by a gap of its profile: the platform counts it by that, with the
// first such gap's reason, so it is matched here as it is there (`coverageOf` of the ingest).
function gapReasons(run: Run): Map<string, string> {
  const reasons = new Map<string, string>()
  for (const gap of records(own(run.meta, 'incomplete')) ?? []) {
    const file = text(gap.file)
    const key = JSON.stringify([text(gap.profile), file])
    if (file !== undefined && !reasons.has(key)) {
      reasons.set(key, text(gap.reason) ?? '')
    }
  }
  return reasons
}

function coverageFiles(run: Run): CoverageFile[] {
  const leftOut = new Map(records(own(run.meta, 'leftOut'))?.map(entry => [text(entry.file), text(entry.rule)]))
  const gaps = gapReasons(run)
  const listed = new Set<string>()
  return run.profiles.flatMap(({ profile }) => (records(own(record(own(record(own(run.meta, 'profiles')), profile)), 'coverage')) ?? []).flatMap((entry) => {
    const [file, status, reason] = [text(entry.file), text(entry.status), text(entry.reason)]
    const key = JSON.stringify([profile, file])
    const range = Array.isArray(entry.left) && entry.left.length > 0
    if (file === undefined || status === undefined || listed.has(key)) {
      return []
    }
    // The first entry of a path is the one the platform counts.
    listed.add(key)
    const said = (words: string, why: string | undefined) => [{ key, file, words: `${words}${why ? ` (${why})` : ''} · ${profile}` }]
    if (status === 'reviewed' && !range) {
      const gap = gaps.get(key)
      return gap === undefined ? [] : said('had a gap', gapWords(gap))
    }
    const words = status === 'reviewed' ? fileStatusWords.partial! : Object.hasOwn(fileStatusWords, status) ? fileStatusWords[status]! : status
    return said(words, reason === undefined ? undefined : whyWords(reason, leftOut.get(file)))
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

/**
 * What the run's page says (Decision 34): its title and lead, the three boxes a result goes through, each profile with its
 * stages and what recovery did, then what the review met (its gaps, what it left out, its flags, the related code) and what it
 * took (its time, tokens, calls, lanes, what adapted). A line is `none` when its list is empty and is left out when the result
 * holds no such field; a public view's tokens and calls read `withheld`. A run that was stored and not read, or refused when
 * it was read, has its title, lead and boxes alone.
 */
export function runWords(run: Run, context: RunContext): RunWords {
  const read = run.status === 'read'
  const { meta } = run
  const isPublic = run.view === 'public'
  const facts = (lines: (Fact | undefined)[]) => read ? lines.filter(line => line !== undefined) : []
  return {
    title: titleOf(run),
    lead: leadOf(run, context),
    sent: startingCapital(provenanceOf(run)),
    stored: storedOf(run),
    state: stateOf(run),
    profiles: read ? run.profiles.map(profile => profileWords(profile, meta, isPublic)) : [],
    met: facts([gapsFact(meta), leftOutFact(meta), flagsFact(meta), relatedFact(meta, run.source)]),
    took: facts([timeFact(run), tokensFact(meta, isPublic), callsFact(meta, isPublic), lanesFact(meta), adaptedFact(meta)]),
    findings: read,
    download: run.status !== 'refused',
  }
}

/** The words of a run's page besides what the result says: its actions, its parts, and the state of a run the platform does not hold. */
export const runPage = {
  findings: 'Findings of this run',
  download: 'Download',
  stored: 'Stored',
  profiles: 'What each profile found',
  coverage: 'What it covered',
  met: 'What it met',
  took: 'What it took',
  loading: 'the run',
  noSuchRun: { title: 'No such run.', back: 'Back to the runs' },
} as const
